package community

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// GovernanceConfig mirrors MacCMS system/configcomment.html & configuser.html UGC/Member switches.
type GovernanceConfig struct {
	CommentEnabled      bool     `json:"comment_enabled"`
	CommentAudit        bool     `json:"comment_audit"`         // true => new comments saved as status=0 until approved
	CommentRequireLogin bool     `json:"comment_require_login"`
	GbookEnabled        bool     `json:"gbook_enabled"`
	GbookAudit          bool     `json:"gbook_audit"`
	GbookRequireLogin   bool     `json:"gbook_require_login"`
	AllowRegister       bool     `json:"allow_register"`
	MaintenanceMode     bool     `json:"maintenance_mode"`
	MaintenanceNotice   string   `json:"maintenance_notice"`
	SensitiveWords      []string `json:"sensitive_words"`
}

func DefaultGovernanceConfig() GovernanceConfig {
	return GovernanceConfig{
		CommentEnabled:      true,
		CommentAudit:        false,
		CommentRequireLogin: false,
		GbookEnabled:        true,
		GbookAudit:          false,
		GbookRequireLogin:   false,
		AllowRegister:       true,
		MaintenanceMode:     false,
		MaintenanceNotice:   "系统正在例行维护升级，请稍后访问。",
		SensitiveWords:      []string{},
	}
}

func (s *Service) GetGovernance(ctx context.Context) GovernanceConfig {
	cfg := DefaultGovernanceConfig()
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "site", "governance").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

func (s *Service) SaveGovernance(ctx context.Context, cfg GovernanceConfig) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "site",
		KeyName:   "governance",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}

// SanitizeSensitiveWords masks configured banned words with "***".
func (cfg GovernanceConfig) SanitizeSensitiveWords(text string) string {
	out := text
	for _, w := range cfg.SensitiveWords {
		word := strings.TrimSpace(w)
		if word == "" {
			continue
		}
		out = strings.ReplaceAll(out, word, "***")
	}
	return out
}

func (s *Service) ApproveComment(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Model(&domain.Comment{}).Where("id = ?", id).Update("status", 1).Error
}
