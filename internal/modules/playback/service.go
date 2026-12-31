package playback

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/plugin"
	"gorm.io/gorm"
)

var (
	ErrVIPRequired  = errors.New("该剧集为 VIP 专享内容，请开通会员或兑换卡密后观看")
	ErrTVODRequired = errors.New("该影片为单部点播付费内容，请在线购买解锁后观看")
)

type Service struct {
	db      *gorm.DB
	storage storage.Driver
	signer  *security.URLSigner
	plugins *plugin.Manager
}

func NewService(db *gorm.DB, store storage.Driver, signer *security.URLSigner, plugins *plugin.Manager) *Service {
	return &Service{
		db:      db,
		storage: store,
		signer:  signer,
		plugins: plugins,
	}
}

type PlaybackInfo struct {
	Mode            string         `json:"mode"` // hls | iframe | mp4
	URL             string         `json:"url"`
	IframeURL       string         `json:"iframe_url"`
	FallbackParsers []string       `json:"fallback_parsers,omitempty"`
	PlayTip         string         `json:"play_tip,omitempty"`
	PointsPlay      int            `json:"points_play"`
	AdFree          bool           `json:"ad_free"`
	VIPRequired     bool           `json:"vip_required"`
	TVODPriceCents  int            `json:"tvod_price_cents"`
	PreviewOnly     bool           `json:"preview_only"`
	PreviewSec      int            `json:"preview_sec"`
	SpriteVTT       string         `json:"sprite_vtt"`
	IntroEndSec     int            `json:"intro_end_sec"`
	OutroStartSec   int            `json:"outro_start_sec"`
	Subtitles       domain.JSONMap `json:"subtitles"`
}

type PlayManifest struct {
	VideoID       int64        `json:"video_id"`
	VideoTitle    string       `json:"video_title"`
	VideoSlug     string       `json:"video_slug"`
	EpisodeID     int64        `json:"episode_id"`
	EpisodeTitle  string       `json:"episode_title"`
	SourceCode    string       `json:"source_code"`
	SourceName    string       `json:"source_name"`
	SourceType    string       `json:"source_type"`
	Playback      PlaybackInfo `json:"playback"`
	NextEpisodeID int64        `json:"next_episode_id"`
}

func (s *Service) ResolvePlayback(ctx context.Context, episodeID int64) (*PlayManifest, error) {
	return s.ResolvePlaybackForUser(ctx, episodeID, nil)
}

func (s *Service) ResolvePlaybackForUser(ctx context.Context, episodeID int64, viewer *domain.User) (*PlayManifest, error) {
	var ep domain.VideoEpisode
	if err := s.db.WithContext(ctx).
		Preload("Source").
		Preload("Asset").
		First(&ep, episodeID).Error; err != nil {
		return nil, err
	}

	var video domain.Video
	if err := s.db.WithContext(ctx).First(&video, ep.VideoID).Error; err != nil {
		return nil, err
	}

	if ep.Source == nil {
		return nil, fmt.Errorf("episode %d missing play source", ep.ID)
	}

	isActiveVIP := false
	groupTrysee := 60
	adFree := false
	var activeGroup domain.MemberGroup
	hasGroup := false
	if viewer != nil {
		if viewer.Role == "super_admin" || viewer.Role == "editor" {
			isActiveVIP = true
			adFree = true
		} else {
			vipValid := viewer.VIPExpireAt != nil && viewer.VIPExpireAt.After(time.Now())
			if viewer.GroupID > 0 {
				var grp domain.MemberGroup
				if err := s.db.WithContext(ctx).First(&grp, viewer.GroupID).Error; err == nil {
					activeGroup = grp
					hasGroup = true
					if grp.CanWatchVIP && vipValid {
						isActiveVIP = true
					}
					if grp.AdFree && (!grp.CanWatchVIP || vipValid) {
						adFree = true
					}
					if grp.TryseeSec > 0 {
						groupTrysee = grp.TryseeSec
					}
				}
			}
			if !isActiveVIP && vipValid {
				isActiveVIP = true
				adFree = true
			}
		}
	} else {
		var guest domain.MemberGroup
		if err := s.db.WithContext(ctx).Where("code = ?", "guest").First(&guest).Error; err == nil {
			activeGroup = guest
			hasGroup = true
			if guest.TryseeSec > 0 {
				groupTrysee = guest.TryseeSec
			}
		}
	}

	// Enforce MacCMS-style per-category Popedom (play / trysee) if explicitly configured on the member group
	catPlayBlocked := false
	catTryseeAllowed := false
	if hasGroup && !isActiveVIP && len(activeGroup.CategoryPopedom) > 0 {
		catKey := fmt.Sprintf("%d", video.CategoryID)
		if rawPerm, ok := activeGroup.CategoryPopedom[catKey].(map[string]any); ok {
			if playOK, exists := rawPerm["play"].(bool); exists && !playOK {
				catPlayBlocked = true
			}
			if tryOK, exists := rawPerm["trysee"].(bool); exists && tryOK {
				catTryseeAllowed = true
			}
		}
	}

	previewOnly := false
	previewSec := 0
	if video.TVODPriceCents > 0 || video.PointsPlay > 0 {
		ownsTVOD := false
		if viewer != nil {
			if viewer.Role == "super_admin" || viewer.Role == "editor" {
				ownsTVOD = true
			} else {
				var cnt int64
				_ = s.db.WithContext(ctx).Model(&domain.UserPurchase{}).
					Where("user_id = ? AND video_id = ?", viewer.ID, video.ID).Count(&cnt).Error
				ownsTVOD = cnt > 0
			}
		}
		if !ownsTVOD {
			if ep.PreviewSec > 0 {
				previewOnly = true
				previewSec = ep.PreviewSec
			} else {
				return nil, ErrTVODRequired
			}
		}
	} else if (ep.IsVIP || catPlayBlocked) && !isActiveVIP {
		effPreview := ep.PreviewSec
		if effPreview == 0 && (groupTrysee > 0 && (!catPlayBlocked || catTryseeAllowed)) {
			effPreview = groupTrysee
		}
		if effPreview > 0 {
			previewOnly = true
			previewSec = effPreview
		} else {
			return nil, ErrVIPRequired
		}
	}

	playTip, _ := ep.Source.ParserConfig["tip"].(string)
	pb := PlaybackInfo{
		Mode:            "hls",
		URL:             ep.PlayURL,
		PlayTip:         playTip,
		PointsPlay:      video.PointsPlay,
		AdFree:          adFree,
		VIPRequired:     ep.IsVIP,
		TVODPriceCents: video.TVODPriceCents,
		PreviewOnly:    previewOnly,
		PreviewSec:    previewSec,
		IntroEndSec:   ep.IntroEndSec,
		OutroStartSec: ep.OutroStartSec,
		Subtitles:     ep.Subtitles,
	}

	switch ep.Source.SourceType {
	case domain.SourceTypeHostedHLS:
		if ep.Asset != nil && ep.Asset.MasterM3U8Key != "" {
			rawURL := fmt.Sprintf("/api/v1/public/hls/playlist/%d", ep.Asset.ID)
			pb.URL = s.signer.SignURL(rawURL)
			if ep.Asset.SpriteVTTKey != "" {
				pb.SpriteVTT = s.storage.PublicURL(ep.Asset.SpriteVTTKey)
			}
		}
	default:
		primaryParser := ""
		if p, ok := ep.Source.ParserConfig["primary_parser"].(string); ok {
			primaryParser = strings.TrimSpace(p)
		}
		isM3U8 := isDirectHLSURL(ep.PlayURL)
		isMP4 := isDirectMP4URL(ep.PlayURL)
		useIframe := ep.Source.SourceType == domain.SourceTypeParserIframe ||
			primaryParser != "" ||
			(strings.TrimSpace(ep.PlayURL) != "" && !isM3U8 && !isMP4)

		if useIframe {
			pb.Mode = "iframe"
			if primaryParser != "" && !strings.HasPrefix(ep.PlayURL, primaryParser) {
				pb.IframeURL = primaryParser + ep.PlayURL
			} else {
				pb.IframeURL = ep.PlayURL
			}
			if rawList, ok := ep.Source.ParserConfig["fallback_parsers"].([]any); ok {
				for _, item := range rawList {
					if p, ok := item.(string); ok && strings.TrimSpace(p) != "" {
						pb.FallbackParsers = append(pb.FallbackParsers, strings.TrimSpace(p)+ep.PlayURL)
					}
				}
			} else if rawStrs, ok := ep.Source.ParserConfig["fallback_parsers"].([]string); ok {
				for _, p := range rawStrs {
					if strings.TrimSpace(p) != "" {
						pb.FallbackParsers = append(pb.FallbackParsers, strings.TrimSpace(p)+ep.PlayURL)
					}
				}
			}
			// If a parser wraps an already-embeddable share page (/share/ or /s/), also offer direct embed as last fallback
			lowEpURL := strings.ToLower(ep.PlayURL)
			if primaryParser != "" && (strings.Contains(lowEpURL, "/share/") || strings.Contains(lowEpURL, "/s/")) {
				pb.FallbackParsers = append(pb.FallbackParsers, ep.PlayURL)
			}
			pb.URL = ""
		} else if isMP4 {
			pb.Mode = "mp4"
		} else {
			pb.Mode = "hls"
			if adFilter, ok := ep.Source.ParserConfig["enable_ad_filter"].(bool); ok && adFilter && ep.PlayURL != "" {
				proxyRaw := "/api/v1/public/proxy/m3u8?url=" + url.QueryEscape(ep.PlayURL)
				pb.URL = s.signer.SignURL(proxyRaw)
			}
		}
	}

	if s.plugins != nil {
		hookPayload := map[string]any{
			"video_id":    video.ID,
			"episode_id":  ep.ID,
			"source_code": ep.Source.Code,
			"play_url":    pb.URL,
			"iframe_url":  pb.IframeURL,
			"is_vip":      ep.IsVIP,
		}
		if modified, err := s.plugins.RunHook(ctx, "play.before_resolve", hookPayload); err == nil && modified != nil {
			if u, ok := modified["play_url"].(string); ok && u != "" {
				pb.URL = u
			}
			if u, ok := modified["iframe_url"].(string); ok && u != "" {
				pb.IframeURL = u
			}
		}
	}

	var nextEp domain.VideoEpisode
	var nextID int64
	if err := s.db.WithContext(ctx).
		Where("video_id = ? AND source_id = ? AND episode_no > ?", ep.VideoID, ep.SourceID, ep.EpisodeNo).
		Order("episode_no ASC").First(&nextEp).Error; err == nil {
		nextID = nextEp.ID
	}

	return &PlayManifest{
		VideoID:       video.ID,
		VideoTitle:    video.Title,
		VideoSlug:     video.Slug,
		EpisodeID:     ep.ID,
		EpisodeTitle:  ep.Title,
		SourceCode:    ep.Source.Code,
		SourceName:    ep.Source.Name,
		SourceType:    ep.Source.SourceType,
		Playback:      pb,
		NextEpisodeID: nextID,
	}, nil
}

func stripURLQuery(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.IndexAny(s, "?#"); idx >= 0 {
		return s[:idx]
	}
	return s
}

func isDirectHLSURL(raw string) bool {
	p := stripURLQuery(raw)
	return strings.HasSuffix(p, ".m3u8") ||
		strings.Contains(p, ".m3u8") ||
		strings.Contains(p, "/api/v1/public/hls/") ||
		strings.Contains(p, "/api/v1/public/proxy/m3u8")
}

func isDirectMP4URL(raw string) bool {
	p := stripURLQuery(raw)
	return strings.HasSuffix(p, ".mp4") ||
		strings.HasSuffix(p, ".webm") ||
		strings.HasSuffix(p, ".ogg") ||
		strings.HasSuffix(p, ".mkv")
}
