package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSmartOptimizePlaySourcesAndDiagnostics(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Spin up local mock upstream servers: fast HLS, slow iframe, and 404 dead stream
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fast.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:6.0,\nseg0.ts\n"))
		case "/share/abc123":
			time.Sleep(25 * time.Millisecond)
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>iframe player</body></html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cat := domain.Category{Name: "电影", Slug: "movie", IsVisible: true}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create cat: %v", err)
	}
	vid := domain.Video{CategoryID: cat.ID, Slug: "test-vid", Title: "测试影片", NormalizedTitle: "测试影片", Status: 1, PublishedAt: time.Now()}
	if err := db.Create(&vid).Error; err != nil {
		t.Fatalf("create video: %v", err)
	}

	// Create 4 play sources: raw m3u8, misconfigured share URL as external_m3u8, dead stream, and custom Chinese name
	s1 := domain.PlaySource{Code: "rym3u8", Name: "rym3u8", SourceType: domain.SourceTypeExternalM3U8, SortOrder: 9, IsEnabled: true}
	s2 := domain.PlaySource{Code: "ruyi", Name: "ruyi", SourceType: domain.SourceTypeExternalM3U8, SortOrder: 2, IsEnabled: true}
	s3 := domain.PlaySource{Code: "badm3u8", Name: "badm3u8", SourceType: domain.SourceTypeExternalM3U8, SortOrder: 1, IsEnabled: true}
	s4 := domain.PlaySource{Code: "custom_line", Name: "站长私藏专线", SourceType: domain.SourceTypeExternalM3U8, SortOrder: 5, IsEnabled: true}
	for _, s := range []*domain.PlaySource{&s1, &s2, &s3, &s4} {
		if err := db.Create(s).Error; err != nil {
			t.Fatalf("create play source %s: %v", s.Code, err)
		}
	}

	eps := []domain.VideoEpisode{
		{VideoID: vid.ID, SourceID: s1.ID, EpisodeNo: 1, Title: "第01集", PlayURL: srv.URL + "/fast.m3u8"},
		{VideoID: vid.ID, SourceID: s2.ID, EpisodeNo: 1, Title: "第01集", PlayURL: srv.URL + "/share/abc123"},
		{VideoID: vid.ID, SourceID: s3.ID, EpisodeNo: 1, Title: "第01集", PlayURL: srv.URL + "/dead.m3u8"},
		{VideoID: vid.ID, SourceID: s4.ID, EpisodeNo: 1, Title: "第01集", PlayURL: srv.URL + "/fast.m3u8"},
	}
	if err := db.Create(&eps).Error; err != nil {
		t.Fatalf("create episodes: %v", err)
	}

	svc := NewService(db)
	svc.SetProbeHTTPClient(srv.Client())

	// Before optimize: diagnostics should detect 3 raw play sources
	diagBefore := svc.BuildDashboardDiagnostics(context.Background(), "OpenVOD", "default")
	if diagBefore.Summary.RawPlaySources != 3 {
		t.Fatalf("expected 3 raw play sources before optimize, got %d", diagBefore.Summary.RawPlaySources)
	}
	if diagBefore.Onboarding.HasOptimizedSources {
		t.Fatalf("expected HasOptimizedSources=false before optimize")
	}

	autoDisable := true
	rep, err := svc.SmartOptimizePlaySources(context.Background(), SmartOptimizePlaySourcesRequest{
		AutoDisableDead: &autoDisable,
	})
	if err != nil {
		t.Fatalf("smart optimize: %v", err)
	}
	if rep.Renamed != 3 {
		t.Fatalf("expected 3 renamed (custom Chinese name preserved), got %d", rep.Renamed)
	}
	if rep.TypeFixed != 1 {
		t.Fatalf("expected 1 type_fixed (ruyi /share/ -> parser_iframe), got %d", rep.TypeFixed)
	}
	if rep.Healthy != 3 || rep.Dead != 1 || rep.Disabled != 1 {
		t.Fatalf("unexpected health counts: healthy=%d dead=%d disabled=%d", rep.Healthy, rep.Dead, rep.Disabled)
	}

	var updated []domain.PlaySource
	_ = db.Order("sort_order ASC, id ASC").Find(&updated).Error
	byCode := map[string]domain.PlaySource{}
	for _, u := range updated {
		byCode[u.Code] = u
	}
	if byCode["rym3u8"].Name != "如意极速" {
		t.Fatalf("expected rym3u8 -> 如意极速, got %q", byCode["rym3u8"].Name)
	}
	if byCode["ruyi"].Name != "如意内嵌" || byCode["ruyi"].SourceType != domain.SourceTypeParserIframe {
		t.Fatalf("expected ruyi -> 如意内嵌 / parser_iframe, got %q / %q", byCode["ruyi"].Name, byCode["ruyi"].SourceType)
	}
	if byCode["custom_line"].Name != "站长私藏专线" {
		t.Fatalf("custom Chinese name must be preserved, got %q", byCode["custom_line"].Name)
	}
	if byCode["badm3u8"].IsEnabled {
		t.Fatalf("expected dead badm3u8 to be disabled when AutoDisableDead=true")
	}
	if byCode["rym3u8"].SortOrder >= byCode["ruyi"].SortOrder {
		t.Fatalf("expected healthy HLS (sort=%d) ranked ahead of iframe (sort=%d)", byCode["rym3u8"].SortOrder, byCode["ruyi"].SortOrder)
	}
	if byCode["badm3u8"].SortOrder < 900 {
		t.Fatalf("expected dead source demoted to >=900, got %d", byCode["badm3u8"].SortOrder)
	}

	// After optimize: diagnostics should show 0 raw sources and HasOptimizedSources=true
	diagAfter := svc.BuildDashboardDiagnostics(context.Background(), "LumaVOD", "netflix-stream")
	if diagAfter.Summary.RawPlaySources != 0 || !diagAfter.Onboarding.HasOptimizedSources || !diagAfter.Onboarding.HasSiteBrand {
		t.Fatalf("unexpected post-optimize diagnostics: %+v", diagAfter)
	}
}
