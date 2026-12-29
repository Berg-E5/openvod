package database

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// BackupBundle models a cross-dialect portable JSON backup of all core OpenVOD content & settings.
type BackupBundle struct {
	Version        string                  `json:"version"`
	ExportedAt     time.Time               `json:"exported_at"`
	Counts         map[string]int          `json:"counts"`
	Categories     []domain.Category       `json:"categories"`
	Videos         []domain.Video          `json:"videos"`
	PlaySources    []domain.PlaySource     `json:"play_sources"`
	VideoEpisodes  []domain.VideoEpisode   `json:"video_episodes"`
	VideoDownloads []domain.VideoDownload  `json:"video_downloads"`
	Topics         []domain.Topic          `json:"topics"`
	TopicVideos    []domain.TopicVideo     `json:"topic_videos"`
	Actors         []domain.Actor          `json:"actors"`
	Articles       []domain.Article        `json:"articles"`
	MemberGroups   []domain.MemberGroup    `json:"member_groups"`
	CollectSources []domain.CollectSource  `json:"collect_sources"`
	CollectMaps    []domain.CollectMapping `json:"collect_mappings"`
	FriendLinks    []domain.FriendLink     `json:"friend_links"`
	AdSlots        []domain.AdSlot         `json:"ad_slots"`
	SystemSettings []domain.SystemSetting  `json:"system_settings"`
}

func ExportJSONBackup(ctx context.Context, db *gorm.DB, appVersion string) ([]byte, error) {
	b := BackupBundle{
		Version:    appVersion,
		ExportedAt: time.Now(),
		Counts:     map[string]int{},
	}
	tx := db.WithContext(ctx)
	_ = tx.Order("id ASC").Find(&b.Categories).Error
	_ = tx.Order("id ASC").Find(&b.Videos).Error
	_ = tx.Order("id ASC").Find(&b.PlaySources).Error
	_ = tx.Order("id ASC").Find(&b.VideoEpisodes).Error
	_ = tx.Order("id ASC").Find(&b.VideoDownloads).Error
	_ = tx.Order("id ASC").Find(&b.Topics).Error
	_ = tx.Find(&b.TopicVideos).Error
	_ = tx.Order("id ASC").Find(&b.Actors).Error
	_ = tx.Order("id ASC").Find(&b.Articles).Error
	_ = tx.Order("id ASC").Find(&b.MemberGroups).Error
	_ = tx.Order("id ASC").Find(&b.CollectSources).Error
	_ = tx.Order("id ASC").Find(&b.CollectMaps).Error
	_ = tx.Order("id ASC").Find(&b.FriendLinks).Error
	_ = tx.Find(&b.AdSlots).Error
	_ = tx.Where("is_secret = ?", false).Find(&b.SystemSettings).Error

	b.Counts["categories"] = len(b.Categories)
	b.Counts["videos"] = len(b.Videos)
	b.Counts["episodes"] = len(b.VideoEpisodes)
	b.Counts["downloads"] = len(b.VideoDownloads)
	b.Counts["topics"] = len(b.Topics)
	b.Counts["actors"] = len(b.Actors)
	b.Counts["articles"] = len(b.Articles)
	b.Counts["collect_sources"] = len(b.CollectSources)
	return json.MarshalIndent(b, "", "  ")
}

// ExportSQLiteSnapshot creates a consistent online hot snapshot using SQLite VACUUM INTO.
func ExportSQLiteSnapshot(ctx context.Context, db *gorm.DB) (string, func(), error) {
	tmpDir, err := os.MkdirTemp("", "openvod-backup-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	target := filepath.Join(tmpDir, "snapshot.db")
	// Escape single quotes in path for SQLite VACUUM INTO
	safePath := strings.ReplaceAll(filepath.ToSlash(target), "'", "''")
	if err := db.WithContext(ctx).Exec(fmt.Sprintf("VACUUM INTO '%s'", safePath)).Error; err != nil {
		cleanup()
		return "", nil, fmt.Errorf("sqlite hot backup failed: %w", err)
	}
	return target, cleanup, nil
}
