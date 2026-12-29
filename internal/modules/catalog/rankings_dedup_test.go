package catalog

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestRankingsVoteSuggestAndDuplicateMerge(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.Category{}, &domain.Video{}, &domain.PlaySource{}, &domain.VideoEpisode{}, &domain.VideoDownload{}, &domain.Actor{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := NewService(db)
	ctx := context.Background()

	cat := domain.Category{Name: "电影", Slug: "movie", IsVisible: true}
	db.Create(&cat)
	s1 := domain.PlaySource{Code: "s1", Name: "线路1", SourceType: domain.SourceTypeExternalM3U8, IsEnabled: true}
	s2 := domain.PlaySource{Code: "s2", Name: "线路2", SourceType: domain.SourceTypeExternalM3U8, IsEnabled: true}
	db.Create(&s1)
	db.Create(&s2)

	v1 := domain.Video{CategoryID: cat.ID, Slug: "dune-1", Title: "沙丘2", NormalizedTitle: "沙丘2", Letter: "S", HitsTotal: 500, HitsDay: 120, Rating: 9.1, Status: 1}
	v2 := domain.Video{CategoryID: cat.ID, Slug: "dune-2", Title: "沙丘2 HD", NormalizedTitle: "沙丘2", Letter: "S", HitsTotal: 300, HitsDay: 40, PosterURL: "https://img/p.jpg", Status: 1}
	db.Create(&v1)
	db.Create(&v2)

	db.Create(&domain.VideoEpisode{VideoID: v1.ID, SourceID: s1.ID, EpisodeNo: 1, Title: "HD", PlayURL: "https://a/1.m3u8"})
	db.Create(&domain.VideoEpisode{VideoID: v2.ID, SourceID: s2.ID, EpisodeNo: 1, Title: "4K", PlayURL: "https://b/1.m3u8"})
	db.Create(&domain.VideoDownload{VideoID: v2.ID, Provider: "quark", Title: "原盘", DownloadURL: "https://pan.quark.cn/s/1"})

	// 1. Vote & Rankings
	vr, err := svc.VoteVideo(ctx, v1.ID, "up")
	if err != nil || vr.UpCount != 1 {
		t.Fatalf("VoteVideo: %+v err=%v", vr, err)
	}
	ranks, err := svc.GetRankings(ctx, "day", 10)
	if err != nil || len(ranks.Overall) != 2 || ranks.Overall[0].ID != v1.ID {
		t.Fatalf("GetRankings day: %+v err=%v", ranks, err)
	}

	// 2. Suggest
	sug, err := svc.SearchSuggest(ctx, "沙丘", 5)
	if err != nil || len(sug) != 2 {
		t.Fatalf("SearchSuggest: %+v err=%v", sug, err)
	}

	// 3. Duplicate detect + lossless merge
	dups, err := svc.FindDuplicateVideos(ctx, 20)
	if err != nil || len(dups) != 1 || dups[0].Count != 2 {
		t.Fatalf("FindDuplicateVideos: %+v err=%v", dups, err)
	}
	rep, err := svc.MergeDuplicateVideos(ctx, v1.ID, []int64{v2.ID})
	if err != nil || rep.MergedVideos != 1 || rep.MovedEpisodes != 1 || rep.MovedDownloads != 1 {
		t.Fatalf("MergeDuplicateVideos: %+v err=%v", rep, err)
	}
	var kept domain.Video
	db.First(&kept, v1.ID)
	if kept.HitsTotal != 800 || kept.PosterURL != "https://img/p.jpg" {
		t.Fatalf("expected merged hits=800 and backfilled poster, got %+v", kept)
	}
}
