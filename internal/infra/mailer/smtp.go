package mailer

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// SMTPConfig stores dynamic SMTP settings in system_settings (group="smtp", key="config").
type SMTPConfig struct {
	Enabled                 bool   `json:"enabled"`
	Host                    string `json:"host"`
	Port                    int    `json:"port"`
	Username                string `json:"username"`
	Password                string `json:"password"`
	FromName                string `json:"from_name"`
	FromEmail               string `json:"from_email"`
	UseTLS                  bool   `json:"use_tls"` // true for 465 implicit TLS; false uses STARTTLS if offered (587)
	RequireVerifyOnRegister bool   `json:"require_verify_on_register"`
}

func DefaultSMTPConfig() SMTPConfig {
	return SMTPConfig{
		Enabled:  false,
		Port:     465,
		FromName: "OpenVOD 影院",
		UseTLS:   true,
	}
}

type Service struct {
	db       *gorm.DB
	sendHook func(cfg SMTPConfig, to, subject, htmlBody string) error // optional test hook
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) SetSendHook(fn func(cfg SMTPConfig, to, subject, htmlBody string) error) {
	s.sendHook = fn
}

func (s *Service) GetConfig(ctx context.Context) SMTPConfig {
	cfg := DefaultSMTPConfig()
	if s.db == nil {
		return cfg
	}
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "smtp", "config").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.Port <= 0 {
		cfg.Port = 465
	}
	return cfg
}

func (s *Service) SaveConfig(ctx context.Context, cfg SMTPConfig) error {
	// Keep existing password if caller leaves password blank during update
	if strings.TrimSpace(cfg.Password) == "" {
		existing := s.GetConfig(ctx)
		cfg.Password = existing.Password
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "smtp",
		KeyName:   "config",
		ValueJSON: m,
		IsSecret:  true,
		UpdatedAt: time.Now(),
	}).Error
}

func (s *Service) SendHTML(ctx context.Context, toEmail, subject, htmlBody string) error {
	cfg := s.GetConfig(ctx)
	if !cfg.Enabled {
		return errors.New("站长尚未启用 SMTP 邮件服务")
	}
	toEmail = strings.TrimSpace(toEmail)
	if toEmail == "" || !strings.Contains(toEmail, "@") {
		return errors.New("收件人邮箱格式无效")
	}
	if s.sendHook != nil {
		return s.sendHook(cfg, toEmail, subject, htmlBody)
	}
	if strings.TrimSpace(cfg.Host) == "" {
		return errors.New("SMTP 服务器地址不能为空")
	}
	fromEmail := strings.TrimSpace(cfg.FromEmail)
	if fromEmail == "" {
		fromEmail = strings.TrimSpace(cfg.Username)
	}
	fromName := strings.TrimSpace(cfg.FromName)
	if fromName == "" {
		fromName = "OpenVOD"
	}

	msg := buildMIME(fromName, fromEmail, toEmail, subject, htmlBody)
	addr := fmt.Sprintf("%s:%d", strings.TrimSpace(cfg.Host), cfg.Port)
	tlsCfg := &tls.Config{ServerName: strings.TrimSpace(cfg.Host), MinVersion: tls.VersionTLS12}

	var client *smtp.Client
	var err error
	dialer := &net.Dialer{Timeout: 12 * time.Second}

	if cfg.UseTLS || cfg.Port == 465 {
		conn, dialErr := tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
		if dialErr != nil {
			return fmt.Errorf("SMTP TLS 连接失败: %w", dialErr)
		}
		client, err = smtp.NewClient(conn, strings.TrimSpace(cfg.Host))
	} else {
		conn, dialErr := dialer.DialContext(ctx, "tcp", addr)
		if dialErr != nil {
			return fmt.Errorf("SMTP 连接失败: %w", dialErr)
		}
		client, err = smtp.NewClient(conn, strings.TrimSpace(cfg.Host))
		if err == nil {
			if ok, _ := client.Extension("STARTTLS"); ok {
				if err = client.StartTLS(tlsCfg); err != nil {
					_ = client.Close()
					return fmt.Errorf("SMTP STARTTLS 失败: %w", err)
				}
			}
		}
	}
	if err != nil {
		return fmt.Errorf("创建 SMTP 客户端失败: %w", err)
	}
	defer client.Close()

	if strings.TrimSpace(cfg.Username) != "" {
		auth := smtp.PlainAuth("", strings.TrimSpace(cfg.Username), cfg.Password, strings.TrimSpace(cfg.Host))
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP 认证失败: %w", err)
		}
	}
	if err := client.Mail(fromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(toEmail); err != nil {
		return err
	}
	wc, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := wc.Write([]byte(msg)); err != nil {
		_ = wc.Close()
		return err
	}
	if err := wc.Close(); err != nil {
		return err
	}
	return client.Quit()
}

func (s *Service) SendVerificationCode(ctx context.Context, toEmail, siteName, code, purpose string) error {
	action := "注册验证"
	if purpose == "reset_password" {
		action = "重置登录密码"
	}
	subject := fmt.Sprintf("[%s] 您的%s验证码：%s", siteName, action, code)
	body := fmt.Sprintf(`<!doctype html><html><body style="font-family:system-ui,-apple-system,sans-serif;background:#f4f6f9;padding:28px;color:#0f172a">
<div style="max-width:480px;margin:0 auto;background:#fff;border:1px solid #e5e8ef;border-radius:12px;padding:28px">
  <h2 style="margin:0 0 10px;color:#2563eb">%s · %s</h2>
  <p style="font-size:14px;color:#475569;line-height:1.6">您好！您正在进行 <strong>%s</strong> 操作，本次 6 位安全验证码为：</p>
  <div style="margin:18px 0;padding:14px;text-align:center;font-size:28px;font-weight:700;letter-spacing:6px;background:#eff6ff;color:#1d4ed8;border-radius:8px">%s</div>
  <p style="font-size:12px;color:#64748b">验证码 10 分钟内有效，请勿泄露给他人。如非本人操作请忽略此邮件。</p>
</div></body></html>`, siteName, action, action, code)
	return s.SendHTML(ctx, toEmail, subject, body)
}

func buildMIME(fromName, fromEmail, toEmail, subject, htmlBody string) string {
	encSub := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	encFrom := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(fromName)) + "?="
	var b strings.Builder
	b.WriteString(fmt.Sprintf("From: %s <%s>\r\n", encFrom, fromEmail))
	b.WriteString(fmt.Sprintf("To: <%s>\r\n", toEmail))
	b.WriteString(fmt.Sprintf("Subject: %s\r\n", encSub))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(base64.StdEncoding.EncodeToString([]byte(htmlBody)))
	b.WriteString("\r\n")
	return b.String()
}
