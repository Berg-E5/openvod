package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- Weekly Update Schedule (追番/追剧周更日历) ---

type ScheduleDay struct {
	Weekday int            `json:"weekday"` // 1=Mon .. 7=Sun
	Label   string         `json:"label"`
	Videos  []domain.Video `json:"videos"`
}

var weekdayLabels = map[int]string{
	1: "周一",
	2: "周二",
	3: "周三",
	4: "周四",
	5: "周五",
	6: "周六",
	7: "周日",
}

func (s *Service) GetWeeklySchedule(ctx context.Context) ([]ScheduleDay, error) {
	var vids []domain.Video
	if err := s.db.WithContext(ctx).Preload("Category").
		Where("status = ? AND schedule_weekday >= 1 AND schedule_weekday <= 7", domain.VideoStatusPublished).
		Order("updated_at DESC").
		Limit(200).
		Find(&vids).Error; err != nil {
		return nil, err
	}

	// Fallback: if no video has explicit schedule_weekday set yet, map ongoing videos by updated_at weekday so the page is rich out-of-the-box.
	if len(vids) == 0 {
		var recent []domain.Video
		_ = s.db.WithContext(ctx).Preload("Category").
			Where("status = ?", domain.VideoStatusPublished).
			Order("updated_at DESC").
			Limit(35).
			Find(&recent).Error
		for i := range recent {
			wd := int(recent[i].UpdatedAt.Weekday())
			if wd == 0 {
				wd = 7
			}
			recent[i].ScheduleWeekday = int16(wd)
		}
		vids = recent
	}

	grouped := make(map[int][]domain.Video, 7)
	for _, v := range vids {
		wd := int(v.ScheduleWeekday)
		if wd >= 1 && wd <= 7 {
			grouped[wd] = append(grouped[wd], v)
		}
	}

	days := make([]ScheduleDay, 0, 7)
	for d := 1; d <= 7; d++ {
		list := grouped[d]
		if list == nil {
			list = []domain.Video{}
		}
		days = append(days, ScheduleDay{
			Weekday: d,
			Label:   weekdayLabels[d],
			Videos:  list,
		})
	}
	return days, nil
}

// --- Editorial Topics / Collections (专题影单) ---

type TopicWithCount struct {
	domain.Topic
	VideoCount int64   `json:"video_count"`
	VideoIDs   []int64 `json:"video_ids"`
}

type TopicDetailView struct {
	Topic  domain.Topic   `json:"topic"`
	Videos []domain.Video `json:"videos"`
}

func (s *Service) ListTopics(ctx context.Context, includeHidden bool) ([]TopicWithCount, error) {
	tx := s.db.WithContext(ctx).Model(&domain.Topic{})
	if !includeHidden {
		tx = tx.Where("is_visible = ?", true)
	}
	var topics []domain.Topic
	if err := tx.Order("sort_order ASC, id DESC").Find(&topics).Error; err != nil {
		return nil, err
	}
	out := make([]TopicWithCount, 0, len(topics))
	for _, t := range topics {
		var tvs []domain.TopicVideo
		_ = s.db.WithContext(ctx).Where("topic_id = ?", t.ID).Order("sort_order ASC, video_id ASC").Find(&tvs).Error
		ids := make([]int64, 0, len(tvs))
		for _, tv := range tvs {
			ids = append(ids, tv.VideoID)
		}
		out = append(out, TopicWithCount{Topic: t, VideoCount: int64(len(ids)), VideoIDs: ids})
	}
	return out, nil
}

func (s *Service) GetTopicDetail(ctx context.Context, slug string) (*TopicDetailView, error) {
	var topic domain.Topic
	if err := s.db.WithContext(ctx).Where("slug = ? AND is_visible = ?", slug, true).First(&topic).Error; err != nil {
		return nil, err
	}
	var tvs []domain.TopicVideo
	_ = s.db.WithContext(ctx).Where("topic_id = ?", topic.ID).Order("sort_order ASC, video_id ASC").Find(&tvs).Error
	videos := make([]domain.Video, 0, len(tvs))
	if len(tvs) > 0 {
		ids := make([]int64, 0, len(tvs))
		for _, tv := range tvs {
			ids = append(ids, tv.VideoID)
		}
		var raw []domain.Video
		_ = s.db.WithContext(ctx).Preload("Category").Where("id IN ? AND status = ?", ids, domain.VideoStatusPublished).Find(&raw).Error
		byID := make(map[int64]domain.Video, len(raw))
		for _, v := range raw {
			byID[v.ID] = v
		}
		for _, id := range ids {
			if v, ok := byID[id]; ok {
				videos = append(videos, v)
			}
		}
	}
	return &TopicDetailView{Topic: topic, Videos: videos}, nil
}

func (s *Service) CreateTopic(ctx context.Context, t *domain.Topic) error {
	t.Title = strings.TrimSpace(t.Title)
	t.Slug = strings.TrimSpace(t.Slug)
	if t.Title == "" {
		return errors.New("专题标题不能为空")
	}
	if t.Slug == "" {
		t.Slug = fmt.Sprintf("topic-%d", time.Now().UnixMilli())
	}
	return s.db.WithContext(ctx).Create(t).Error
}

func (s *Service) UpdateTopic(ctx context.Context, id int64, patch *domain.Topic) (*domain.Topic, error) {
	var existing domain.Topic
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(patch.Title) != "" {
		existing.Title = strings.TrimSpace(patch.Title)
	}
	if strings.TrimSpace(patch.Slug) != "" {
		existing.Slug = strings.TrimSpace(patch.Slug)
	}
	existing.SubTitle = patch.SubTitle
	existing.CoverURL = patch.CoverURL
	existing.Description = patch.Description
	existing.SortOrder = patch.SortOrder
	existing.IsVisible = patch.IsVisible
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) DeleteTopic(ctx context.Context, id int64) error {
	_ = s.db.WithContext(ctx).Where("topic_id = ?", id).Delete(&domain.TopicVideo{}).Error
	return s.db.WithContext(ctx).Delete(&domain.Topic{}, id).Error
}

func (s *Service) SetTopicVideos(ctx context.Context, topicID int64, videoIDs []int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("topic_id = ?", topicID).Delete(&domain.TopicVideo{}).Error; err != nil {
			return err
		}
		for i, vid := range videoIDs {
			if vid <= 0 {
				continue
			}
			_ = tx.Create(&domain.TopicVideo{
				TopicID:   topicID,
				VideoID:   vid,
				SortOrder: i + 1,
			}).Error
		}
		return nil
	})
}

// --- Search Keyword Analytics (全站热搜 & 缺片洞察) ---

func (s *Service) RecordSearchKeyword(ctx context.Context, rawKW string, resultsCount int64) {
	kw := strings.TrimSpace(rawKW)
	if len([]rune(kw)) < 1 || len([]rune(kw)) > 64 {
		return
	}
	now := time.Now()
	var rec domain.SearchKeyword
	err := s.db.WithContext(ctx).Where("keyword = ?", kw).First(&rec).Error
	if err == gorm.ErrRecordNotFound {
		_ = s.db.WithContext(ctx).Create(&domain.SearchKeyword{
			Keyword:        kw,
			HitCount:       1,
			LastResults:    resultsCount,
			LastSearchedAt: now,
		}).Error
		return
	}
	if err == nil {
		_ = s.db.WithContext(ctx).Model(&rec).Updates(map[string]any{
			"hit_count":        rec.HitCount + 1,
			"last_results":     resultsCount,
			"last_searched_at": now,
		}).Error
	}
}

func (s *Service) ListHotSearches(ctx context.Context, limit int) ([]domain.SearchKeyword, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	var items []domain.SearchKeyword
	err := s.db.WithContext(ctx).Order("hit_count DESC, last_searched_at DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) ListMissingSearches(ctx context.Context, limit int) ([]domain.SearchKeyword, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var items []domain.SearchKeyword
	err := s.db.WithContext(ctx).Where("last_results = 0").Order("hit_count DESC, last_searched_at DESC").Limit(limit).Find(&items).Error
	return items, err
}

// GetVideoDetailByID is used by official plugins (such as TVBox source) via HostBridges.
func (s *Service) GetVideoDetailByID(ctx context.Context, id int64) (*VideoDetailView, error) {
	var video domain.Video
	if err := s.db.WithContext(ctx).Select("slug").Where("id = ? AND status = ?", id, domain.VideoStatusPublished).First(&video).Error; err != nil {
		return nil, err
	}
	return s.GetVideoDetail(ctx, video.Slug)
}
