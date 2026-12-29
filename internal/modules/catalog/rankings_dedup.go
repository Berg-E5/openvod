package catalog

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- 1. Multi-Period Rankings (日榜 / 周榜 / 月榜 / 高分榜) ---

type CategoryRanking struct {
	Category domain.Category `json:"category"`
	Videos   []domain.Video  `json:"videos"`
}

type RankingsView struct {
	Period     string            `json:"period"` // day | week | month | rating | total
	Overall    []domain.Video    `json:"overall"`
	ByCategory []CategoryRanking `json:"by_category"`
}

func (s *Service) GetRankings(ctx context.Context, period string, limit int) (*RankingsView, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	orderBy := "hits_day DESC, hits_total DESC"
	switch strings.ToLower(strings.TrimSpace(period)) {
	case "week":
		period = "week"
		orderBy = "hits_week DESC, hits_total DESC"
	case "month":
		period = "month"
		orderBy = "hits_month DESC, hits_total DESC"
	case "rating":
		period = "rating"
		orderBy = "rating DESC, hits_total DESC"
	case "total":
		period = "total"
		orderBy = "hits_total DESC"
	default:
		period = "day"
		orderBy = "hits_day DESC, hits_total DESC"
	}

	view := &RankingsView{Period: period}
	_ = s.db.WithContext(ctx).Preload("Category").
		Where("status = ?", domain.VideoStatusPublished).
		Order(orderBy).
		Limit(limit).
		Find(&view.Overall).Error

	var cats []domain.Category
	_ = s.db.WithContext(ctx).Where("parent_id = 0 AND is_visible = ?", true).Order("sort_order ASC, id ASC").Find(&cats).Error
	for _, c := range cats {
		var list []domain.Video
		_ = s.db.WithContext(ctx).Preload("Category").
			Where("status = ? AND category_id = ?", domain.VideoStatusPublished, c.ID).
			Order(orderBy).
			Limit(10).
			Find(&list).Error
		view.ByCategory = append(view.ByCategory, CategoryRanking{Category: c, Videos: list})
	}
	return view, nil
}

// --- 2. Up / Down Voting (影片顶/踩互动) ---

type VoteResult struct {
	VideoID   int64 `json:"video_id"`
	UpCount   int64 `json:"up_count"`
	DownCount int64 `json:"down_count"`
}

func (s *Service) VoteVideo(ctx context.Context, videoID int64, dir string) (*VoteResult, error) {
	col := "up_count"
	if strings.ToLower(dir) == "down" {
		col = "down_count"
	}
	if err := s.db.WithContext(ctx).Model(&domain.Video{}).
		Where("id = ?", videoID).
		Update(col, gorm.Expr(col+" + 1")).Error; err != nil {
		return nil, err
	}
	var v domain.Video
	if err := s.db.WithContext(ctx).Select("id", "up_count", "down_count").First(&v, videoID).Error; err != nil {
		return nil, err
	}
	return &VoteResult{VideoID: v.ID, UpCount: v.UpCount, DownCount: v.DownCount}, nil
}

// --- 3. Real-Time Search Autocomplete (搜索下拉联想建议) ---

type SearchSuggestion struct {
	ID          int64   `json:"id"`
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	ReleaseYear int16   `json:"release_year"`
	Remarks     string  `json:"remarks"`
	PosterURL   string  `json:"poster_url"`
	Rating      float64 `json:"rating"`
}

func (s *Service) SearchSuggest(ctx context.Context, q string, limit int) ([]SearchSuggestion, error) {
	kw := strings.TrimSpace(q)
	if kw == "" {
		return []SearchSuggestion{}, nil
	}
	if limit <= 0 || limit > 15 {
		limit = 8
	}
	like := "%" + kw + "%"
	var vids []domain.Video
	if err := s.db.WithContext(ctx).
		Select("id", "slug", "title", "release_year", "remarks", "poster_url", "rating").
		Where("status = ? AND (title LIKE ? OR sub_title LIKE ? OR normalized_title LIKE ?)", domain.VideoStatusPublished, like, like, strings.ToLower(like)).
		Order("hits_total DESC, updated_at DESC").
		Limit(limit).
		Find(&vids).Error; err != nil {
		return nil, err
	}
	out := make([]SearchSuggestion, 0, len(vids))
	for _, v := range vids {
		out = append(out, SearchSuggestion{
			ID: v.ID, Slug: v.Slug, Title: v.Title,
			ReleaseYear: v.ReleaseYear, Remarks: v.Remarks,
			PosterURL: v.PosterURL, Rating: v.Rating,
		})
	}
	return out, nil
}

// --- 4. Duplicate Video Detection & Lossless Line Merge (MacCMS 重名检测与一键合并) ---

type DuplicateCandidate struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Slug         string `json:"slug"`
	CategoryID   int64  `json:"category_id"`
	ReleaseYear  int16  `json:"release_year"`
	Remarks      string `json:"remarks"`
	PosterURL    string `json:"poster_url"`
	HitsTotal    int64  `json:"hits_total"`
	EpisodeCount int64  `json:"episode_count"`
}

type DuplicateGroup struct {
	NormalizedTitle string               `json:"normalized_title"`
	Count           int                  `json:"count"`
	Items           []DuplicateCandidate `json:"items"`
}

func (s *Service) FindDuplicateVideos(ctx context.Context, limit int) ([]DuplicateGroup, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var dupTitles []struct {
		NormalizedTitle string
		Cnt             int
	}
	if err := s.db.WithContext(ctx).Model(&domain.Video{}).
		Select("normalized_title, COUNT(*) as cnt").
		Where("normalized_title <> ''").
		Group("normalized_title").
		Having("COUNT(*) > 1").
		Order("cnt DESC").
		Limit(limit).
		Scan(&dupTitles).Error; err != nil {
		return nil, err
	}

	groups := make([]DuplicateGroup, 0, len(dupTitles))
	for _, dt := range dupTitles {
		var vids []domain.Video
		_ = s.db.WithContext(ctx).Where("normalized_title = ?", dt.NormalizedTitle).Order("hits_total DESC, id ASC").Find(&vids).Error
		cands := make([]DuplicateCandidate, 0, len(vids))
		for _, v := range vids {
			var epCnt int64
			_ = s.db.WithContext(ctx).Model(&domain.VideoEpisode{}).Where("video_id = ?", v.ID).Count(&epCnt).Error
			cands = append(cands, DuplicateCandidate{
				ID: v.ID, Title: v.Title, Slug: v.Slug, CategoryID: v.CategoryID,
				ReleaseYear: v.ReleaseYear, Remarks: v.Remarks, PosterURL: v.PosterURL,
				HitsTotal: v.HitsTotal, EpisodeCount: epCnt,
			})
		}
		groups = append(groups, DuplicateGroup{
			NormalizedTitle: dt.NormalizedTitle,
			Count:           len(cands),
			Items:           cands,
		})
	}
	return groups, nil
}

type MergeReport struct {
	KeepID          int64 `json:"keep_id"`
	MergedVideos    int   `json:"merged_videos"`
	MovedEpisodes   int   `json:"moved_episodes"`
	MovedDownloads  int   `json:"moved_downloads"`
}

// MergeDuplicateVideos losslessly consolidates play episodes, cloud downloads, and hit counts
// from dropIDs into keepID, then soft-deletes the redundant duplicate video rows.
func (s *Service) MergeDuplicateVideos(ctx context.Context, keepID int64, dropIDs []int64) (*MergeReport, error) {
	if keepID <= 0 || len(dropIDs) == 0 {
		return nil, errors.New("请指定保留的主影片 ID 与待合并的重复影片 ID")
	}
	cleanDrops := make([]int64, 0, len(dropIDs))
	for _, id := range dropIDs {
		if id > 0 && id != keepID {
			cleanDrops = append(cleanDrops, id)
		}
	}
	if len(cleanDrops) == 0 {
		return nil, errors.New("没有可合并的重复影片 ID")
	}

	report := &MergeReport{KeepID: keepID}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var keep domain.Video
		if err := tx.First(&keep, keepID).Error; err != nil {
			return errors.New("保留的主影片不存在")
		}

		for _, dropID := range cleanDrops {
			var dup domain.Video
			if err := tx.First(&dup, dropID).Error; err != nil {
				continue
			}

			// Move non-colliding episodes (source_id + episode_no unique key)
			var eps []domain.VideoEpisode
			_ = tx.Where("video_id = ?", dropID).Find(&eps).Error
			for _, ep := range eps {
				var exist domain.VideoEpisode
				if err := tx.Where("video_id = ? AND source_id = ? AND episode_no = ?", keepID, ep.SourceID, ep.EpisodeNo).First(&exist).Error; err == gorm.ErrRecordNotFound {
					if err := tx.Model(&ep).Update("video_id", keepID).Error; err == nil {
						report.MovedEpisodes++
					}
				}
			}

			// Move non-colliding downloads
			var dls []domain.VideoDownload
			_ = tx.Where("video_id = ?", dropID).Find(&dls).Error
			for _, dl := range dls {
				var exist domain.VideoDownload
				if err := tx.Where("video_id = ? AND download_url = ?", keepID, dl.DownloadURL).First(&exist).Error; err == gorm.ErrRecordNotFound {
					if err := tx.Model(&dl).Update("video_id", keepID).Error; err == nil {
						report.MovedDownloads++
					}
				}
			}

			// Accumulate hits & backfill missing metadata on primary video
			updates := map[string]any{"hits_total": gorm.Expr("hits_total + ?", dup.HitsTotal)}
			if keep.PosterURL == "" && dup.PosterURL != "" {
				updates["poster_url"] = dup.PosterURL
				keep.PosterURL = dup.PosterURL
			}
			if keep.Synopsis == "" && dup.Synopsis != "" {
				updates["synopsis"] = dup.Synopsis
				keep.Synopsis = dup.Synopsis
			}
			_ = tx.Model(&domain.Video{}).Where("id = ?", keepID).Updates(updates).Error

			// Remove remaining duplicate rows and soft-delete video
			_ = tx.Where("video_id = ?", dropID).Delete(&domain.VideoEpisode{}).Error
			_ = tx.Where("video_id = ?", dropID).Delete(&domain.VideoDownload{}).Error
			if err := tx.Delete(&domain.Video{}, dropID).Error; err == nil {
				report.MergedVideos++
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

// ComputeLetter derives an uppercase A-Z (or "#") initial letter for A-Z catalog indexing.
func ComputeLetter(title string) string {
	for _, r := range strings.TrimSpace(title) {
		if r >= 'a' && r <= 'z' {
			return string(unicode.ToUpper(r))
		}
		if r >= 'A' && r <= 'Z' {
			return string(r)
		}
		if unicode.IsDigit(r) {
			return "#"
		}
		break
	}
	return ""
}
