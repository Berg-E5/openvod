package community

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestGovernanceAuditAndSensitiveWordMasking(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.SystemSetting{}, &domain.Comment{}, &domain.Guestbook{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := NewService(db)
	ctx := context.Background()

	// Enable pre-audit + sensitive words + require login for guestbook
	cfg := DefaultGovernanceConfig()
	cfg.CommentAudit = true
	cfg.GbookRequireLogin = true
	cfg.SensitiveWords = []string{"赌博", "违禁词"}
	if err := svc.SaveGovernance(ctx, cfg); err != nil {
		t.Fatalf("save governance: %v", err)
	}

	// Guestbook without login should fail
	if _, err := svc.PostGuestbook(ctx, nil, "127.0.0.1", PostGuestbookInput{Content: "求片测试"}); err == nil {
		t.Fatalf("expected error posting guestbook anonymously when gbook_require_login=true")
	}

	// Comment should sanitize sensitive words and enter pending status=0
	vidID := int64(101)
	c, err := svc.PostComment(ctx, nil, "127.0.0.1", PostCommentInput{
		VideoID:    &vidID,
		AuthorName: "测试用户",
		Content:    "这部剧真好看，没有赌博也没有违禁词！",
	})
	if err != nil {
		t.Fatalf("post comment: %v", err)
	}
	if c.Status != 0 {
		t.Fatalf("expected pending status=0, got %d", c.Status)
	}
	if c.Content != "这部剧真好看，没有***也没有***！" {
		t.Fatalf("expected sensitive words masked, got %q", c.Content)
	}

	// Public list must NOT show pending comment
	pubList, _ := svc.ListComments(ctx, &vidID, false)
	if len(pubList) != 0 {
		t.Fatalf("expected 0 public comments before approval, got %d", len(pubList))
	}

	// Approve comment -> now visible publicly
	if err := svc.ApproveComment(ctx, c.ID); err != nil {
		t.Fatalf("approve comment: %v", err)
	}
	pubList2, _ := svc.ListComments(ctx, &vidID, false)
	if len(pubList2) != 1 {
		t.Fatalf("expected 1 public comment after approval, got %d", len(pubList2))
	}
}
