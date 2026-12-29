package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrometheusExpositionAndSummary(t *testing.T) {
	reg := NewRegistry()
	handler := reg.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/test", nil))
	reg.IncCacheHit()
	reg.IncCacheHit()
	reg.IncCacheMiss()

	out := reg.RenderPrometheus(context.Background(), nil)
	if !strings.Contains(out, `openvod_http_requests_total{method="GET",status_class="2xx"} 1`) {
		t.Fatalf("missing http request metric: %s", out)
	}
	if !strings.Contains(out, "openvod_cache_hits_total 2") || !strings.Contains(out, "openvod_cache_misses_total 1") {
		t.Fatalf("missing cache metrics: %s", out)
	}

	sum := reg.Summary(context.Background(), nil)
	if sum.RequestsTotal != 1 || sum.CacheHits != 2 || sum.CacheMisses != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}
