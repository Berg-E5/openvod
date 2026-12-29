package healthcheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestRunProbeAliveAndDeadLinks(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.m3u8":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-VERSION:3\n"))
		case "/bad-header.m3u8":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("<html>not a playlist</html>"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	src := domain.PlaySource{Code: "testm3u8", Name: "测试源", SourceType: domain.SourceTypeExternalM3U8, IsEnabled: true}
	db.Create(&src)
	cat := domain.Category{Name: "电影", Slug: "movies", IsVisible: true}
	db.Create(&cat)
	vid := domain.Video{CategoryID: cat.ID, Slug: "v1", Title: "片1", Status: 1}
	db.Create(&vid)

	db.Create(&domain.VideoEpisode{VideoID: vid.ID, SourceID: src.ID, EpisodeNo: 1, Title: "EP1", PlayURL: ts.URL + "/ok.m3u8"})
	db.Create(&domain.VideoEpisode{VideoID: vid.ID, SourceID: src.ID, EpisodeNo: 2, Title: "EP2", PlayURL: ts.URL + "/bad-header.m3u8"})
	db.Create(&domain.VideoEpisode{VideoID: vid.ID, SourceID: src.ID, EpisodeNo: 3, Title: "EP3", PlayURL: ts.URL + "/404.m3u8"})

	svc := NewService(db, nil)
	// Inject test HTTP client so httptest loopback server is reachable in unit tests
	svc.httpClient = ts.Client()

	rep, err := svc.RunProbe(context.Background(), 10)
	if err != nil {
		t.Fatalf("run probe: %v", err)
	}
	if rep.CheckedTotal != 3 || rep.AliveTotal != 1 || rep.DeadTotal != 2 {
		t.Fatalf("unexpected probe report: %+v", rep)
	}
	logs, err := svc.RecentLogs(context.Background(), 10)
	if err != nil || len(logs) != 3 {
		t.Fatalf("expected 3 persisted health logs, got %d (err=%v)", len(logs), err)
	}
}
