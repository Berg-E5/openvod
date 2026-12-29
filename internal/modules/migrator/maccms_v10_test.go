package migrator

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"gorm.io/gorm"
)

func TestMacCMSv10SnapshotMigration(t *testing.T) {
	db, _ := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	_ = db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.PlaySource{}, &domain.VideoEpisode{}, &domain.User{})

	col := collector.NewService(db)
	svc := NewService(db, col)

	snapshot := `{
		"categories": [{"type_id": 1, "type_name": "电影", "type_en": "movie", "type_sort": 1}],
		"videos": [{
			"vod_id": 100, "type_id": 1, "vod_name": "三体", "vod_year": "2024", "vod_area": "中国大陆",
			"vod_remarks": "全30集", "vod_score": "8.7",
			"vod_play_from": "ffm3u8$$$lzm3u8",
			"vod_play_url": "第01集$https://a.test/1.m3u8#第02集$https://a.test/2.m3u8$$$第01集$https://b.test/1.m3u8"
		}],
		"users": [{"user_name": "old_vip", "user_email": "old@maccms.test", "user_nick_name": "老会员", "user_points": 500}]
	}`

	// Dry-run first
	dry, err := svc.ImportMacCMSv10(context.Background(), MacCMSv10Options{
		SnapshotJSON: snapshot, DryRun: true, MigrateUsers: true,
	})
	if err != nil || dry.VideosCreated != 1 || dry.EpisodesImported != 3 || dry.UsersImported != 1 {
		t.Fatalf("unexpected dry-run report: %+v err=%v", dry, err)
	}

	// Real migration
	rep, err := svc.ImportMacCMSv10(context.Background(), MacCMSv10Options{
		SnapshotJSON: snapshot, DryRun: false, MigrateUsers: true,
	})
	if err != nil || rep.CategoriesImported != 1 || rep.VideosCreated != 1 || rep.EpisodesImported != 3 || rep.UsersImported != 1 {
		t.Fatalf("unexpected migration report: %+v err=%v", rep, err)
	}

	var epCount int64
	db.Model(&domain.VideoEpisode{}).Count(&epCount)
	if epCount != 3 {
		t.Fatalf("expected 3 normalized episodes, got %d", epCount)
	}
}
