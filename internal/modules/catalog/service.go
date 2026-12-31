package catalog

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/search"
	"gorm.io/gorm"
)

type Service struct {
	db          *gorm.DB
	search      search.Engine
	probeClient *http.Client
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db, search: &search.DBEngine{}}
}

func (s *Service) SetSearchEngine(engine search.Engine) {
	if engine != nil {
		s.search = engine
	}
}

type BootstrapView struct {
	SiteName   string            `json:"site_name"`
	Categories []domain.Category `json:"categories"`
	Theme      *domain.ThemeRecord `json:"theme,omitempty"`
}

type CategorySection struct {
	Category domain.Category `json:"category"`
	Videos   []domain.Video  `json:"videos"`
}

type HomeView struct {
	Featured []domain.Video    `json:"featured"`
	Latest   []domain.Video    `json:"latest"`
	Hot      []domain.Video    `json:"hot"`
	Sections []CategorySection `json:"sections"`
}

type VideoQuery struct {
	CategoryID   int64
	CategorySlug string
	Genre        string
	Region       string
	Year         int
	Letter       string
	Keyword      string
	Sort         string // latest | day | week | month | hot | rating
	Page         int
	PageSize     int
}

type Pagination struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int64 `json:"total_pages"`
}

type VideoListResult struct {
	Items      []domain.Video `json:"items"`
	Pagination Pagination     `json:"pagination"`
}

type PlayLineGroup struct {
	Source   domain.PlaySource     `json:"source"`
	Episodes []domain.VideoEpisode `json:"episodes"`
}

type VideoDetailView struct {
	Video     domain.Video           `json:"video"`
	PlayLines []PlayLineGroup        `json:"play_lines"`
	Downloads []domain.VideoDownload `json:"downloads"`
	Related   []domain.Video         `json:"related"`
}

func (s *Service) Bootstrap(ctx context.Context, siteName string) (*BootstrapView, error) {
	var cats []domain.Category
	if err := s.db.WithContext(ctx).
		Where("is_visible = ? AND parent_id = 0 AND (model_type = '' OR model_type = 'video')", true).
		Order("sort_order ASC, id ASC").
		Find(&cats).Error; err != nil {
		return nil, err
	}

	var activeTheme domain.ThemeRecord
	var themePtr *domain.ThemeRecord
	if err := s.db.WithContext(ctx).Where("is_active = ?", true).First(&activeTheme).Error; err == nil {
		themePtr = &activeTheme
	}

	return &BootstrapView{
		SiteName:   siteName,
		Categories: cats,
		Theme:      themePtr,
	}, nil
}

func (s *Service) Home(ctx context.Context) (*HomeView, error) {
	view := &HomeView{}

	if err := s.db.WithContext(ctx).Preload("Category").
		Where("status = ? AND is_featured = ?", domain.VideoStatusPublished, true).
		Order("updated_at DESC").Limit(6).Find(&view.Featured).Error; err != nil {
		return nil, err
	}

	if err := s.db.WithContext(ctx).Preload("Category").
		Where("status = ?", domain.VideoStatusPublished).
		Order("updated_at DESC").Limit(12).Find(&view.Latest).Error; err != nil {
		return nil, err
	}

	if err := s.db.WithContext(ctx).Preload("Category").
		Where("status = ?", domain.VideoStatusPublished).
		Order("hits_total DESC").Limit(10).Find(&view.Hot).Error; err != nil {
		return nil, err
	}

	var topCats []domain.Category
	if err := s.db.WithContext(ctx).
		Where("parent_id = 0 AND is_visible = ?", true).
		Order("sort_order ASC").Find(&topCats).Error; err != nil {
		return nil, err
	}

	for _, cat := range topCats {
		catIDs := s.expandCategoryIDs(ctx, cat.ID)
		var vids []domain.Video
		_ = s.db.WithContext(ctx).
			Where("status = ? AND category_id IN ?", domain.VideoStatusPublished, catIDs).
			Order("updated_at DESC").Limit(12).Find(&vids).Error
		view.Sections = append(view.Sections, CategorySection{
			Category: cat,
			Videos:   vids,
		})
	}

	return view, nil
}

func (s *Service) ListVideos(ctx context.Context, q VideoQuery) (*VideoListResult, error) {
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 || q.PageSize > 60 {
		q.PageSize = 24
	}

	tx := s.db.WithContext(ctx).Model(&domain.Video{}).
		Where("videos.status = ?", domain.VideoStatusPublished)

	if q.CategoryID > 0 {
		tx = tx.Where("videos.category_id IN ?", s.expandCategoryIDs(ctx, q.CategoryID))
	} else if q.CategorySlug != "" {
		var cat domain.Category
		if err := s.db.WithContext(ctx).Where("slug = ?", q.CategorySlug).First(&cat).Error; err == nil {
			tx = tx.Where("videos.category_id IN ?", s.expandCategoryIDs(ctx, cat.ID))
		}
	}
	if q.Region != "" {
		tx = tx.Where("videos.region = ?", q.Region)
	}
	if q.Year > 0 {
		tx = tx.Where("videos.release_year = ?", q.Year)
	}
	if letter := strings.ToUpper(strings.TrimSpace(q.Letter)); letter != "" {
		tx = tx.Where("videos.letter = ?", letter)
	}
	if q.Genre != "" {
		// Cross-dialect fallback; Phase 2 switches to video_tags join / PG GIN operator
		tx = tx.Where("videos.genres LIKE ?", "%\""+strings.TrimSpace(q.Genre)+"\"%")
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		if s.search != nil && s.search.Name() == "meilisearch" {
			var catID int64
			if q.CategorySlug != "" {
				var cat domain.Category
				if err := s.db.WithContext(ctx).Where("slug = ?", q.CategorySlug).First(&cat).Error; err == nil {
					catID = cat.ID
				}
			}
			if hits, err := s.search.Search(ctx, search.SearchParams{
				Keyword:    kw,
				CategoryID: catID,
				Region:     q.Region,
				Year:       q.Year,
				Page:       q.Page,
				PageSize:   q.PageSize,
			}); err == nil && hits != nil {
				if len(hits.IDs) == 0 {
					s.RecordSearchKeyword(ctx, kw, 0)
					return &VideoListResult{
						Items:      []domain.Video{},
						Pagination: Pagination{Page: q.Page, PageSize: q.PageSize, Total: 0, TotalPages: 0},
					}, nil
				}
				s.RecordSearchKeyword(ctx, kw, hits.Total)
				var items []domain.Video
				_ = s.db.WithContext(ctx).Preload("Category").Where("id IN ?", hits.IDs).Find(&items).Error
				totalPages := (hits.Total + int64(q.PageSize) - 1) / int64(q.PageSize)
				return &VideoListResult{
					Items: items,
					Pagination: Pagination{Page: q.Page, PageSize: q.PageSize, Total: hits.Total, TotalPages: totalPages},
				}, nil
			}
		}
		like := "%" + kw + "%"
		tx = tx.Where("videos.title LIKE ? OR videos.sub_title LIKE ? OR videos.normalized_title LIKE ?", like, like, strings.ToLower(like))
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}

	orderClause := "videos.updated_at DESC"
	switch q.Sort {
	case "day":
		orderClause = "videos.hits_day DESC, videos.hits_total DESC"
	case "week":
		orderClause = "videos.hits_week DESC, videos.hits_total DESC"
	case "month":
		orderClause = "videos.hits_month DESC, videos.hits_total DESC"
	case "hot":
		orderClause = "videos.hits_total DESC, videos.updated_at DESC"
	case "rating":
		orderClause = "videos.rating DESC, videos.hits_total DESC"
	}

	var items []domain.Video
	if err := tx.Preload("Category").
		Order(orderClause).
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).
		Find(&items).Error; err != nil {
		return nil, err
	}

	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		s.RecordSearchKeyword(ctx, kw, total)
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

func (s *Service) GetVideoDetail(ctx context.Context, slug string) (*VideoDetailView, error) {
	var video domain.Video
	if err := s.db.WithContext(ctx).Preload("Category").
		Where("slug = ? AND status = ?", slug, domain.VideoStatusPublished).
		First(&video).Error; err != nil {
		return nil, err
	}

	var episodes []domain.VideoEpisode
	if err := s.db.WithContext(ctx).Preload("Source").
		Where("video_id = ?", video.ID).
		Order("source_id ASC, sort_order ASC, episode_no ASC").
		Find(&episodes).Error; err != nil {
		return nil, err
	}

	groupMap := make(map[int64]*PlayLineGroup)
	var order []int64
	for _, ep := range episodes {
		if ep.Source == nil || !ep.Source.IsEnabled {
			continue
		}
		g, exists := groupMap[ep.SourceID]
		if !exists {
			g = &PlayLineGroup{Source: *ep.Source}
			groupMap[ep.SourceID] = g
			order = append(order, ep.SourceID)
		}
		g.Episodes = append(g.Episodes, ep)
	}

	lines := make([]PlayLineGroup, 0, len(order))
	for _, id := range order {
		lines = append(lines, *groupMap[id])
	}
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].Source.SortOrder != lines[j].Source.SortOrder {
			return lines[i].Source.SortOrder < lines[j].Source.SortOrder
		}
		return lines[i].Source.ID < lines[j].Source.ID
	})

	var downloads []domain.VideoDownload
	_ = s.db.WithContext(ctx).
		Where("video_id = ?", video.ID).
		Order("sort_order ASC, id ASC").
		Find(&downloads).Error

	var related []domain.Video
	_ = s.db.WithContext(ctx).
		Where("status = ? AND category_id = ? AND id <> ?", domain.VideoStatusPublished, video.CategoryID, video.ID).
		Order("hits_total DESC").Limit(8).Find(&related).Error

	return &VideoDetailView{
		Video:     video,
		PlayLines: lines,
		Downloads: downloads,
		Related:   related,
	}, nil
}
