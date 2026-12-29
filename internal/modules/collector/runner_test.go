package collector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

func TestCollectorEndToEndWithFieldLockAndDedup(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite memory: %v", err)
	}
	if err := db.AutoMigrate(
		&domain.Category{},
		&domain.Video{},
		&domain.PlaySource{},
		&domain.VideoEpisode{},
		&domain.CollectSource{},
		&domain.CollectMapping{},
		&domain.CollectLog{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	cat := domain.Category{Name: "电影", Slug: "movie", IsVisible: true}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}

	round := 1
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ac := r.URL.Query().Get("ac")
		w.Header().Set("Content-Type", "application/json")
		if ac == "list" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1,
				"class": []map[string]any{
					{"type_id": 6, "type_name": "动作片"},
					{"type_id": 99, "type_name": "未绑定分类"},
				},
			})
			return
		}
		playURL := "第01集$https://cdn.test/ep1.m3u8#第02集$https://cdn.test/ep2.m3u8"
		remarks := "更新至02集"
		if round == 2 {
			playURL += "#第03集$https://cdn.test/ep3.m3u8"
			remarks = "更新至03集"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code":      1,
			"page":      1,
			"pagecount": 1,
			"total":     2,
			"list": []map[string]any{
				{
					"vod_id":        101,
					"type_id":       6,
					"vod_name":      "星际穿越 (HD中字)",
					"vod_pic":       "https://remote.test/original.jpg",
					"vod_content":   "科幻经典",
					"vod_year":      "2014",
					"vod_area":      "美国",
					"vod_class":     "科幻,冒险",
					"vod_remarks":   remarks,
					"vod_score":     "9.4",
					"vod_play_from": "ffm3u8",
					"vod_play_url":  playURL,
				},
				{
					"vod_id":        102,
					"type_id":       99, // Unmapped category -> must be skipped
					"vod_name":      "应被跳过影片",
					"vod_play_from": "ffm3u8",
					"vod_play_url":  "HD$https://cdn.test/skip.m3u8",
				},
			},
		})
	}))
	defer mockServer.Close()

	svc := NewService(db)
	svc.SetHTTPClient(mockServer.Client())
	runner := NewRunner(svc, db, nil, nil)

	// 1. Fetch remote categories
	cats, err := svc.FetchRemoteCategories(context.Background(), mockServer.URL)
	if err != nil || len(cats) != 2 {
		t.Fatalf("FetchRemoteCategories failed: len=%d err=%v", len(cats), err)
	}

	// 2. Register collect source & save mapping (remote 6 -> local cat.ID)
	src := domain.CollectSource{Name: "测试资源站", APIURL: mockServer.URL, Protocol: "maccms_json", RateLimitQPS: 20}
	if err := db.Create(&src).Error; err != nil {
		t.Fatalf("create source: %v", err)
	}
	if err := runner.SaveMappings(context.Background(), src.ID, []MappingInput{
		{RemoteTypeID: "6", RemoteTypeName: "动作片", LocalCategoryID: cat.ID},
	}); err != nil {
		t.Fatalf("save mappings: %v", err)
	}

	// 3. Round 1 collect
	log1, err := runner.RunSync(context.Background(), src.ID, 24)
	if err != nil {
		t.Fatalf("round 1 run failed: %v", err)
	}
	if log1.Status != "completed" || log1.CreatedCount != 1 || log1.SkippedCount != 1 {
		t.Fatalf("unexpected round 1 stats: %+v", log1)
	}

	var video domain.Video
	if err := db.First(&video).Error; err != nil {
		t.Fatalf("video not created: %v", err)
	}

	// Simulate manual admin edit locking poster_url
	video.PosterURL = "https://my-cdn.local/custom-poster.webp"
	video.LockedFields = domain.StringSlice{"poster_url"}
	db.Save(&video)

	// 4. Round 2 incremental collect: must NOT duplicate video, must preserve locked poster_url, must add ep 3
	round = 2
	log2, err := runner.RunSync(context.Background(), src.ID, 24)
	if err != nil {
		t.Fatalf("round 2 run failed: %v", err)
	}
	if log2.Status != "completed" || log2.CreatedCount != 0 || log2.UpdatedCount != 1 {
		t.Fatalf("unexpected round 2 stats: %+v", log2)
	}

	var refreshed domain.Video
	db.First(&refreshed, video.ID)
	if refreshed.PosterURL != "https://my-cdn.local/custom-poster.webp" {
		t.Fatalf("locked poster_url was overwritten: got %s", refreshed.PosterURL)
	}
	if refreshed.Remarks != "更新至03集" {
		t.Fatalf("expected updated remarks, got %s", refreshed.Remarks)
	}

	var epCount int64
	db.Model(&domain.VideoEpisode{}).Where("video_id = ?", video.ID).Count(&epCount)
	if epCount != 3 {
		t.Fatalf("expected 3 episodes after incremental sync, got %d", epCount)
	}
}
