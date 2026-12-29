package community

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestOpsContentArticlesReportsGuestbookLinksPopup(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.Video{}, &domain.Article{}, &domain.VideoReport{}, &domain.Guestbook{}, &domain.FriendLink{}, &domain.SystemSetting{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := NewService(db)
	ctx := context.Background()

	// 1. Article
	art := domain.Article{Title: "2026 年度硬核科幻片盘点", Slug: "scifi-2026", Summary: "年度必看", ContentHTML: "<p>深度影评</p>", Status: 1}
	if err := svc.CreateArticle(ctx, &art); err != nil {
		t.Fatalf("CreateArticle: %v", err)
	}
	det, err := svc.GetArticleBySlug(ctx, "scifi-2026")
	if err != nil || det.Article.Hits != 1 {
		t.Fatalf("GetArticleBySlug: %+v err=%v", det, err)
	}

	// 2. Report
	rep, err := svc.SubmitReport(ctx, "127.0.0.1", SubmitReportInput{VideoID: 1, EpisodeID: 2, SourceCode: "ffm3u8", Reason: "cannot_play", Detail: "加载超时"})
	if err != nil || rep.Status != "open" {
		t.Fatalf("SubmitReport: %+v err=%v", rep, err)
	}
	resRep, err := svc.ResolveReport(ctx, rep.ID, "resolved", "已切备用源")
	if err != nil || resRep.Status != "resolved" {
		t.Fatalf("ResolveReport: %+v err=%v", resRep, err)
	}

	// 3. Guestbook
	gb, err := svc.PostGuestbook(ctx, nil, "127.0.0.1", PostGuestbookInput{AuthorName: "阿明", Category: "request", Content: "求补《沙丘3》"})
	if err != nil {
		t.Fatalf("PostGuestbook: %v", err)
	}
	replied, err := svc.ReplyGuestbook(ctx, gb.ID, "已补充 4K 线路", "fulfilled")
	if err != nil || replied.Status != "fulfilled" {
		t.Fatalf("ReplyGuestbook: %+v err=%v", replied, err)
	}

	// 4. Friend Link & Site Popup
	link := domain.FriendLink{Name: "OpenVOD GitHub", URL: "https://github.com/Berg-E5/openvod", IsEnabled: true}
	if err := svc.CreateFriendLink(ctx, &link); err != nil {
		t.Fatalf("CreateFriendLink: %v", err)
	}
	links, _ := svc.ListFriendLinks(ctx, true)
	if len(links) != 1 {
		t.Fatalf("expected 1 friend link, got %d", len(links))
	}

	if err := svc.SaveSitePopup(ctx, SitePopupConfig{Enabled: true, Title: "防失联通知", ContentHTML: "请收藏永久域名", Version: "v2"}); err != nil {
		t.Fatalf("SaveSitePopup: %v", err)
	}
	pop := svc.GetSitePopup(ctx)
	if !pop.Enabled || pop.Version != "v2" {
		t.Fatalf("unexpected popup: %+v", pop)
	}
}
