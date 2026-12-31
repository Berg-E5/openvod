package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/mailer"
	"golang.org/x/crypto/bcrypt"
)

func emailCodeKey(purpose, email string) string {
	return "openvod:ecode:" + strings.ToLower(strings.TrimSpace(purpose)) + ":" + strings.ToLower(strings.TrimSpace(email))
}

// SendEmailCode generates a 6-digit security code, stores it in Cache (10m TTL), and dispatches via SMTP.
func (s *Service) SendEmailCode(ctx context.Context, store cache.Store, mailSvc *mailer.Service, email, purpose string) error {
	if store == nil || mailSvc == nil {
		return errors.New("邮件验证码服务未初始化")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return errors.New("请输入有效的邮箱地址")
	}
	if purpose != "register" && purpose != "reset_password" {
		return errors.New("无效的验证码用途")
	}
	if purpose == "reset_password" {
		var u domain.User
		if err := s.db.WithContext(ctx).Where("LOWER(email) = ?", email).First(&u).Error; err != nil {
			return errors.New("该邮箱尚未注册账号")
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", 100000+n.Int64())
	if err := mailSvc.SendVerificationCode(ctx, email, s.cfg.App.Name, code, purpose); err != nil {
		return err
	}
	return store.Set(ctx, emailCodeKey(purpose, email), code, 10*time.Minute)
}

// VerifyAndConsumeEmailCode validates a 6-digit code and deletes it immediately after use.
func (s *Service) VerifyAndConsumeEmailCode(ctx context.Context, store cache.Store, email, purpose, code string) error {
	if store == nil {
		return errors.New("缓存服务未就绪")
	}
	key := emailCodeKey(purpose, email)
	expected, ok := store.Get(ctx, key)
	if !ok || expected == "" || strings.TrimSpace(code) != expected {
		return errors.New("邮箱验证码无效或已过期")
	}
	_ = store.Del(ctx, key)
	return nil
}

// ResetPasswordWithEmailCode verifies the email code and resets the member's password safely.
func (s *Service) ResetPasswordWithEmailCode(ctx context.Context, store cache.Store, email, code, newPassword string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if len(newPassword) < 6 {
		return errors.New("新密码长度不能少于 6 位")
	}
	if err := s.VerifyAndConsumeEmailCode(ctx, store, email, "reset_password", code); err != nil {
		return err
	}
	var u domain.User
	if err := s.db.WithContext(ctx).Where("LOWER(email) = ?", email).First(&u).Error; err != nil {
		return errors.New("该邮箱对应的账号不存在")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Model(&u).Update("password_hash", string(hash)).Error
}
