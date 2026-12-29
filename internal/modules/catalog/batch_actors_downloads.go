package catalog

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"sort"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- MacCMS-Grade Admin Batch Operations ---

type BatchVideoRequest struct {
	IDs        []int64 `json:"ids"`
	Action     string  `json:"action"` // publish | unpublish | move_category | feature | unfeature | set_vip | unset_vip | random_hits | delete
	CategoryID int64   `json:"category_id"`
	PreviewSec int     `json:"preview_sec"`
	HitsMin    int     `json:"hits_min"`
	HitsMax    int     `json:"hits_max"`
}

func (s *Service) BatchUpdateVideos(ctx context.Context, req BatchVideoRequest) (int64, error) {
	if len(req.IDs) == 0 {
		return 0, errors.New("请先勾选至少一部影片")
	}
	switch req.Action {
	case "publish":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", req.IDs).Update("status", domain.VideoStatusPublished)
		return res.RowsAffected, res.Error
	case "unpublish":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", req.IDs).Update("status", domain.VideoStatusDraft)
		return res.RowsAffected, res.Error
	case "move_category":
		if req.CategoryID <= 0 {
			return 0, errors.New("请选择目标分类")
		}
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", req.IDs).Update("category_id", req.CategoryID)
		return res.RowsAffected, res.Error
	case "feature":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", req.IDs).Update("is_featured", true)
		return res.RowsAffected, res.Error
	case "unfeature":
		res := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id IN ?", req.IDs).Update("is_featured", false)
		return res.RowsAffected, res.Error
	case "set_vip":
		updates := map[string]any{"is_vip": true}
		if req.PreviewSec >= 0 {
			updates["preview_sec"] = req.PreviewSec
		}
		res := s.db.WithContext(ctx).Model(&domain.VideoEpisode{}).Where("video_id IN ?", req.IDs).Updates(updates)
		return res.RowsAffected, res.Error
	case "unset_vip":
		res := s.db.WithContext(ctx).Model(&domain.VideoEpisode{}).Where("video_id IN ?", req.IDs).Updates(map[string]any{"is_vip": false, "preview_sec": 0})
		return res.RowsAffected, res.Error
	case "random_hits":
		minV := req.HitsMin
		maxV := req.HitsMax
		if minV < 0 {
			minV = 100
		}
		if maxV <= minV {
			maxV = minV + 1000
		}
		var updated int64
		for _, id := range req.IDs {
			span := maxV - minV + 1
			n, _ := rand.Int(rand.Reader, big.NewInt(int64(span)))
			hits := int64(minV) + n.Int64()
			if err := s.db.WithContext(ctx).Model(&domain.Video{}).Where("id = ?", id).Update("hits_total", hits).Error; err == nil {
				updated++
			}
		}
		return updated, nil
	case "delete":
		res := s.db.WithContext(ctx).Where("id IN ?", req.IDs).Delete(&domain.Video{})
		return res.RowsAffected, res.Error
	default:
		return 0, errors.New("不支持的批量操作类型")
	}
}

// --- Normalized Cloud-Disk & Magnet Downloads ---

func (s *Service) ListVideoDownloads(ctx context.Context, videoID int64) ([]domain.VideoDownload, error) {
	var items []domain.VideoDownload
	err := s.db.WithContext(ctx).Where("video_id = ?", videoID).Order("sort_order ASC, id ASC").Find(&items).Error
	return items, err
}

func (s *Service) SaveVideoDownloads(ctx context.Context, videoID int64, items []domain.VideoDownload) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("video_id = ?", videoID).Delete(&domain.VideoDownload{}).Error; err != nil {
			return err
		}
		for i, it := range items {
			u := strings.TrimSpace(it.DownloadURL)
			if u == "" {
				continue
			}
			prov := strings.TrimSpace(it.Provider)
			if prov == "" {
				prov = "quark"
			}
			title := strings.TrimSpace(it.Title)
			if title == "" {
				title = "高清资源"
			}
			sortOrd := it.SortOrder
			if sortOrd <= 0 {
				sortOrd = i + 1
			}
			rec := domain.VideoDownload{
				VideoID:     videoID,
				Provider:    prov,
				Title:       title,
				DownloadURL: u,
				ExtractCode: strings.TrimSpace(it.ExtractCode),
				FileSize:    strings.TrimSpace(it.FileSize),
				SortOrder:   sortOrd,
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// --- Actor / Director Filmography Hub (明星演员库与作品内链图谱) ---

type ActorSummary struct {
	Name       string `json:"name"`
	Role       string `json:"role"` // 导演 | 演员
	VideoCount int    `json:"video_count"`
	CoverURL   string `json:"cover_url"`
	SampleWork string `json:"sample_work"`
}

type ActorDetailView struct {
	Name          string         `json:"name"`
	DirectedWorks []domain.Video `json:"directed_works"`
	StarredWorks  []domain.Video `json:"starred_works"`
	TotalWorks    int            `json:"total_works"`
}

func (s *Service) ListActors(ctx context.Context, keyword string, limit int) ([]ActorSummary, error) {
	if limit <= 0 || limit > 120 {
		limit = 48
	}
	var vids []domain.Video
	if err := s.db.WithContext(ctx).
		Select("id", "title", "poster_url", "directors", "actors", "hits_total").
		Where("status = ?", domain.VideoStatusPublished).
		Order("hits_total DESC").
		Limit(500).
		Find(&vids).Error; err != nil {
		return nil, err
	}

	kw := strings.ToLower(strings.TrimSpace(keyword))
	agg := map[string]*ActorSummary{}
	for _, v := range vids {
		for _, d := range v.Directors {
			name := strings.TrimSpace(d)
			if name == "" || (kw != "" && !strings.Contains(strings.ToLower(name), kw)) {
				continue
			}
			if a, ok := agg[name]; ok {
				a.VideoCount++
			} else {
				agg[name] = &ActorSummary{Name: name, Role: "导演", VideoCount: 1, CoverURL: v.PosterURL, SampleWork: v.Title}
			}
		}
		for _, act := range v.Actors {
			name := strings.TrimSpace(act)
			if name == "" || (kw != "" && !strings.Contains(strings.ToLower(name), kw)) {
				continue
			}
			if a, ok := agg[name]; ok {
				a.VideoCount++
			} else {
				agg[name] = &ActorSummary{Name: name, Role: "演员", VideoCount: 1, CoverURL: v.PosterURL, SampleWork: v.Title}
			}
		}
	}

	out := make([]ActorSummary, 0, len(agg))
	for _, a := range agg {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].VideoCount != out[j].VideoCount {
			return out[i].VideoCount > out[j].VideoCount
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *Service) GetActorDetail(ctx context.Context, rawName string) (*ActorDetailView, error) {
	name := strings.TrimSpace(rawName)
	if name == "" {
		return nil, errors.New("actor name required")
	}
	like := "%\"" + name + "\"%"
	var vids []domain.Video
	if err := s.db.WithContext(ctx).Preload("Category").
		Where("status = ? AND (directors LIKE ? OR actors LIKE ?)", domain.VideoStatusPublished, like, like).
		Order("release_year DESC, rating DESC, id DESC").
		Limit(100).
		Find(&vids).Error; err != nil {
		return nil, err
	}

	view := &ActorDetailView{
		Name:          name,
		DirectedWorks: []domain.Video{},
		StarredWorks:  []domain.Video{},
	}
	seen := map[int64]bool{}
	for _, v := range vids {
		matchedDir := false
		for _, d := range v.Directors {
			if strings.EqualFold(strings.TrimSpace(d), name) {
				matchedDir = true
				break
			}
		}
		matchedAct := false
		for _, a := range v.Actors {
			if strings.EqualFold(strings.TrimSpace(a), name) {
				matchedAct = true
				break
			}
		}
		if matchedDir {
			view.DirectedWorks = append(view.DirectedWorks, v)
			seen[v.ID] = true
		}
		if matchedAct {
			view.StarredWorks = append(view.StarredWorks, v)
			seen[v.ID] = true
		}
	}
	view.TotalWorks = len(seen)
	return view, nil
}
