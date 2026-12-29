package playback

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPlaybackTestDB(t *testing.T) (*gorm.DB, *Service) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	signer := security.NewURLSigner("playback-test-secret-12345", 600)
	return db, NewService(db, nil, signer, nil)
}

func TestResolvePlaybackMatrixAndPermissions(t *testing.T) {
	ctx := context.Background()
	db, svc := setupPlaybackTestDB(t)

	cat := domain.Category{Name: "电影", Slug: "movies", SortOrder: 1, IsVisible: true}
	db.Create(&cat)

	srcM3U8 := domain.PlaySource{
		Code: "m3u8_ad", Name: "极速去广告线路", SourceType: domain.SourceTypeExternalM3U8, IsEnabled: true,
		ParserConfig: domain.JSONMap{"tip": "建议使用Chrome播放", "enable_ad_filter": true},
	}
	srcParser := domain.PlaySource{
		Code: "parser_vip", Name: "多解析备用线路", SourceType: domain.SourceTypeParserIframe, IsEnabled: true,
		ParserConfig: domain.JSONMap{
			"primary_parser":   "https://p1.example.com/?url=",
			"fallback_parsers": []any{"https://p2.example.com/?url="},
		},
	}
	db.Create(&srcM3U8)
	db.Create(&srcParser)

	vid := domain.Video{CategoryID: cat.ID, Slug: "test-movie", Title: "星际测试", Status: 1}
	db.Create(&vid)

	ep1 := domain.VideoEpisode{VideoID: vid.ID, SourceID: srcM3U8.ID, EpisodeNo: 1, Title: "第1集", PlayURL: "https://cdn.example.com/1.m3u8"}
	ep2 := domain.VideoEpisode{VideoID: vid.ID, SourceID: srcM3U8.ID, EpisodeNo: 2, Title: "第2集", PlayURL: "https://cdn.example.com/2.m3u8", IsVIP: true, PreviewSec: 0}
	epParser := domain.VideoEpisode{VideoID: vid.ID, SourceID: srcParser.ID, EpisodeNo: 1, Title: "解析正片", PlayURL: "https://v.qq.com/x/123.html"}
	db.Create(&ep1)
	db.Create(&ep2)
	db.Create(&epParser)

	// 1. Free episode resolves with signed M3U8 proxy, play_tip and next_episode_id
	m1, err := svc.ResolvePlayback(ctx, ep1.ID)
	if err != nil {
		t.Fatalf("resolve ep1: %v", err)
	}
	if m1.NextEpisodeID != ep2.ID {
		t.Fatalf("expected next_episode_id=%d, got %d", ep2.ID, m1.NextEpisodeID)
	}
	if m1.Playback.PlayTip != "建议使用Chrome播放" {
		t.Fatalf("unexpected play_tip: %q", m1.Playback.PlayTip)
	}
	if !strings.Contains(m1.Playback.URL, "/api/v1/public/proxy/m3u8") || !strings.Contains(m1.Playback.URL, "sig=") {
		t.Fatalf("expected signed m3u8 proxy url, got %q", m1.Playback.URL)
	}

	// 2. Parser iframe resolves primary + fallback parsers
	mp, err := svc.ResolvePlayback(ctx, epParser.ID)
	if err != nil {
		t.Fatalf("resolve parser ep: %v", err)
	}
	if mp.Playback.Mode != "iframe" || !strings.HasPrefix(mp.Playback.IframeURL, "https://p1.example.com/?url=") {
		t.Fatalf("unexpected parser iframe playback: %+v", mp.Playback)
	}
	if len(mp.Playback.FallbackParsers) != 1 {
		t.Fatalf("expected 1 fallback parser, got %d", len(mp.Playback.FallbackParsers))
	}

	// 3. VIP episode: guest without trysee gets preview (default groupTrysee=60), VIP user gets full playback
	mVipGuest, err := svc.ResolvePlayback(ctx, ep2.ID)
	if err != nil {
		t.Fatalf("guest preview ep2: %v", err)
	}
	if !mVipGuest.Playback.PreviewOnly || mVipGuest.Playback.PreviewSec != 60 {
		t.Fatalf("expected 60s preview for guest, got preview=%v sec=%d", mVipGuest.Playback.PreviewOnly, mVipGuest.Playback.PreviewSec)
	}
	future := time.Now().Add(24 * time.Hour)
	vipGrp := domain.MemberGroup{Code: "vip_gold", Name: "黄金VIP", Level: 2, CanWatchVIP: true, AdFree: true, IsEnabled: true}
	db.Create(&vipGrp)
	vipUser := &domain.User{ID: 10, Username: "vip1", Role: "member", GroupID: vipGrp.ID, VIPExpireAt: &future}
	mVipFull, err := svc.ResolvePlaybackForUser(ctx, ep2.ID, vipUser)
	if err != nil {
		t.Fatalf("vip full ep2: %v", err)
	}
	if mVipFull.Playback.PreviewOnly || !mVipFull.Playback.AdFree {
		t.Fatalf("expected full ad-free playback for VIP user, got %+v", mVipFull.Playback)
	}

	// 4. CategoryPopedom 5D matrix blocks playback when play=false & trysee=false
	catKey := fmt.Sprintf("%d", cat.ID)
	restrictedGrp := domain.MemberGroup{
		Code: "basic_locked", Name: "受限会员", Level: 1, TryseeSec: 30, IsEnabled: true,
		CategoryPopedom: domain.JSONMap{
			catKey: map[string]any{"list": true, "detail": true, "play": false, "trysee": false},
		},
	}
	db.Create(&restrictedGrp)
	basicUser := &domain.User{ID: 11, Username: "basic1", Role: "member", GroupID: restrictedGrp.ID}
	if _, err := svc.ResolvePlaybackForUser(ctx, ep1.ID, basicUser); !errors.Is(err, ErrVIPRequired) {
		t.Fatalf("expected ErrVIPRequired from CategoryPopedom block, got %v", err)
	}

	// 5. TVOD video requires purchase unless unlocked or admin
	tvodVid := domain.Video{CategoryID: cat.ID, Slug: "tvod-film", Title: "付费大片", TVODPriceCents: 990, Status: 1}
	db.Create(&tvodVid)
	tvodEp := domain.VideoEpisode{VideoID: tvodVid.ID, SourceID: srcM3U8.ID, EpisodeNo: 1, Title: "正片", PlayURL: "https://cdn.example.com/tvod.m3u8"}
	db.Create(&tvodEp)
	if _, err := svc.ResolvePlaybackForUser(ctx, tvodEp.ID, basicUser); !errors.Is(err, ErrTVODRequired) {
		t.Fatalf("expected ErrTVODRequired, got %v", err)
	}
	db.Create(&domain.UserPurchase{UserID: basicUser.ID, VideoID: tvodVid.ID})
	if mUnlocked, err := svc.ResolvePlaybackForUser(ctx, tvodEp.ID, basicUser); err != nil || mUnlocked.Playback.PreviewOnly {
		t.Fatalf("expected unlocked TVOD playback, err=%v preview=%v", err, mUnlocked)
	}
}
