package identity

import (
	"context"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/mailer"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestEmailVerificationAndPasswordReset(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_ = db.AutoMigrate(&domain.User{}, &domain.SystemSetting{}, &domain.AuditLog{})

	cfg := &config.Config{}
	cfg.App.Name = "OpenVOD"
	jwtMgr := security.NewJWTManager("test-secret-123456789", time.Hour)
	svc := NewService(db, jwtMgr, cfg, "")
	mem := cache.NewMemoryStore()
	mailSvc := mailer.NewService(db)

	var sentCode string
	mailSvc.SetSendHook(func(_ mailer.SMTPConfig, _, subject, _ string) error {
		if len(subject) >= 6 {
			sentCode = subject[len(subject)-6:]
		}
		return nil
	})
	_ = mailSvc.SaveConfig(context.Background(), mailer.SMTPConfig{Enabled: true, Host: "smtp.local", Port: 465})

	ctx := context.Background()
	_, err = svc.Register(ctx, RegisterRequest{
		Username: "alice",
		Email:    "alice@example.com",
		Password: "oldpassword1",
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	if err := svc.SendEmailCode(ctx, mem, mailSvc, "alice@example.com", "reset_password"); err != nil {
		t.Fatalf("send reset code: %v", err)
	}
	if len(sentCode) != 6 {
		t.Fatalf("expected 6-digit code, got %q", sentCode)
	}

	if err := svc.ResetPasswordWithEmailCode(ctx, mem, "alice@example.com", sentCode, "newpassword2"); err != nil {
		t.Fatalf("reset password failed: %v", err)
	}

	// Verify old password fails and new password succeeds
	if _, err := svc.Login(ctx, LoginRequest{Identifier: "alice", Password: "oldpassword1"}, "127.0.0.1"); err == nil {
		t.Fatalf("expected old password to fail")
	}
	if _, err := svc.Login(ctx, LoginRequest{Identifier: "alice", Password: "newpassword2"}, "127.0.0.1"); err != nil {
		t.Fatalf("expected new password to succeed: %v", err)
	}
}
