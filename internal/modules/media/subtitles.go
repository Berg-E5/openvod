package media

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
)

var srtTimestampRe = regexp.MustCompile(`(\d{2}:\d{2}:\d{2}),(\d{3})\s*-->\s*(\d{2}:\d{2}:\d{2}),(\d{3})`)

// ConvertSRTToWebVTT converts standard SubRip (.srt) text into browser-native WebVTT (.vtt).
func ConvertSRTToWebVTT(raw string) string {
	clean := strings.TrimPrefix(raw, "\xef\xbb\xbf")
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	if strings.HasPrefix(strings.TrimSpace(clean), "WEBVTT") {
		return clean
	}
	converted := srtTimestampRe.ReplaceAllString(clean, "$1.$2 --> $3.$4")
	return "WEBVTT\n\n" + strings.TrimSpace(converted) + "\n"
}

type SubtitleTrack struct {
	Lang  string `json:"lang"`
	Label string `json:"label"`
	URL   string `json:"url"`
}

// UploadSubtitle stores a .vtt or .srt (auto-converted to WebVTT) subtitle track and attaches it to an episode.
func (s *Service) UploadSubtitle(ctx context.Context, episodeID int64, lang, label, filename string, data []byte) (*SubtitleTrack, error) {
	var ep domain.VideoEpisode
	if err := s.db.WithContext(ctx).First(&ep, episodeID).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(lang) == "" {
		lang = "zh-CN"
	}
	if strings.TrimSpace(label) == "" {
		label = "简体中文"
	}

	content := string(data)
	if strings.EqualFold(filepath.Ext(filename), ".srt") || !strings.HasPrefix(strings.TrimSpace(content), "WEBVTT") {
		content = ConvertSRTToWebVTT(content)
	}

	key := fmt.Sprintf("subtitles/ep_%d_%s.vtt", episodeID, strings.ToLower(lang))
	if err := s.store.Put(ctx, key, bytes.NewBufferString(content), "text/vtt; charset=utf-8"); err != nil {
		return nil, err
	}

	track := SubtitleTrack{
		Lang:  lang,
		Label: label,
		URL:   s.store.PublicURL(key),
	}

	tracks := []any{}
	if ep.Subtitles != nil {
		if existing, ok := ep.Subtitles["tracks"].([]any); ok {
			for _, item := range existing {
				if m, ok := item.(map[string]any); ok && m["lang"] == lang {
					continue
				}
				tracks = append(tracks, item)
			}
		}
	}
	tracks = append(tracks, map[string]any{
		"lang":  track.Lang,
		"label": track.Label,
		"url":   track.URL,
	})

	if err := s.db.WithContext(ctx).Model(&ep).Update("subtitles", domain.JSONMap{"tracks": tracks}).Error; err != nil {
		return nil, err
	}
	return &track, nil
}
