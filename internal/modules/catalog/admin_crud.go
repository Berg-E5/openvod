package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

func (s *Service) GetCategoryBySlug(ctx context.Context, slug string) (*domain.Category, error) {
	var cat domain.Category
	if err := s.db.WithContext(ctx).Where("slug = ?", slug).First(&cat).Error; err != nil {
		return nil, err
	}
	return &cat, nil
}

// --- Admin Categories CRUD ---

func (s *Service) ListAllCategories(ctx context.Context) ([]domain.Category, error) {
	var cats []domain.Category
	err := s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&cats).Error
	return cats, err
}

func (s *Service) CreateCategory(ctx context.Context, cat *domain.Category) error {
	cat.Name = strings.TrimSpace(cat.Name)
	cat.Slug = strings.TrimSpace(cat.Slug)
	if cat.Name == "" || cat.Slug == "" {
		return errors.New("分类名称和 slug 不能为空")
	}
	if strings.TrimSpace(cat.ModelType) == "" {
		cat.ModelType = "video"
	}
	if cat.FilterSchema == nil {
		cat.FilterSchema = domain.JSONMap{}
	}
	return s.db.WithContext(ctx).Create(cat).Error
}

func (s *Service) UpdateCategory(ctx context.Context, id int64, patch *domain.Category) (*domain.Category, error) {
	var existing domain.Category
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return nil, err
	}
	if patch.ParentID == id {
		return nil, errors.New("不能将分类设置为自己的父分类")
	}
	existing.Name = strings.TrimSpace(patch.Name)
	existing.Slug = strings.TrimSpace(patch.Slug)
	existing.ParentID = patch.ParentID
	if strings.TrimSpace(patch.ModelType) != "" {
		existing.ModelType = strings.TrimSpace(patch.ModelType)
	}
	existing.Icon = patch.Icon
	existing.CoverURL = patch.CoverURL
	existing.JumpURL = strings.TrimSpace(patch.JumpURL)
	existing.TplList = strings.TrimSpace(patch.TplList)
	existing.TplDetail = strings.TrimSpace(patch.TplDetail)
	existing.TplPlay = strings.TrimSpace(patch.TplPlay)
	existing.SortOrder = patch.SortOrder
	existing.IsVisible = patch.IsVisible
	if patch.FilterSchema != nil {
		existing.FilterSchema = patch.FilterSchema
	}
	existing.SEOTitle = patch.SEOTitle
	existing.SEOKeywords = patch.SEOKeywords
	existing.SEODescription = patch.SEODescription
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) DeleteCategory(ctx context.Context, id int64) error {
	if err := s.ensureNoChildrenBeforeDelete(ctx, id); err != nil {
		return err
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&domain.Video{}).Where("category_id = ?", id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return fmt.Errorf("该分类下仍有 %d 部影片，请先使用“转移数据”功能迁移后再删除", count)
	}
	return s.db.WithContext(ctx).Delete(&domain.Category{}, id).Error
}

// --- Admin Videos CRUD ---

type AdminVideoQuery struct {
	CategoryID int64
	Status     *int16
	SourceID   int64  // -1 = no episodes, >0 = has episodes in this play source
	PicFilter  string // empty | remote | local
	Sort       string // updated | hits | hits_day | rating | id_desc
	Recycle    bool
	Keyword    string
	Page       int
	PageSize   int
}

func (s *Service) AdminListVideos(ctx context.Context, q AdminVideoQuery) (*VideoListResult, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 100 {
		q.PageSize = 20
	}

	tx := s.applyAdminVideoFilters(s.db.WithContext(ctx).Model(&domain.Video{}), q)

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}

	orderClause := "videos.updated_at DESC, videos.id DESC"
	switch strings.ToLower(strings.TrimSpace(q.Sort)) {
	case "hits":
		orderClause = "videos.hits_total DESC, videos.id DESC"
	case "hits_day":
		orderClause = "videos.hits_day DESC, videos.hits_total DESC, videos.id DESC"
	case "rating":
		orderClause = "videos.rating DESC, videos.id DESC"
	case "id_desc":
		orderClause = "videos.id DESC"
	}

	var items []domain.Video
	if err := tx.Preload("Category").
		Order(orderClause).
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	totalPages := (total + int64(q.PageSize) - 1) / int64(q.PageSize)
	return &VideoListResult{
		Items: items,
		Pagination: Pagination{
			Page:       q.Page,
			PageSize:   q.PageSize,
			Total:      total,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *Service) AdminGetVideo(ctx context.Context, id int64) (*domain.Video, error) {
	var v domain.Video
	if err := s.db.WithContext(ctx).Preload("Category").First(&v, id).Error; err != nil {
		return nil, err
	}
	return &v, nil
}

func (s *Service) CreateVideo(ctx context.Context, v *domain.Video) error {
	v.Title = strings.TrimSpace(v.Title)
	if v.Title == "" {
		return errors.New("影片标题不能为空")
	}
	if v.CategoryID <= 0 {
		return errors.New("请选择所属分类")
	}
	v.NormalizedTitle = normalizeSimple(v.Title)
	if strings.TrimSpace(v.Letter) == "" {
		v.Letter = ComputeLetter(v.Title)
	}
	if strings.TrimSpace(v.Slug) == "" {
		v.Slug = fmt.Sprintf("v-%d-%s", time.Now().UnixMilli(), v.NormalizedTitle)
		if len(v.Slug) > 150 {
			v.Slug = v.Slug[:150]
		}
	}
	if v.PublishedAt.IsZero() {
		v.PublishedAt = time.Now()
	}
	return s.db.WithContext(ctx).Create(v).Error
}

type UpdateVideoInput struct {
	CategoryID      int64              `json:"category_id"`
	Slug            string             `json:"slug"`
	Title           string             `json:"title"`
	SubTitle        string             `json:"sub_title"`
	PosterURL       string             `json:"poster_url"`
	BackdropURL     string             `json:"backdrop_url"`
	Synopsis        string             `json:"synopsis"`
	ReleaseYear     int16              `json:"release_year"`
	Region          string             `json:"region"`
	Language        string             `json:"language"`
	Directors       domain.StringSlice `json:"directors"`
	Actors          domain.StringSlice `json:"actors"`
	Genres          domain.StringSlice `json:"genres"`
	Remarks         string             `json:"remarks"`
	IsCompleted     bool               `json:"is_completed"`
	Rating          float64            `json:"rating"`
	Letter          string             `json:"letter"`
	ScheduleWeekday int16              `json:"schedule_weekday"`
	TVODPriceCents  int                `json:"tvod_price_cents"`
	PointsPlay      int                `json:"points_play"`
	Status          int16              `json:"status"`
	IsFeatured      bool               `json:"is_featured"`
	LockManualEdits bool               `json:"lock_manual_edits"`
	LockedFields    domain.StringSlice `json:"locked_fields"`
}

func (s *Service) UpdateVideo(ctx context.Context, id int64, in UpdateVideoInput) (*domain.Video, error) {
	var existing domain.Video
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return nil, err
	}

	locked := make(map[string]struct{})
	for _, f := range existing.LockedFields {
		locked[f] = struct{}{}
	}
	for _, f := range in.LockedFields {
		locked[f] = struct{}{}
	}

	if in.LockManualEdits {
		if in.PosterURL != existing.PosterURL {
			locked["poster_url"] = struct{}{}
		}
		if in.Synopsis != existing.Synopsis {
			locked["synopsis"] = struct{}{}
		}
		if in.Remarks != existing.Remarks {
			locked["remarks"] = struct{}{}
		}
	}

	if strings.TrimSpace(in.Title) != "" {
		existing.Title = strings.TrimSpace(in.Title)
		existing.NormalizedTitle = normalizeSimple(existing.Title)
	}
	if in.CategoryID > 0 {
		existing.CategoryID = in.CategoryID
	}
	if strings.TrimSpace(in.Slug) != "" {
		existing.Slug = strings.TrimSpace(in.Slug)
	}
	existing.SubTitle = in.SubTitle
	existing.PosterURL = in.PosterURL
	existing.BackdropURL = in.BackdropURL
	existing.Synopsis = in.Synopsis
	existing.ReleaseYear = in.ReleaseYear
	existing.Region = in.Region
	existing.Language = in.Language
	if in.Directors != nil {
		existing.Directors = in.Directors
	}
	if in.Actors != nil {
		existing.Actors = in.Actors
	}
	if in.Genres != nil {
		existing.Genres = in.Genres
	}
	existing.Remarks = in.Remarks
	existing.IsCompleted = in.IsCompleted
	existing.Rating = in.Rating
	if strings.TrimSpace(in.Letter) != "" {
		existing.Letter = strings.ToUpper(strings.TrimSpace(in.Letter))
	} else if existing.Letter == "" {
		existing.Letter = ComputeLetter(existing.Title)
	}
	if in.ScheduleWeekday >= 0 && in.ScheduleWeekday <= 7 {
		existing.ScheduleWeekday = in.ScheduleWeekday
	}
	if in.TVODPriceCents >= 0 {
		existing.TVODPriceCents = in.TVODPriceCents
	}
	if in.PointsPlay >= 0 {
		existing.PointsPlay = in.PointsPlay
	}
	existing.Status = in.Status
	existing.IsFeatured = in.IsFeatured

	lockedSlice := make(domain.StringSlice, 0, len(locked))
	for k := range locked {
		lockedSlice = append(lockedSlice, k)
	}
	existing.LockedFields = lockedSlice

	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) DeleteVideo(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.Video{}, id).Error
}

// --- Admin Normalized Episodes CRUD ---

type EpisodeUpsertItem struct {
	EpisodeNo     int    `json:"episode_no"`
	Title         string `json:"title"`
	PlayURL       string `json:"play_url"`
	AssetID       *int64 `json:"asset_id,omitempty"`
	DurationSec   int    `json:"duration_sec"`
	IntroEndSec   int    `json:"intro_end_sec"`
	OutroStartSec int    `json:"outro_start_sec"`
	IsVIP         bool   `json:"is_vip"`
	PreviewSec    int    `json:"preview_sec"`
	SortOrder     int    `json:"sort_order"`
}

type SaveEpisodesRequest struct {
	SourceID int64               `json:"source_id"`
	Episodes []EpisodeUpsertItem `json:"episodes"`
}

func (s *Service) AdminGetVideoEpisodes(ctx context.Context, videoID int64) ([]PlayLineGroup, error) {
	var episodes []domain.VideoEpisode
	if err := s.db.WithContext(ctx).Preload("Source").
		Where("video_id = ?", videoID).
		Order("source_id ASC, sort_order ASC, episode_no ASC").
		Find(&episodes).Error; err != nil {
		return nil, err
	}
	groupMap := make(map[int64]*PlayLineGroup)
	var order []int64
	for _, ep := range episodes {
		if ep.Source == nil {
			continue
		}
		g, ok := groupMap[ep.SourceID]
		if !ok {
			g = &PlayLineGroup{Source: *ep.Source}
			groupMap[ep.SourceID] = g
			order = append(order, ep.SourceID)
		}
		g.Episodes = append(g.Episodes, ep)
	}
	res := make([]PlayLineGroup, 0, len(order))
	for _, sid := range order {
		res = append(res, *groupMap[sid])
	}
	return res, nil
}

func (s *Service) SaveVideoEpisodes(ctx context.Context, videoID int64, req SaveEpisodesRequest) error {
	if req.SourceID <= 0 {
		return errors.New("source_id 不能为空")
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("video_id = ? AND source_id = ?", videoID, req.SourceID).
			Delete(&domain.VideoEpisode{}).Error; err != nil {
			return err
		}
		for i, item := range req.Episodes {
			epNo := item.EpisodeNo
			if epNo <= 0 {
				epNo = i + 1
			}
			sortOrder := item.SortOrder
			if sortOrder <= 0 {
				sortOrder = epNo
			}
			title := strings.TrimSpace(item.Title)
			if title == "" {
				title = fmt.Sprintf("第%02d集", epNo)
			}
			sum := sha256.Sum256([]byte(title + "|" + item.PlayURL))
			ep := domain.VideoEpisode{
				VideoID:       videoID,
				SourceID:      req.SourceID,
				AssetID:       item.AssetID,
				EpisodeNo:     epNo,
				Title:         title,
				PlayURL:       strings.TrimSpace(item.PlayURL),
				DurationSec:   item.DurationSec,
				IntroEndSec:   item.IntroEndSec,
				OutroStartSec: item.OutroStartSec,
				IsVIP:         item.IsVIP,
				PreviewSec:    item.PreviewSec,
				SortOrder:     sortOrder,
				RawHash:       hex.EncodeToString(sum[:8]),
			}
			if err := tx.Create(&ep).Error; err != nil {
				return err
			}
		}
		return tx.Model(&domain.Video{}).Where("id = ?", videoID).Update("updated_at", time.Now()).Error
	})
}

// --- Admin PlaySources CRUD ---

func (s *Service) ListPlaySources(ctx context.Context) ([]domain.PlaySource, error) {
	var sources []domain.PlaySource
	err := s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&sources).Error
	return sources, err
}

func (s *Service) CreatePlaySource(ctx context.Context, src *domain.PlaySource) error {
	src.Code = strings.TrimSpace(src.Code)
	src.Name = strings.TrimSpace(src.Name)
	if src.Code == "" || src.Name == "" {
		return errors.New("线路标识 code 和名称不能为空")
	}
	if src.SourceType == "" {
		src.SourceType = domain.SourceTypeExternalM3U8
	}
	if src.ParserConfig == nil {
		src.ParserConfig = domain.JSONMap{"mode": "direct_hls"}
	}
	return s.db.WithContext(ctx).Create(src).Error
}

func (s *Service) UpdatePlaySource(ctx context.Context, id int64, patch *domain.PlaySource) (*domain.PlaySource, error) {
	var existing domain.PlaySource
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return nil, err
	}
	existing.Name = strings.TrimSpace(patch.Name)
	existing.SourceType = patch.SourceType
	if patch.ParserConfig != nil {
		existing.ParserConfig = patch.ParserConfig
	}
	existing.SortOrder = patch.SortOrder
	existing.IsEnabled = patch.IsEnabled
	existing.Remarks = patch.Remarks
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) DeletePlaySource(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.PlaySource{}, id).Error
}

func normalizeSimple(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
