package community

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// SiteConfig stores cross-theme persistent global site configuration (mirrors MacCMS system/config).
type SiteConfig struct {
	SiteName        string `json:"site_name"`
	SiteURL         string `json:"site_url"`
	LogoURL         string `json:"logo_url"`
	FaviconURL      string `json:"favicon_url"`
	ICPNo           string `json:"icp_no"`
	ContactEmail    string `json:"contact_email"`
	HeadCode        string `json:"head_code"`
	FooterCode      string `json:"footer_code"`
	FooterCopyright string `json:"footer_copyright"`
}

func (s *Service) GetSiteConfig(ctx context.Context, fallbackName string) SiteConfig {
	name := strings.TrimSpace(fallbackName)
	if name == "" {
		name = "OpenVOD"
	}
	cfg := SiteConfig{
		SiteName:        name,
		FooterCopyright: "© " + time.Now().Format("2006") + " " + name + " · Powered by OpenVOD CMS",
	}
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "site", "config").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		var stored SiteConfig
		if json.Unmarshal(raw, &stored) == nil {
			if strings.TrimSpace(stored.SiteName) != "" {
				cfg.SiteName = strings.TrimSpace(stored.SiteName)
			}
			cfg.SiteURL = strings.TrimSpace(stored.SiteURL)
			cfg.LogoURL = strings.TrimSpace(stored.LogoURL)
			cfg.FaviconURL = strings.TrimSpace(stored.FaviconURL)
			cfg.ICPNo = strings.TrimSpace(stored.ICPNo)
			cfg.ContactEmail = strings.TrimSpace(stored.ContactEmail)
			cfg.HeadCode = stored.HeadCode
			cfg.FooterCode = stored.FooterCode
			if strings.TrimSpace(stored.FooterCopyright) != "" {
				cfg.FooterCopyright = strings.TrimSpace(stored.FooterCopyright)
			}
		}
	}
	return cfg
}

func (s *Service) SaveSiteConfig(ctx context.Context, cfg SiteConfig) error {
	cfg.SiteName = strings.TrimSpace(cfg.SiteName)
	cfg.SiteURL = strings.TrimRight(strings.TrimSpace(cfg.SiteURL), "/")
	cfg.LogoURL = strings.TrimSpace(cfg.LogoURL)
	cfg.FaviconURL = strings.TrimSpace(cfg.FaviconURL)
	cfg.ICPNo = strings.TrimSpace(cfg.ICPNo)
	cfg.ContactEmail = strings.TrimSpace(cfg.ContactEmail)
	cfg.FooterCopyright = strings.TrimSpace(cfg.FooterCopyright)

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "site",
		KeyName:   "config",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}
