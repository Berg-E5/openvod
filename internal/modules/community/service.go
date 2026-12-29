package community

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"html"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

// --- Watch Histories ---

type UpsertHistoryInput struct {
	VideoID     int64 `json:"video_id"`
	EpisodeID   int64 `json:"episode_id"`
	ProgressSec int   `json:"progress_sec"`
	DurationSec int   `json:"duration_sec"`
}

func (s *Service) UpsertHistory(ctx context.Context, userID int64, in UpsertHistoryInput) error {
	if in.VideoID <= 0 || in.EpisodeID <= 0 {
		return errors.New("video_id and episode_id are required")
	}
	var existing domain.UserHistory
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND video_id = ?", userID, in.VideoID).
		First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		return s.db.WithContext(ctx).Create(&domain.UserHistory{
			UserID:      userID,
			VideoID:     in.VideoID,
			EpisodeID:   in.EpisodeID,
			ProgressSec: in.ProgressSec,
			DurationSec: in.DurationSec,
			UpdatedAt:   time.Now(),
		}).Error
	}
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Model(&existing).Updates(map[string]any{
		"episode_id":   in.EpisodeID,
		"progress_sec": in.ProgressSec,
		"duration_sec": in.DurationSec,
		"updated_at":   time.Now(),
	}).Error
}

func (s *Service) ListHistories(ctx context.Context, userID int64, limit int) ([]domain.UserHistory, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var items []domain.UserHistory
	err := s.db.WithContext(ctx).
		Preload("Video").
		Preload("Episode").
		Where("user_id = ?", userID).
		Order("updated_at DESC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

// --- Favorites ---

func (s *Service) AddFavorite(ctx context.Context, userID, videoID int64) error {
	var existing domain.UserFavorite
	if err := s.db.WithContext(ctx).Where("user_id = ? AND video_id = ?", userID, videoID).First(&existing).Error; err == nil {
		return nil
	}
	return s.db.WithContext(ctx).Create(&domain.UserFavorite{
		UserID:  userID,
		VideoID: videoID,
	}).Error
}

func (s *Service) RemoveFavorite(ctx context.Context, userID, videoID int64) error {
	return s.db.WithContext(ctx).Where("user_id = ? AND video_id = ?", userID, videoID).Delete(&domain.UserFavorite{}).Error
}

func (s *Service) ListFavorites(ctx context.Context, userID int64) ([]domain.UserFavorite, error) {
	var items []domain.UserFavorite
	err := s.db.WithContext(ctx).
		Preload("Video").
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&items).Error
	return items, err
}

// --- Danmaku ---

type PostDanmakuInput struct {
	EpisodeID  int64   `json:"episode_id"`
	TimeOffset float64 `json:"time_offset"`
	Color      string  `json:"color"`
	Mode       int16   `json:"mode"`
	Content    string  `json:"content"`
}

func (s *Service) ListDanmaku(ctx context.Context, episodeID int64) ([]domain.Danmaku, error) {
	var items []domain.Danmaku
	err := s.db.WithContext(ctx).
		Where("episode_id = ? AND status = 1", episodeID).
		Order("time_offset ASC").
		Limit(2000).
		Find(&items).Error
	return items, err
}

func (s *Service) PostDanmaku(ctx context.Context, userID *int64, ip string, in PostDanmakuInput) (*domain.Danmaku, error) {
	gov := s.GetGovernance(ctx)
	if !gov.CommentEnabled {
		return nil, errors.New("管理员已关闭全站弹幕与评论功能")
	}
	if gov.CommentRequireLogin && userID == nil {
		return nil, errors.New("请先登录会员账号后再发送弹幕")
	}
	text := gov.SanitizeSensitiveWords(strings.TrimSpace(in.Content))
	if in.EpisodeID <= 0 || text == "" {
		return nil, errors.New("弹幕内容不能为空")
	}
	if len([]rune(text)) > 100 {
		return nil, errors.New("单条弹幕不能超过 100 字")
	}
	color := strings.TrimSpace(in.Color)
	if !strings.HasPrefix(color, "#") || (len(color) != 4 && len(color) != 7) {
		color = "#FFFFFF"
	}
	rec := domain.Danmaku{
		EpisodeID:  in.EpisodeID,
		UserID:     userID,
		TimeOffset: in.TimeOffset,
		Color:      color,
		Mode:       in.Mode,
		Content:    html.EscapeString(text),
		IPHash:     hashIP(ip),
		Status:     1,
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	return &rec, nil
}

// --- Comments & Video Requests ---

type PostCommentInput struct {
	VideoID    *int64 `json:"video_id,omitempty"`
	ParentID   int64  `json:"parent_id"`
	AuthorName string `json:"author_name"`
	Content    string `json:"content"`
	Rating     int16  `json:"rating"`
}

func (s *Service) ListComments(ctx context.Context, videoID *int64, includeAll bool) ([]domain.Comment, error) {
	tx := s.db.WithContext(ctx).Model(&domain.Comment{})
	if !includeAll {
		tx = tx.Where("status = 1")
	}
	if videoID != nil && *videoID > 0 {
		tx = tx.Where("video_id = ?", *videoID)
	} else if !includeAll {
		tx = tx.Where("video_id IS NULL")
	}
	var items []domain.Comment
	err := tx.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *Service) PostComment(ctx context.Context, userID *int64, ip string, in PostCommentInput) (*domain.Comment, error) {
	gov := s.GetGovernance(ctx)
	if !gov.CommentEnabled {
		return nil, errors.New("管理员已关闭全站评论功能")
	}
	if gov.CommentRequireLogin && userID == nil {
		return nil, errors.New("请先登录会员账号后再发表评论")
	}
	content := gov.SanitizeSensitiveWords(strings.TrimSpace(in.Content))
	if content == "" || len([]rune(content)) > 1000 {
		return nil, errors.New("评论内容需在 1~1000 字之间")
	}
	author := gov.SanitizeSensitiveWords(strings.TrimSpace(in.AuthorName))
	if author == "" {
		author = "影迷游客"
	}
	if in.Rating < 0 || in.Rating > 10 {
		in.Rating = 0
	}
	status := int16(1)
	if gov.CommentAudit {
		status = 0
	}
	rec := domain.Comment{
		VideoID:    in.VideoID,
		UserID:     userID,
		ParentID:   in.ParentID,
		AuthorName: html.EscapeString(author),
		Content:    html.EscapeString(content),
		Rating:     in.Rating,
		IPHash:     hashIP(ip),
		Status:     status,
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return nil, err
	}
	// Bypass GORM default:1 tag when pre-audit requires status=0
	if status == 0 {
		_ = s.db.WithContext(ctx).Model(&rec).Update("status", 0).Error
		rec.Status = 0
	}
	return &rec, nil
}

func (s *Service) DeleteComment(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.Comment{}, id).Error
}

func hashIP(ip string) string {
	sum := sha256.Sum256([]byte("openvod-ip:" + ip))
	return hex.EncodeToString(sum[:12])
}
