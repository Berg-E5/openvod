package cache

import (
	"context"
	"strconv"
	"time"
)

const epochKey = "openvod:cache:epoch"

// GetEpoch returns the current logical cache epoch (O(1) invalidation across memory & Redis).
func GetEpoch(ctx context.Context, store Store) string {
	if store == nil {
		return "0"
	}
	if ep, ok := store.Get(ctx, epochKey); ok && ep != "" {
		return ep
	}
	return "1"
}

// BumpEpoch atomically invalidates all epoch-keyed SSR and ViewModel caches in O(1).
func BumpEpoch(ctx context.Context, store Store) string {
	if store == nil {
		return "0"
	}
	next := strconv.FormatInt(time.Now().UnixNano(), 36)
	_ = store.Set(ctx, epochKey, next, 24*time.Hour)
	return next
}

// GetVersioned fetches a hot cached payload under the current epoch.
func GetVersioned(ctx context.Context, store Store, key string) (string, bool) {
	if store == nil {
		return "", false
	}
	return store.Get(ctx, "openvod:vc:"+GetEpoch(ctx, store)+":"+key)
}

// SetVersioned stores a hot cached payload under the current epoch.
func SetVersioned(ctx context.Context, store Store, key, val string, ttl time.Duration) {
	if store == nil || ttl <= 0 {
		return
	}
	_ = store.Set(ctx, "openvod:vc:"+GetEpoch(ctx, store)+":"+key, val, ttl)
}
