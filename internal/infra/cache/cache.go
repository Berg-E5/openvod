package cache

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/redis/go-redis/v9"
)

// Store abstracts caching, distributed hit buffering, and rate limiting
// with seamless fallback between in-memory (single-binary) and Redis (clustered).
type Store interface {
	Mode() string
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key string, value string, ttl time.Duration) error
	Del(ctx context.Context, key string) error
	HIncrBy(ctx context.Context, hashKey, field string, delta int64) error
	HGetAllAndDel(ctx context.Context, hashKey string) (map[string]int64, error)
	AllowRateLimit(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, remaining int)
	Close() error
}

func NewStore(cfg config.RedisConfig) (Store, error) {
	if !cfg.Enabled || cfg.Addr == "" {
		return NewMemoryStore(), nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("connect redis %s: %w", cfg.Addr, err)
	}
	return &RedisStore{client: rdb}, nil
}

// --- In-Memory Store (Zero-Dependency Single Binary Mode) ---

type memItem struct {
	val string
	exp time.Time
}

type rateWindow struct {
	count   int
	resetAt time.Time
}

type MemoryStore struct {
	mu     sync.Mutex
	kv     map[string]memItem
	hashes map[string]map[string]int64
	rates  map[string]*rateWindow
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		kv:     make(map[string]memItem),
		hashes: make(map[string]map[string]int64),
		rates:  make(map[string]*rateWindow),
	}
}

func (m *MemoryStore) Mode() string { return "memory" }
func (m *MemoryStore) Close() error { return nil }

func (m *MemoryStore) Get(_ context.Context, key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.kv[key]
	if !ok {
		return "", false
	}
	if !it.exp.IsZero() && time.Now().After(it.exp) {
		delete(m.kv, key)
		return "", false
	}
	return it.val, true
}

func (m *MemoryStore) Set(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.kv[key] = memItem{val: value, exp: exp}
	return nil
}

func (m *MemoryStore) Del(_ context.Context, key string) error {
	m.mu.Lock()
	delete(m.kv, key)
	m.mu.Unlock()
	return nil
}

func (m *MemoryStore) HIncrBy(_ context.Context, hashKey, field string, delta int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.hashes[hashKey]
	if !ok {
		h = make(map[string]int64)
		m.hashes[hashKey] = h
	}
	h[field] += delta
	return nil
}

func (m *MemoryStore) HGetAllAndDel(_ context.Context, hashKey string) (map[string]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, ok := m.hashes[hashKey]
	if !ok || len(h) == 0 {
		return nil, nil
	}
	delete(m.hashes, hashKey)
	return h, nil
}

func (m *MemoryStore) AllowRateLimit(_ context.Context, key string, limit int, window time.Duration) (bool, int) {
	if limit <= 0 {
		return true, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	rw, ok := m.rates[key]
	if !ok || now.After(rw.resetAt) {
		m.rates[key] = &rateWindow{count: 1, resetAt: now.Add(window)}
		return true, limit - 1
	}
	if rw.count >= limit {
		return false, 0
	}
	rw.count++
	return true, limit - rw.count
}

// --- Redis Store (Clustered High-Concurrency Production Mode) ---

type RedisStore struct {
	client *redis.Client
}

func (r *RedisStore) Mode() string { return "redis" }
func (r *RedisStore) Close() error { return r.client.Close() }

func (r *RedisStore) Get(ctx context.Context, key string) (string, bool) {
	v, err := r.client.Get(ctx, key).Result()
	if err != nil {
		return "", false
	}
	return v, true
}

func (r *RedisStore) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *RedisStore) Del(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

func (r *RedisStore) HIncrBy(ctx context.Context, hashKey, field string, delta int64) error {
	return r.client.HIncrBy(ctx, hashKey, field, delta).Err()
}

func (r *RedisStore) HGetAllAndDel(ctx context.Context, hashKey string) (map[string]int64, error) {
	pipe := r.client.TxPipeline()
	getCmd := pipe.HGetAll(ctx, hashKey)
	pipe.Del(ctx, hashKey)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}
	raw := getCmd.Val()
	out := make(map[string]int64, len(raw))
	for k, v := range raw {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			out[k] = n
		}
	}
	return out, nil
}

func (r *RedisStore) AllowRateLimit(ctx context.Context, key string, limit int, window time.Duration) (bool, int) {
	if limit <= 0 {
		return true, 0
	}
	cnt, err := r.client.Incr(ctx, key).Result()
	if err != nil {
		return true, limit
	}
	if cnt == 1 {
		_ = r.client.Expire(ctx, key, window).Err()
	}
	if int(cnt) > limit {
		return false, 0
	}
	return true, limit - int(cnt)
}
