package community

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// AppClientConfig stores mobile app distribution, version check, and anti-blocking domain config.
type AppClientConfig struct {
	AppName            string   `json:"app_name"`
	LatestVersion      string   `json:"latest_version"`
	MinVersion         string   `json:"min_version"`
	ForceUpdate        bool     `json:"force_update"`
	AndroidDownloadURL string   `json:"android_download_url"`
	IOSDownloadURL     string   `json:"ios_download_url"`
	ReleaseNotes       string   `json:"release_notes"`
	BackupDomains      []string `json:"backup_domains"`
	Announcement       string   `json:"announcement"`
	SplashImageURL     string   `json:"splash_image_url"`
}

func (s *Service) GetAppConfig(ctx context.Context, fallbackName string) AppClientConfig {
	name := strings.TrimSpace(fallbackName)
	if name == "" {
		name = "OpenVOD"
	}
	cfg := AppClientConfig{
		AppName:       name,
		LatestVersion: "2.2.0",
		MinVersion:    "1.0.0",
		ReleaseNotes:  "原生 ExoPlayer/AVPlayer 硬解播放、手势快进调音、实时弹幕、多线路自动容灾与离线续播记录。",
		BackupDomains: []string{},
	}
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "app", "config").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		var stored AppClientConfig
		if json.Unmarshal(raw, &stored) == nil {
			if strings.TrimSpace(stored.AppName) != "" {
				cfg.AppName = strings.TrimSpace(stored.AppName)
			}
			if strings.TrimSpace(stored.LatestVersion) != "" {
				cfg.LatestVersion = strings.TrimSpace(stored.LatestVersion)
			}
			if strings.TrimSpace(stored.MinVersion) != "" {
				cfg.MinVersion = strings.TrimSpace(stored.MinVersion)
			}
			cfg.ForceUpdate = stored.ForceUpdate
			cfg.AndroidDownloadURL = strings.TrimSpace(stored.AndroidDownloadURL)
			cfg.IOSDownloadURL = strings.TrimSpace(stored.IOSDownloadURL)
			if strings.TrimSpace(stored.ReleaseNotes) != "" {
				cfg.ReleaseNotes = strings.TrimSpace(stored.ReleaseNotes)
			}
			cfg.BackupDomains = cleanDomainList(stored.BackupDomains)
			cfg.Announcement = strings.TrimSpace(stored.Announcement)
			cfg.SplashImageURL = strings.TrimSpace(stored.SplashImageURL)
		}
	}
	return cfg
}

func (s *Service) SaveAppConfig(ctx context.Context, cfg AppClientConfig) error {
	cfg.AppName = strings.TrimSpace(cfg.AppName)
	cfg.LatestVersion = strings.TrimSpace(cfg.LatestVersion)
	if cfg.LatestVersion == "" {
		cfg.LatestVersion = "1.0.0"
	}
	cfg.MinVersion = strings.TrimSpace(cfg.MinVersion)
	if cfg.MinVersion == "" {
		cfg.MinVersion = "1.0.0"
	}
	cfg.AndroidDownloadURL = strings.TrimSpace(cfg.AndroidDownloadURL)
	cfg.IOSDownloadURL = strings.TrimSpace(cfg.IOSDownloadURL)
	cfg.ReleaseNotes = strings.TrimSpace(cfg.ReleaseNotes)
	cfg.BackupDomains = cleanDomainList(cfg.BackupDomains)
	cfg.Announcement = strings.TrimSpace(cfg.Announcement)
	cfg.SplashImageURL = strings.TrimSpace(cfg.SplashImageURL)

	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "app",
		KeyName:   "config",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}

func cleanDomainList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range in {
		u := strings.TrimRight(strings.TrimSpace(raw), "/")
		if u == "" {
			continue
		}
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			u = "https://" + u
		}
		if _, dup := seen[u]; dup {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// RenderIOSMobileConfig generates an Apple WebClip .mobileconfig profile that installs
// the VOD site onto the iPhone/iPad Home Screen in full-screen standalone mode without App Store review.
func RenderIOSMobileConfig(appName, baseURL string) string {
	name := strings.TrimSpace(appName)
	if name == "" {
		name = "OpenVOD"
	}
	target := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if target == "" {
		target = "https://lumavod.com"
	}
	host := "openvod.local"
	if parsed, err := url.Parse(target); err == nil && parsed.Hostname() != "" {
		host = parsed.Hostname()
	}

	// Deterministic UUIDs derived from host so re-installing upgrades cleanly instead of duplicating
	h1 := sha256.Sum256([]byte("openvod-profile-" + host))
	h2 := sha256.Sum256([]byte("openvod-webclip-" + host))
	uuid1 := formatDeterministicUUID(h1[:16])
	uuid2 := formatDeterministicUUID(h2[:16])

	safeName := html.EscapeString(name)
	safeURL := html.EscapeString(target + "/")
	safeIdent := html.EscapeString("com.openvod.webclip." + host)

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>PayloadContent</key>
  <array>
    <dict>
      <key>FullScreen</key>
      <true/>
      <key>IgnoreManifestScope</key>
      <true/>
      <key>IsRemovable</key>
      <true/>
      <key>Label</key>
      <string>%s</string>
      <key>PayloadDescription</key>
      <string>将 %s 安装到主屏幕，全屏极速观影永不掉签</string>
      <key>PayloadDisplayName</key>
      <string>%s</string>
      <key>PayloadIdentifier</key>
      <string>%s.clip</string>
      <key>PayloadType</key>
      <string>com.apple.webClip.managed</string>
      <key>PayloadUUID</key>
      <string>%s</string>
      <key>PayloadVersion</key>
      <integer>1</integer>
      <key>Precomposed</key>
      <true/>
      <key>URL</key>
      <string>%s</string>
    </dict>
  </array>
  <key>PayloadDescription</key>
  <string>安装后在主屏幕一键打开 %s，全屏无地址栏、免签永不掉签</string>
  <key>PayloadDisplayName</key>
  <string>%s 官方极速版</string>
  <key>PayloadIdentifier</key>
  <string>%s</string>
  <key>PayloadOrganization</key>
  <string>%s</string>
  <key>PayloadRemovalDisallowed</key>
  <false/>
  <key>PayloadType</key>
  <string>Configuration</string>
  <key>PayloadUUID</key>
  <string>%s</string>
  <key>PayloadVersion</key>
  <integer>1</integer>
</dict>
</plist>
`, safeName, safeName, safeName, safeIdent, uuid2, safeURL, safeName, safeName, safeIdent, safeName, uuid1)
}

func formatDeterministicUUID(b []byte) string {
	h := strings.ToUpper(hex.EncodeToString(b))
	return fmt.Sprintf("%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
}
