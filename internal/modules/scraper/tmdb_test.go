package scraper

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

func TestTMDBScrapeVideo(t *testing.T) {
	db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	_ = db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.SystemSetting{})

	cat := domain.Category{Name: "电影", Slug: "movie"}
	db.Create(&cat)
	vid := domain.Video{CategoryID: cat.ID, Slug: "dune-2", Title: "沙丘2", NormalizedTitle: "沙丘2"}
	db.Create(&vid)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/search/") {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					{"id": 693134, "media_type": "movie", "title": "沙丘2"},
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":            693134,
			"title":         "沙丘2",
			"tagline":       "宿命之战",
			"overview":      "保罗·厄崔迪与弗雷曼人联手踏上复仇之路。",
			"poster_path":   "/dune2_poster.jpg",
			"backdrop_path": "/dune2_4k.jpg",
			"release_date":  "2024-02-27",
			"vote_average":  8.34,
			"genres":        []map[string]string{{"name": "科幻"}, {"name": "冒险"}},
			"credits": map[string]any{
				"crew": []map[string]string{{"job": "Director", "name": "丹尼斯·维伦纽瓦"}},
				"cast": []map[string]string{{"name": "提莫西·查拉梅"}, {"name": "赞达亚"}},
			},
		})
	}))
	defer srv.Close()

	svc := NewTMDBService(db)
	svc.SetTestClient(srv.URL, srv.Client())

	updated, err := svc.ScrapeVideo(context.Background(), vid.ID, ScrapeRequest{
		APIKey:  "demo-key",
		LockAll: true,
	})
	if err != nil {
		t.Fatalf("ScrapeVideo failed: %v", err)
	}
	if updated.TMDBID != "movie:693134" || updated.ReleaseYear != 2024 || updated.Rating != 8.3 {
		t.Fatalf("unexpected scraped fields: %+v", updated)
	}
	if !strings.HasSuffix(updated.BackdropURL, "/dune2_4k.jpg") || !updated.IsFieldLocked("poster_url") {
		t.Fatalf("expected backdrop and locked poster_url: %+v", updated)
	}
}
