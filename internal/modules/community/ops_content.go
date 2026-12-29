package community

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- 1. Movie News / Editorial Articles (影视资讯与解说 SEO 模块) ---

type ArticleDetailView struct {
	Article      domain.Article `json:"article"`
	RelatedVideo *domain.Video  `json:"related_video,omitempty"`
}

func (s *Service) ListArticles(ctx context.Context, category string, includeDrafts bool, limit int) ([]domain.Article, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	tx := s.db.WithContext(ctx).Model(&domain.Article{})
	if !includeDrafts {
		tx = tx.Where("status = 1")
	}
	if cat := strings.TrimSpace(category); cat != "" {
		tx = tx.Where("category = ?", cat)
	}
	var items []domain.Article
	err := tx.Order("published_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) GetArticleBySlug(ctx context.Context, slug string) (*ArticleDetailView, error) {
	var art domain.Article
	if err := s.db.WithContext(ctx).Where("slug = ? AND status = 1", slug).First(&art).Error; err != nil {
		return nil, err
	}
	_ = s.db.WithContext(ctx).Model(&art).Update("hits", gorm.Expr("hits + 1")).Error
	art.Hits++
	var rel *domain.Video
	if art.RelatedVideoID != nil && *art.RelatedVideoID > 0 {
		var v domain.Video
		if err := s.db.WithContext(ctx).First(&v, *art.RelatedVideoID).Error; err == nil {
			rel = &v
		}
	}
	return &ArticleDetailView{Article: art, RelatedVideo: rel}, nil
}

func (s *Service) CreateArticle(ctx context.Context, art *domain.Article) error {
	art.Title = strings.TrimSpace(art.Title)
	if art.Title == "" {
		return errors.New("资讯标题不能为空")
	}
	art.Slug = strings.TrimSpace(art.Slug)
	if art.Slug == "" {
		art.Slug = fmt.Sprintf("news-%d", time.Now().UnixMilli())
	}
	if strings.TrimSpace(art.Category) == "" {
		art.Category = "影视资讯"
	}
	if strings.TrimSpace(art.Author) == "" {
		art.Author = "编辑部"
	}
	if art.PublishedAt.IsZero() {
		art.PublishedAt = time.Now()
	}
	return s.db.WithContext(ctx).Create(art).Error
}

func (s *Service) UpdateArticle(ctx context.Context, id int64, patch *domain.Article) (*domain.Article, error) {
	var existing domain.Article
	if err := s.db.WithContext(ctx).First(&existing, id).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(patch.Title) != "" {
		existing.Title = strings.TrimSpace(patch.Title)
	}
	if strings.TrimSpace(patch.Slug) != "" {
		existing.Slug = strings.TrimSpace(patch.Slug)
	}
	if strings.TrimSpace(patch.Category) != "" {
		existing.Category = strings.TrimSpace(patch.Category)
	}
	existing.CoverURL = patch.CoverURL
	existing.Summary = patch.Summary
	existing.ContentHTML = patch.ContentHTML
	if strings.TrimSpace(patch.Author) != "" {
		existing.Author = strings.TrimSpace(patch.Author)
	}
	existing.RelatedVideoID = patch.RelatedVideoID
	existing.Status = patch.Status
	if err := s.db.WithContext(ctx).Save(&existing).Error; err != nil {
		return nil, err
	}
	return &existing, nil
}

func (s *Service) DeleteArticle(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.Article{}, id).Error
}

// --- 2. Playback Error Reports (播放页一键报错反馈工单) ---

type SubmitReportInput struct {
	VideoID    int64  `json:"video_id"`
	EpisodeID  int64  `json:"episode_id"`
	SourceCode string `json:"source_code"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail"`
}

func (s *Service) SubmitReport(ctx context.Context, ip string, in SubmitReportInput) (*domain.VideoReport, error) {
	if in.VideoID <= 0 && in.EpisodeID <= 0 {
		return nil, errors.New("缺少影片或剧集标识")
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		reason = "cannot_play"
	}
	videoTitle := ""
	if in.VideoID <= 0 && in.EpisodeID > 0 {
		var ep domain.VideoEpisode
		if err := s.db.WithContext(ctx).First(&ep, in.EpisodeID).Error; err == nil {
			in.VideoID = ep.VideoID
		}
	}
	if in.VideoID > 0 {
		var v domain.Video
		if err := s.db.WithContext(ctx).Select("title").First(&v, in.VideoID).Error; err == nil {
			videoTitle = v.Title
		}
	}

	rec := domain.VideoReport{
		VideoID:    in.VideoID,
		EpisodeID:  in.EpisodeID,
		VideoTitle: videoTitle,
		SourceCode: strings.TrimSpace(in.SourceCode),
		Reason:     html.EscapeString(reason),
		Detail:     html.EscapeString(strings.TrimSpace(in.Detail)),
		ReporterIP: ip,
		Status:     "open",
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) ListReports(ctx context.Context, status string, limit int) ([]domain.VideoReport, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	tx := s.db.WithContext(ctx).Model(&domain.VideoReport{})
	if st := strings.TrimSpace(status); st != "" {
		tx = tx.Where("status = ?", st)
	}
	var items []domain.VideoReport
	err := tx.Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) ResolveReport(ctx context.Context, id int64, status, adminNote string) (*domain.VideoReport, error) {
	var rec domain.VideoReport
	if err := s.db.WithContext(ctx).First(&rec, id).Error; err != nil {
		return nil, err
	}
	if status != "resolved" && status != "ignored" && status != "open" {
		status = "resolved"
	}
	now := time.Now()
	rec.Status = status
	rec.AdminNote = strings.TrimSpace(adminNote)
	if status != "open" {
		rec.ResolvedAt = &now
	}
	if err := s.db.WithContext(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// --- 3. Public Guestbook & Movie Requests (独立求片留言板) ---

type PostGuestbookInput struct {
	AuthorName string `json:"author_name"`
	Category   string `json:"category"` // request | feedback
	Content    string `json:"content"`
}

func (s *Service) ListGuestbook(ctx context.Context, category string, limit int) ([]domain.Guestbook, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	tx := s.db.WithContext(ctx).Model(&domain.Guestbook{})
	if cat := strings.TrimSpace(category); cat != "" {
		tx = tx.Where("category = ?", cat)
	}
	var items []domain.Guestbook
	err := tx.Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) PostGuestbook(ctx context.Context, userID *int64, ip string, in PostGuestbookInput) (*domain.Guestbook, error) {
	gov := s.GetGovernance(ctx)
	if !gov.GbookEnabled {
		return nil, errors.New("管理员已关闭求片留言板")
	}
	if gov.GbookRequireLogin && userID == nil {
		return nil, errors.New("请先登录会员账号后再提交求片留言")
	}
	content := gov.SanitizeSensitiveWords(strings.TrimSpace(in.Content))
	if content == "" || len([]rune(content)) > 600 {
		return nil, errors.New("留言或求片内容需在 1~600 字之间")
	}
	author := gov.SanitizeSensitiveWords(strings.TrimSpace(in.AuthorName))
	if author == "" {
		author = "匿名影迷"
	}
	cat := in.Category
	if cat != "request" && cat != "feedback" {
		cat = "request"
	}
	rec := domain.Guestbook{
		UserID:     userID,
		AuthorName: html.EscapeString(author),
		Category:   cat,
		Content:    html.EscapeString(content),
		Status:     "open",
		IPHash:     hashIP(ip),
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) ReplyGuestbook(ctx context.Context, id int64, reply, status string) (*domain.Guestbook, error) {
	var rec domain.Guestbook
	if err := s.db.WithContext(ctx).First(&rec, id).Error; err != nil {
		return nil, err
	}
	now := time.Now()
	rec.AdminReply = strings.TrimSpace(reply)
	if status != "fulfilled" && status != "replied" && status != "open" {
		status = "replied"
	}
	rec.Status = status
	rec.RepliedAt = &now
	if err := s.db.WithContext(ctx).Save(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

func (s *Service) DeleteGuestbook(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.Guestbook{}, id).Error
}

// --- 4. SEO Friend Links (友情链接管理) ---

func (s *Service) ListFriendLinks(ctx context.Context, enabledOnly bool) ([]domain.FriendLink, error) {
	tx := s.db.WithContext(ctx).Model(&domain.FriendLink{})
	if enabledOnly {
		tx = tx.Where("is_enabled = ?", true)
	}
	var items []domain.FriendLink
	err := tx.Order("sort_order ASC, id ASC").Find(&items).Error
	return items, err
}

func (s *Service) CreateFriendLink(ctx context.Context, link *domain.FriendLink) error {
	link.Name = strings.TrimSpace(link.Name)
	link.URL = strings.TrimSpace(link.URL)
	if link.Name == "" || link.URL == "" {
		return errors.New("友链名称和网址不能为空")
	}
	return s.db.WithContext(ctx).Create(link).Error
}

func (s *Service) DeleteFriendLink(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.FriendLink{}, id).Error
}

// --- 5. Site Anti-Loss Popup Announcement (首页防失联弹窗公告) ---

type SitePopupConfig struct {
	Enabled     bool   `json:"enabled"`
	Title       string `json:"title"`
	ContentHTML string `json:"content_html"`
	Version     string `json:"version"` // changing version forces popup to re-show
	ButtonText  string `json:"button_text"`
}

func (s *Service) GetSitePopup(ctx context.Context) SitePopupConfig {
	cfg := SitePopupConfig{
		Enabled:    false,
		Title:      "站点防失联公告",
		ButtonText: "我知道了",
		Version:    "v1",
	}
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "site", "popup_notice").
		First(&rec).Error; err == nil && rec.ValueJSON != nil {
		raw, _ := json.Marshal(rec.ValueJSON)
		_ = json.Unmarshal(raw, &cfg)
	}
	return cfg
}

func (s *Service) SaveSitePopup(ctx context.Context, cfg SitePopupConfig) error {
	if strings.TrimSpace(cfg.ButtonText) == "" {
		cfg.ButtonText = "我知道了"
	}
	if strings.TrimSpace(cfg.Version) == "" {
		cfg.Version = fmt.Sprintf("v%d", time.Now().Unix())
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var m domain.JSONMap
	_ = json.Unmarshal(raw, &m)
	return s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "site",
		KeyName:   "popup_notice",
		ValueJSON: m,
		IsSecret:  false,
		UpdatedAt: time.Now(),
	}).Error
}
