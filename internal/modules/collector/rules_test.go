package collector

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestCollectRulesFilterReplaceRandomHitsAndDownloads(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.PlaySource{}, &domain.VideoEpisode{}, &domain.VideoDownload{}, &domain.SystemSetting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	cat := domain.Category{Name: "电影", Slug: "movies", IsVisible: true}
	db.Create(&cat)

	svc := NewService(db)
	rules := CollectRules{
		FilterKeywords: []string{"预告片", "花絮"},
		ReplaceRules:   []string{"【赌博广告.com】=", "旧称=新称"},
		UpdateFields:   []string{"episodes", "remarks", "downloads"},
		MinYear:        2000,
		RandomHitsMin:  200,
		RandomHitsMax:  500,
		DefaultStatus:  domain.VideoStatusPublished,
		SyncDownloads:  true,
	}

	// 1. Filtered keyword should be skipped
	_, skipped, err := svc.UpsertItemWithRules(context.Background(), cat.ID, MacCMSItem{
		VodName: "流浪地球3 预告片",
		VodYear: "2026",
	}, rules)
	if err != nil || !skipped {
		t.Fatalf("expected trailer to be skipped, skipped=%v err=%v", skipped, err)
	}

	// 2. Replace ad text + random hits + download sync
	created, skipped, err := svc.UpsertItemWithRules(context.Background(), cat.ID, MacCMSItem{
		VodName:     "星际穿越【赌博广告.com】",
		VodContent:  "一部旧称神作【赌博广告.com】",
		VodYear:     "2014",
		VodRemarks:  "4K",
		VodPlayFrom: "ffm3u8",
		VodPlayURL:  "正片$https://cdn.example.com/1.m3u8",
		VodDownFrom: "quark$$$baidu",
		VodDownURL:  "4K原盘$https://pan.quark.cn/s/abc123?pwd=9k2m$$$蓝光版$https://pan.baidu.com/s/xyz 提取码: abcd",
	}, rules)
	if err != nil || skipped || !created {
		t.Fatalf("expected created=true skipped=false, got created=%v skipped=%v err=%v", created, skipped, err)
	}

	var v domain.Video
	if err := db.First(&v).Error; err != nil {
		t.Fatalf("query video: %v", err)
	}
	if v.Title != "星际穿越" || v.Synopsis != "一部新称神作" {
		t.Fatalf("replace rules failed: title=%q synopsis=%q", v.Title, v.Synopsis)
	}
	if v.HitsTotal < 200 || v.HitsTotal > 500 {
		t.Fatalf("expected random hits in [200,500], got %d", v.HitsTotal)
	}

	var dls []domain.VideoDownload
	db.Where("video_id = ?", v.ID).Order("sort_order ASC").Find(&dls)
	if len(dls) != 2 {
		t.Fatalf("expected 2 download links, got %d", len(dls))
	}
	if dls[0].Provider != "quark" || dls[0].ExtractCode != "9k2m" {
		t.Fatalf("unexpected quark download: %+v", dls[0])
	}
	if dls[1].Provider != "baidu" || dls[1].ExtractCode != "abcd" {
		t.Fatalf("unexpected baidu download: %+v", dls[1])
	}
}
