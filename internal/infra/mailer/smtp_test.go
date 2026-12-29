package mailer

import (
	"context"
	"strings"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSMTPConfigAndSendCode(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_ = db.AutoMigrate(&domain.SystemSetting{})

	svc := NewService(db)
	ctx := context.Background()

	// Disabled by default
	if err := svc.SendVerificationCode(ctx, "user@example.com", "OpenVOD", "123456", "register"); err == nil {
		t.Fatalf("expected error when SMTP disabled")
	}

	var capturedSubject, capturedBody string
	svc.SetSendHook(func(cfg SMTPConfig, to, subject, htmlBody string) error {
		capturedSubject = subject
		capturedBody = htmlBody
		return nil
	})

	cfg := DefaultSMTPConfig()
	cfg.Enabled = true
	cfg.Host = "smtp.example.com"
	cfg.Username = "noreply@example.com"
	cfg.Password = "secret-pass"
	if err := svc.SaveConfig(ctx, cfg); err != nil {
		t.Fatalf("save smtp config: %v", err)
	}

	// Updating with empty password must retain existing password
	cfg2 := cfg
	cfg2.Password = ""
	cfg2.FromName = "OpenVOD影院"
	if err := svc.SaveConfig(ctx, cfg2); err != nil {
		t.Fatalf("save smtp config2: %v", err)
	}
	reloaded := svc.GetConfig(ctx)
	if reloaded.Password != "secret-pass" || reloaded.FromName != "OpenVOD影院" {
		t.Fatalf("expected password preserved, got %+v", reloaded)
	}

	if err := svc.SendVerificationCode(ctx, "user@example.com", "OpenVOD", "654321", "reset_password"); err != nil {
		t.Fatalf("send code failed: %v", err)
	}
	if !strings.Contains(capturedSubject, "654321") || !strings.Contains(capturedBody, "重置登录密码") {
		t.Fatalf("unexpected email content: subj=%q", capturedSubject)
	}
}
