package catalog

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- 1. Video Recycle Bin (Soft-deleted via gorm.DeletedAt) ---

func (s *Service) RestoreVideos(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errors.New("请先勾选要恢复的影片")
	}
	res := s.db.WithContext(ctx).Unscoped().Model(&domain.Video{}).
		Where("id IN ? AND deleted_at IS NOT NULL", ids).
		Update("deleted_at", nil)
	return res.RowsAffected, res.Error
}

func (s *Service) PurgeVideos(ctx context.Context, ids []int64, purgeAll bool) (int64, error) {
	var targetIDs []int64
	if purgeAll {
		if err := s.db.WithContext(ctx).Unscoped().Model(&domain.Video{}).
			Where("deleted_at IS NOT NULL").Pluck("id", &targetIDs).Error; err != nil {
			return 0, err
		}
	} else {
		if len(ids) == 0 {
			return 0, errors.New("请先勾选要彻底删除的影片")
		}
		targetIDs = ids
	}
	if len(targetIDs) == 0 {
		return 0, nil
	}
	var deleted int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_ = tx.Where("video_id IN ?", targetIDs).Delete(&domain.VideoEpisode{}).Error
		_ = tx.Where("video_id IN ?", targetIDs).Delete(&domain.VideoDownload{}).Error
		_ = tx.Where("video_id IN ?", targetIDs).Delete(&domain.TopicVideo{}).Error
		_ = tx.Where("video_id IN ?", targetIDs).Delete(&domain.VideoTag{}).Error
		res := tx.Unscoped().Where("id IN ?", targetIDs).Delete(&domain.Video{})
		deleted = res.RowsAffected
		return res.Error
	})
	return deleted, err
}

func (s *Service) RecycleBinCount(ctx context.Context) int64 {
	var cnt int64
	_ = s.db.WithContext(ctx).Unscoped().Model(&domain.Video{}).Where("deleted_at IS NOT NULL").Count(&cnt).Error
	return cnt
}

// --- 2. MacCMS-Grade Filter-Based Global Batch Operations (vod/batch) ---

type BatchByFilterRequest struct {
	CategoryID       int64  `json:"category_id"`
	Status           *int16 `json:"status"`
	SourceID         int64  `json:"source_id"` // -1 = no episodes, >0 = specific source
	PicFilter        string `json:"pic"`       // empty | remote | local
	Keyword          string `json:"keyword"`
	Action           string `json:"action"` // publish | unpublish | move_category | feature | unfeature | random_hits | delete | purge_source_episodes
	TargetCategoryID int64  `json:"target_category_id"`
	TargetSourceID   int64  `json:"target_source_id"`
	HitsMin          int    `json:"hits_min"`
	HitsMax          int    `json:"hits_max"`
	DryRun           bool   `json:"dry_run"`
}

type BatchByFilterResult struct {
	Matched  int64 `json:"matched"`
	Affected int64 `json:"affected"`
	DryRun   bool  `json:"dry_run"`
}

func (s *Service) applyAdminVideoFilters(tx *gorm.DB, q AdminVideoQuery) *gorm.DB {
	if q.Recycle {
		tx = tx.Unscoped().Where("videos.deleted_at IS NOT NULL")
	}
	if q.CategoryID > 0 {
		tx = tx.Where("videos.category_id = ?", q.CategoryID)
	}
	if q.Status != nil {
		tx = tx.Where("videos.status = ?", *q.Status)
	}
	if q.SourceID == -1 {
		tx = tx.Where("NOT EXISTS (SELECT 1 FROM video_episodes ve WHERE ve.video_id = videos.id)")
	} else if q.SourceID > 0 {
		tx = tx.Where("EXISTS (SELECT 1 FROM video_episodes ve WHERE ve.video_id = videos.id AND ve.source_id = ?)", q.SourceID)
	}
	switch strings.ToLower(strings.TrimSpace(q.PicFilter)) {
	case "empty":
		tx = tx.Where("TRIM(COALESCE(videos.poster_url, '')) = ''")
	case "remote":
		tx = tx.Where("videos.poster_url LIKE 'http://%' OR videos.poster_url LIKE 'https://%'")
	case "local":
		tx = tx.Where("videos.poster_url LIKE '/media/%'")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("videos.title LIKE ? OR videos.sub_title LIKE ? OR videos.slug LIKE ?", like, like, like)
	}
	return tx
}

func (s *Service) BatchUpdateVideosByFilter(ctx context.Context, req BatchByFilterRequest) (*BatchByFilterResult, error) {
	tx := s.applyAdminVideoFilters(s.db.WithContext(ctx).Model(&domain.Video{}), AdminVideoQuery{
		CategoryID: req.CategoryID,
		Status:     req.Status,
		SourceID:   req.SourceID,
		PicFilter:  req.PicFilter,
		Keyword:    req.Keyword,
	})
	var ids []int64
	if err := tx.Pluck("videos.id", &ids).Error; err != nil {
		return nil, err
	}
	out := &BatchByFilterResult{
		Matched: int64(len(ids)),
		DryRun:  req.DryRun,
	}
	if req.DryRun || len(ids) == 0 {
		return out, nil
	}

	switch req.Action {
	case "publish":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", ids).Update("status", domain.VideoStatusPublished)
		out.Affected = res.RowsAffected
		return out, res.Error
	case "unpublish":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", ids).Update("status", domain.VideoStatusDraft)
		out.Affected = res.RowsAffected
		return out, res.Error
	case "move_category":
		if req.TargetCategoryID <= 0 {
			return nil, errors.New("请选择目标分类")
		}
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", ids).Update("category_id", req.TargetCategoryID)
		out.Affected = res.RowsAffected
		return out, res.Error
	case "feature":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", ids).Update("is_featured", true)
		out.Affected = res.RowsAffected
		return out, res.Error
	case "unfeature":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", ids).Update("is_featured", false)
		out.Affected = res.RowsAffected
		return out, res.Error
	case "random_hits":
		minV := req.HitsMin
		maxV := req.HitsMax
		if minV < 0 {
			minV = 100
		}
		if maxV <= minV {
			maxV = minV + 1000
		}
		span := maxV - minV + 1
		for _, id := range ids {
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(span)))
			hits := int64(minV) + n.Int64()
			if err := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id = ?", id).Update("hits_total", hits).Error; err == nil {
				out.Affected++
			}
		}
		return out, nil
	case "purge_source_episodes":
		if req.TargetSourceID <= 0 {
			return nil, errors.New("请选择要清空剧集的播放线路")
		}
		res := s.db.WithContext(ctx).Where("video_id IN ? AND source_id = ?", ids, req.TargetSourceID).Delete(&domain.VideoEpisode{})
		out.Affected = res.RowsAffected
		return out, res.Error
	case "delete":
		res := s.db.WithContext(ctx).Where("id IN ?", ids).Delete(&domain.Video{})
		out.Affected = res.RowsAffected
		return out, res.Error
	default:
		return nil, errors.New("不支持的全库批处理动作")
	}
}

// --- 3. MacCMS-Grade Data Replace Rescue Tool (datareplace) ---

type DataReplaceRequest struct {
	Table   string `json:"table"`
	Field   string `json:"field"`
	Search  string `json:"search"`
	Replace string `json:"replace"`
	DryRun  bool   `json:"dry_run"`
}

type DataReplaceResult struct {
	Table   string `json:"table"`
	Field   string `json:"field"`
	Matched int64  `json:"matched"`
	Updated int64  `json:"updated"`
	DryRun  bool   `json:"dry_run"`
}

var allowedDataReplaceColumns = map[string]map[string]bool{
	"videos": {
		"poster_url":   true,
		"backdrop_url": true,
		"synopsis":     true,
		"title":        true,
		"sub_title":    true,
		"remarks":      true,
	},
	"video_episodes": {
		"play_url": true,
		"title":    true,
	},
	"video_downloads": {
		"download_url": true,
		"title":        true,
		"extract_code": true,
	},
	"articles": {
		"cover_url":    true,
		"content_html": true,
		"summary":      true,
		"title":        true,
	},
}

func (s *Service) DataReplace(ctx context.Context, req DataReplaceRequest) (*DataReplaceResult, error) {
	tbl := strings.ToLower(strings.TrimSpace(req.Table))
	col := strings.ToLower(strings.TrimSpace(req.Field))
	cols, ok := allowedDataReplaceColumns[tbl]
	if !ok || !cols[col] {
		return nil, errors.New("不支持替换该数据表或字段（已受白名单保护）")
	}
	if req.Search == "" {
		return nil, errors.New("被替换内容不能为空")
	}

	like := "%" + req.Search + "%"
	var matched int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE %s LIKE ?", tbl, col)
	if err := s.db.WithContext(ctx).Raw(countSQL, like).Scan(&matched).Error; err != nil {
		return nil, err
	}

	res := &DataReplaceResult{
		Table:   tbl,
		Field:   col,
		Matched: matched,
		DryRun:  req.DryRun,
	}
	if req.DryRun || matched == 0 {
		return res, nil
	}

	updSQL := fmt.Sprintf("UPDATE %s SET %s = REPLACE(%s, ?, ?) WHERE %s LIKE ?", tbl, col, col, col)
	tx := s.db.WithContext(ctx).Exec(updSQL, req.Search, req.Replace, like)
	if tx.Error != nil {
		return nil, tx.Error
	}
	res.Updated = tx.RowsAffected
	return res, nil
}

// --- 4. MacCMS-Grade Batch PlaySource Maintenance (batchplayer) ---

type BatchPlaySourcesRequest struct {
	IDs           []int64 `json:"ids"`
	Action        string  `json:"action"` // enable | disable | delete | set_parser | purge_episodes
	PrimaryParser string  `json:"primary_parser"`
	BackupParser  string  `json:"backup_parser"`
	SourceType    string  `json:"source_type"`
}

func (s *Service) BatchPlaySources(ctx context.Context, req BatchPlaySourcesRequest) (int64, error) {
	if len(req.IDs) == 0 {
		return 0, errors.New("请先勾选至少一条播放线路")
	}
	switch req.Action {
	case "enable":
		res := s.db.WithContext(ctx).Model(&domain.PlaySource{}).Where("id IN ?", req.IDs).Update("is_enabled", true)
		return res.RowsAffected, res.Error
	case "disable":
		res := s.db.WithContext(ctx).Model(&domain.PlaySource{}).Where("id IN ?", req.IDs).Update("is_enabled", false)
		return res.RowsAffected, res.Error
	case "set_parser":
		var sources []domain.PlaySource
		if err := s.db.WithContext(ctx).Where("id IN ?", req.IDs).Find(&sources).Error; err != nil {
			return 0, err
		}
		var updated int64
		for _, src := range sources {
			cfg := src.ParserConfig
			if cfg == nil {
				cfg = domain.JSONMap{}
			}
			cfg["primary_parser"] = strings.TrimSpace(req.PrimaryParser)
			if strings.TrimSpace(req.BackupParser) != "" {
				cfg["backup_parser"] = strings.TrimSpace(req.BackupParser)
			}
			if strings.TrimSpace(req.PrimaryParser) != "" {
				cfg["mode"] = "parser"
				if req.SourceType != "" {
					src.SourceType = req.SourceType
				}
			}
			src.ParserConfig = cfg
			if err := s.db.WithContext(ctx).Save(&src).Error; err == nil {
				updated++
			}
		}
		return updated, nil
	case "purge_episodes":
		res := s.db.WithContext(ctx).Where("source_id IN ?", req.IDs).Delete(&domain.VideoEpisode{})
		return res.RowsAffected, res.Error
	case "delete":
		var deleted int64
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			_ = tx.Where("source_id IN ?", req.IDs).Delete(&domain.VideoEpisode{}).Error
			res := tx.Where("id IN ?", req.IDs).Delete(&domain.PlaySource{})
			deleted = res.RowsAffected
			return res.Error
		})
		return deleted, err
	default:
		return 0, errors.New("不支持的线路批量操作")
	}
}

type PlaySourceSortItem struct {
	ID        int64 `json:"id"`
	SortOrder int   `json:"sort_order"`
}

func (s *Service) SavePlaySourcesSort(ctx context.Context, items []PlaySourceSortItem) (int, error) {
	updated := 0
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, it := range items {
			if it.ID <= 0 {
				continue
			}
			if err := tx.Model(&domain.PlaySource{}).Where("id = ?", it.ID).Update("sort_order", it.SortOrder).Error; err != nil {
				return err
			}
			updated++
		}
		return nil
	})
	return updated, err
}
