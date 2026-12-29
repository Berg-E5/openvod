package metrics

import (
	"context"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// Registry provides zero-dependency Prometheus text exposition & JSON summary metrics.
type Registry struct {
	startedAt    time.Time
	mu           sync.RWMutex
	httpReqs     map[string]*atomic.Int64 // key: "GET|2xx"
	reqTotal     atomic.Int64
	reqDurMicros atomic.Int64
	cacheHits    atomic.Int64
	cacheMisses  atomic.Int64
}

func NewRegistry() *Registry {
	return &Registry{
		startedAt: time.Now(),
		httpReqs:  make(map[string]*atomic.Int64),
	}
}

func (m *Registry) IncCacheHit()  { m.cacheHits.Add(1) }
func (m *Registry) IncCacheMiss() { m.cacheMisses.Add(1) }

type statusCaptureWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusCaptureWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureWriter) Flush() {
	if fl, ok := w.ResponseWriter.(http.Flusher); ok {
		fl.Flush()
	}
}

func (m *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip self-scrape & websocket upgrades
		if r.URL.Path == "/metrics" || strings.Contains(strings.ToLower(r.Header.Get("Upgrade")), "websocket") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		cw := &statusCaptureWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(cw, r)

		dur := time.Since(start).Microseconds()
		m.reqTotal.Add(1)
		m.reqDurMicros.Add(dur)

		cls := fmt.Sprintf("%dxx", cw.status/100)
		key := r.Method + "|" + cls
		m.mu.RLock()
		counter, ok := m.httpReqs[key]
		m.mu.RUnlock()
		if !ok {
			m.mu.Lock()
			counter, ok = m.httpReqs[key]
			if !ok {
				counter = &atomic.Int64{}
				m.httpReqs[key] = counter
			}
			m.mu.Unlock()
		}
		counter.Add(1)
	})
}

type SummaryView struct {
	RequestsTotal    int64   `json:"requests_total"`
	AvgLatencyMS     float64 `json:"avg_latency_ms"`
	CacheHits        int64   `json:"cache_hits"`
	CacheMisses      int64   `json:"cache_misses"`
	CacheHitRatePct  float64 `json:"cache_hit_rate_pct"`
	Goroutines       int     `json:"goroutines"`
	MemAllocMB       float64 `json:"mem_alloc_mb"`
	UptimeSec        int64   `json:"uptime_sec"`
	DeadLinksTotal   int64   `json:"dead_links_total"`
	TranscodePending int64   `json:"transcode_pending"`
}

func (m *Registry) Summary(ctx context.Context, db *gorm.DB) SummaryView {
	reqs := m.reqTotal.Load()
	durUs := m.reqDurMicros.Load()
	avgMS := 0.0
	if reqs > 0 {
		avgMS = float64(durUs) / float64(reqs) / 1000.0
	}
	hits := m.cacheHits.Load()
	misses := m.cacheMisses.Load()
	hitRate := 0.0
	if hits+misses > 0 {
		hitRate = float64(hits) * 100.0 / float64(hits+misses)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	var deadLinks, transPending int64
	if db != nil {
		_ = db.WithContext(ctx).Model(&domain.LinkHealthCheck{}).Where("is_alive = ?", false).Count(&deadLinks).Error
		_ = db.WithContext(ctx).Model(&domain.TranscodeJob{}).Where("status IN ?", []string{"queued", "running"}).Count(&transPending).Error
	}

	return SummaryView{
		RequestsTotal:    reqs,
		AvgLatencyMS:     float64(int(avgMS*100)) / 100.0,
		CacheHits:        hits,
		CacheMisses:      misses,
		CacheHitRatePct:  float64(int(hitRate*10)) / 10.0,
		Goroutines:       runtime.NumGoroutine(),
		MemAllocMB:       float64(int((float64(mem.Alloc)/1024.0/1024.0)*100)) / 100.0,
		UptimeSec:        int64(time.Since(m.startedAt).Seconds()),
		DeadLinksTotal:   deadLinks,
		TranscodePending: transPending,
	}
}

// RenderPrometheus outputs standard Prometheus text exposition format (0.0.4).
func (m *Registry) RenderPrometheus(ctx context.Context, db *gorm.DB) string {
	var b strings.Builder

	b.WriteString("# HELP openvod_http_requests_total Total HTTP requests handled by OpenVOD.\n")
	b.WriteString("# TYPE openvod_http_requests_total counter\n")
	m.mu.RLock()
	for k, c := range m.httpReqs {
		parts := strings.SplitN(k, "|", 2)
		b.WriteString(fmt.Sprintf("openvod_http_requests_total{method=%q,status_class=%q} %d\n", parts[0], parts[1], c.Load()))
	}
	m.mu.RUnlock()

	reqs := m.reqTotal.Load()
	durSec := float64(m.reqDurMicros.Load()) / 1e6
	b.WriteString("# HELP openvod_http_request_duration_seconds_sum Total HTTP request duration in seconds.\n")
	b.WriteString("# TYPE openvod_http_request_duration_seconds_sum counter\n")
	b.WriteString(fmt.Sprintf("openvod_http_request_duration_seconds_sum %.6f\n", durSec))
	b.WriteString("# TYPE openvod_http_request_duration_seconds_count counter\n")
	b.WriteString(fmt.Sprintf("openvod_http_request_duration_seconds_count %d\n", reqs))

	b.WriteString("# HELP openvod_cache_hits_total Total hot page and ViewModel cache hits.\n")
	b.WriteString("# TYPE openvod_cache_hits_total counter\n")
	b.WriteString(fmt.Sprintf("openvod_cache_hits_total %d\n", m.cacheHits.Load()))
	b.WriteString("# HELP openvod_cache_misses_total Total hot page and ViewModel cache misses.\n")
	b.WriteString("# TYPE openvod_cache_misses_total counter\n")
	b.WriteString(fmt.Sprintf("openvod_cache_misses_total %d\n", m.cacheMisses.Load()))

	var vidCnt, epCnt, usrCnt, deadCnt, colOK, colFail, trDone, trFail int64
	if db != nil {
		_ = db.WithContext(ctx).Model(&domain.Video{}).Count(&vidCnt).Error
		_ = db.WithContext(ctx).Model(&domain.VideoEpisode{}).Count(&epCnt).Error
		_ = db.WithContext(ctx).Model(&domain.User{}).Count(&usrCnt).Error
		_ = db.WithContext(ctx).Model(&domain.LinkHealthCheck{}).Where("is_alive = ?", false).Count(&deadCnt).Error
		_ = db.WithContext(ctx).Model(&domain.CollectLog{}).Where("status = ?", "completed").Count(&colOK).Error
		_ = db.WithContext(ctx).Model(&domain.CollectLog{}).Where("status = ?", "failed").Count(&colFail).Error
		_ = db.WithContext(ctx).Model(&domain.TranscodeJob{}).Where("status = ?", "completed").Count(&trDone).Error
		_ = db.WithContext(ctx).Model(&domain.TranscodeJob{}).Where("status = ?", "failed").Count(&trFail).Error
	}

	b.WriteString("# TYPE openvod_db_videos_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_db_videos_total %d\n", vidCnt))
	b.WriteString("# TYPE openvod_db_episodes_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_db_episodes_total %d\n", epCnt))
	b.WriteString("# TYPE openvod_db_users_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_db_users_total %d\n", usrCnt))
	b.WriteString("# TYPE openvod_health_dead_links_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_health_dead_links_total %d\n", deadCnt))
	b.WriteString("# TYPE openvod_collector_jobs_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_collector_jobs_total{status=\"completed\"} %d\n", colOK))
	b.WriteString(fmt.Sprintf("openvod_collector_jobs_total{status=\"failed\"} %d\n", colFail))
	b.WriteString("# TYPE openvod_transcode_jobs_total gauge\n")
	b.WriteString(fmt.Sprintf("openvod_transcode_jobs_total{status=\"completed\"} %d\n", trDone))
	b.WriteString(fmt.Sprintf("openvod_transcode_jobs_total{status=\"failed\"} %d\n", trFail))

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	b.WriteString("# TYPE openvod_go_goroutines gauge\n")
	b.WriteString(fmt.Sprintf("openvod_go_goroutines %d\n", runtime.NumGoroutine()))
	b.WriteString("# TYPE openvod_go_mem_alloc_bytes gauge\n")
	b.WriteString(fmt.Sprintf("openvod_go_mem_alloc_bytes %d\n", mem.Alloc))
	b.WriteString("# TYPE openvod_uptime_seconds gauge\n")
	b.WriteString(fmt.Sprintf("openvod_uptime_seconds %d\n", int64(time.Since(m.startedAt).Seconds())))

	return b.String()
}
