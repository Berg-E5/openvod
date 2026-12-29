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
	"gorm.io/gorm/clause"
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

// RestoreReport summarizes records upserted during a JSON backup import.
type RestoreReport struct {
	SourceVersion string         `json:"source_version"`
	Restored      map[string]int `json:"restored"`
}

// RestoreJSONBackup safely upserts a portable BackupBundle into any supported DB dialect in a single transaction.
func RestoreJSONBackup(ctx context.Context, db *gorm.DB, raw []byte) (*RestoreReport, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("备份文件内容为空")
	}
	var b BackupBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("备份 JSON 解析失败: %w", err)
	}
	if b.Version == "" && len(b.Categories) == 0 && len(b.Videos) == 0 && len(b.PlaySources) == 0 && len(b.SystemSettings) == 0 {
		return nil, fmt.Errorf("无效的 OpenVOD 备份包结构")
	}

	report := &RestoreReport{
		SourceVersion: b.Version,
		Restored:      map[string]int{},
	}

	upsertAll := clause.OnConflict{UpdateAll: true}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if len(b.Categories) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.Categories).Error; err != nil {
				return fmt.Errorf("restore categories: %w", err)
			}
			report.Restored["categories"] = len(b.Categories)
		}
		if len(b.PlaySources) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.PlaySources).Error; err != nil {
				return fmt.Errorf("restore play_sources: %w", err)
			}
			report.Restored["play_sources"] = len(b.PlaySources)
		}
		if len(b.Videos) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.Videos).Error; err != nil {
				return fmt.Errorf("restore videos: %w", err)
			}
			report.Restored["videos"] = len(b.Videos)
		}
		if len(b.VideoEpisodes) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.VideoEpisodes).Error; err != nil {
				return fmt.Errorf("restore video_episodes: %w", err)
			}
			report.Restored["episodes"] = len(b.VideoEpisodes)
		}
		if len(b.VideoDownloads) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.VideoDownloads).Error; err != nil {
				return fmt.Errorf("restore video_downloads: %w", err)
			}
			report.Restored["downloads"] = len(b.VideoDownloads)
		}
		if len(b.Topics) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.Topics).Error; err != nil {
				return fmt.Errorf("restore topics: %w", err)
			}
			report.Restored["topics"] = len(b.Topics)
		}
		if len(b.TopicVideos) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.TopicVideos).Error; err != nil {
				return fmt.Errorf("restore topic_videos: %w", err)
			}
		}
		if len(b.Actors) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.Actors).Error; err != nil {
				return fmt.Errorf("restore actors: %w", err)
			}
			report.Restored["actors"] = len(b.Actors)
		}
		if len(b.Articles) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.Articles).Error; err != nil {
				return fmt.Errorf("restore articles: %w", err)
			}
			report.Restored["articles"] = len(b.Articles)
		}
		if len(b.MemberGroups) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.MemberGroups).Error; err != nil {
				return fmt.Errorf("restore member_groups: %w", err)
			}
			report.Restored["member_groups"] = len(b.MemberGroups)
		}
		if len(b.CollectSources) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.CollectSources).Error; err != nil {
				return fmt.Errorf("restore collect_sources: %w", err)
			}
			report.Restored["collect_sources"] = len(b.CollectSources)
		}
		if len(b.CollectMaps) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.CollectMaps).Error; err != nil {
				return fmt.Errorf("restore collect_mappings: %w", err)
			}
		}
		if len(b.FriendLinks) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.FriendLinks).Error; err != nil {
				return fmt.Errorf("restore friend_links: %w", err)
			}
			report.Restored["friend_links"] = len(b.FriendLinks)
		}
		if len(b.AdSlots) > 0 {
			if err := tx.Clauses(upsertAll).Create(&b.AdSlots).Error; err != nil {
				return fmt.Errorf("restore ad_slots: %w", err)
			}
			report.Restored["ad_slots"] = len(b.AdSlots)
		}
		if len(b.SystemSettings) > 0 {
			safe := make([]domain.SystemSetting, 0, len(b.SystemSettings))
			for _, s := range b.SystemSettings {
				if !s.IsSecret {
					safe = append(safe, s)
				}
			}
			if len(safe) > 0 {
				if err := tx.Clauses(upsertAll).Create(&safe).Error; err != nil {
					return fmt.Errorf("restore system_settings: %w", err)
				}
				report.Restored["system_settings"] = len(safe)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}
