package collector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"gorm.io/gorm"
)

// MacCMSResponse models standard MacCMS v10 JSON API (?ac=detail).
type MacCMSResponse struct {
	Code      int          `json:"code"`
	Msg       string       `json:"msg"`
	Page      any          `json:"page"`
	PageCount int          `json:"pagecount"`
	Total     int          `json:"total"`
	List      []MacCMSItem `json:"list"`
}

type MacCMSItem struct {
	VodID       int64  `json:"vod_id"`
	TypeID      int64  `json:"type_id"`
	TypeName    string `json:"type_name"`
	VodName     string `json:"vod_name"`
	VodSub      string `json:"vod_sub"`
	VodPic      string `json:"vod_pic"`
	VodBlurb    string `json:"vod_blurb"`
	VodContent  string `json:"vod_content"`
	VodYear     string `json:"vod_year"`
	VodArea     string `json:"vod_area"`
	VodLang     string `json:"vod_lang"`
	VodDirector string `json:"vod_director"`
	VodActor    string `json:"vod_actor"`
	VodClass    string `json:"vod_class"`
	VodRemarks  string `json:"vod_remarks"`
	VodScore    string `json:"vod_score"`
	VodDoubanID int64  `json:"vod_douban_id"`
	VodPlayFrom string `json:"vod_play_from"`
	VodPlayURL  string `json:"vod_play_url"`
	VodDownFrom string `json:"vod_down_from"`
	VodDownURL  string `json:"vod_down_url"`
}

type ParsedEpisode struct {
	EpisodeNo int
	Title     string
	URL       string
	RawHash   string
}

type ParsedLine struct {
	SourceCode string
	Episodes   []ParsedEpisode
}

type posterJob struct {
	videoID   int64
	remoteURL string
}

type Service struct {
	db         *gorm.DB
	httpClient *http.Client
	storage    storage.Driver
	posterQ    chan posterJob
}

func NewService(db *gorm.DB) *Service {
	return &Service{
		db:         db,
		httpClient: security.NewSSRFSafeHTTPClient(20 * time.Second),
	}
}

func (s *Service) SetStorage(store storage.Driver) {
	s.storage = store
	if store != nil && s.posterQ == nil {
		s.posterQ = make(chan posterJob, 256)
		for i := 0; i < 4; i++ {
			go s.posterWorker()
		}
	}
}

func (s *Service) posterWorker() {
	for job := range s.posterQ {
		if s.storage == nil || job.videoID <= 0 || job.remoteURL == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if localized, err := s.LocalizePoster(ctx, s.storage, job.remoteURL); err == nil && localized != "" {
			_ = s.db.WithContext(ctx).Model(&domain.Video{}).Where("id = ?", job.videoID).Update("poster_url", localized).Error
		}
		cancel()
	}
}

func (s *Service) enqueuePosterLocalize(videoID int64, remoteURL string) {
	if s.posterQ == nil || videoID <= 0 || !strings.HasPrefix(strings.ToLower(remoteURL), "http") {
		return
	}
	select {
	case s.posterQ <- posterJob{videoID: videoID, remoteURL: remoteURL}:
	default:
		// Queue saturated; keep remote URL without blocking collection throughput
	}
}

var noiseSuffixRe = regexp.MustCompile(`(?i)(\b(?:hd|bd|1080p|720p|4k|tc|ts|cam)\b|抢先版|中字|国语|粤语)`)

// NormalizeTitle produces a deduplication fingerprint by stripping punctuation and common quality suffixes.
func NormalizeTitle(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = noiseSuffixRe.ReplaceAllString(s, "")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ParseMacCMSPlaylist parses MacCMS "$$$" (sources), "#" (episodes), "$" (title$url) format into structured lines.
func ParseMacCMSPlaylist(playFrom, playURL string) []ParsedLine {
	if strings.TrimSpace(playFrom) == "" || strings.TrimSpace(playURL) == "" {
		return nil
	}
	sources := strings.Split(playFrom, "$$$")
	groups := strings.Split(playURL, "$$$")

	var lines []ParsedLine
	for i, rawSource := range sources {
		code := strings.TrimSpace(rawSource)
		if code == "" || i >= len(groups) {
			continue
		}
		rawEps := strings.Split(groups[i], "#")
		var eps []ParsedEpisode
		for idx, item := range rawEps {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			epTitle := fmt.Sprintf("第%02d集", idx+1)
			epURL := item
			if parts := strings.SplitN(item, "$", 2); len(parts) == 2 {
				if t := strings.TrimSpace(parts[0]); t != "" {
					epTitle = t
				}
				epURL = strings.TrimSpace(parts[1])
			}
			if epURL == "" {
				continue
			}
			sum := sha256.Sum256([]byte(epTitle + "|" + epURL))
			eps = append(eps, ParsedEpisode{
				EpisodeNo: idx + 1,
				Title:     epTitle,
				URL:       epURL,
				RawHash:   hex.EncodeToString(sum[:8]),
			})
		}
		if len(eps) > 0 {
			lines = append(lines, ParsedLine{
				SourceCode: code,
				Episodes:   eps,
			})
		}
	}
	return lines
}

// FetchPage calls a MacCMS-compatible JSON/XML API using the SSRF-protected HTTP client.
func (s *Service) FetchPage(ctx context.Context, apiURL string, page int, hours int) (*MacCMSResponse, error) {
	return s.FetchPageWithParam(ctx, apiURL, "", page, hours)
}

// FetchPageWithParam calls a MacCMS-compatible JSON/XML API appending optional per-source attach_param (e.g. "ct=1").
func (s *Service) FetchPageWithParam(ctx context.Context, apiURL, attachParam string, page int, hours int) (*MacCMSResponse, error) {
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("invalid collector api_url: %w", err)
	}
	q := u.Query()
	q.Set("ac", "detail")
	q.Set("pg", strconv.Itoa(page))
	if hours > 0 {
		q.Set("h", strconv.Itoa(hours))
	}
	if ap := strings.TrimPrefix(strings.TrimSpace(attachParam), "&"); ap != "" {
		if extra, parseErr := url.ParseQuery(ap); parseErr == nil {
			for k, vals := range extra {
				if len(vals) > 0 {
					q.Set(k, vals[0])
				}
			}
		}
	}
	u.RawQuery = q.Encode()

	var body []byte
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(400*(1<<(attempt-1))) * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "OpenVOD-Collector/1.6")

		resp, err := s.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		status := resp.StatusCode
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if status >= 500 {
			lastErr = fmt.Errorf("collector upstream status %d", status)
			continue
		}
		if status >= 400 {
			return nil, fmt.Errorf("collector upstream status %d", status)
		}
		body = raw
		lastErr = nil
		break
	}
	if lastErr != nil {
		return nil, lastErr
	}
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "<") {
		return ParseMacCMSXMLDetail(body)
	}
	var parsed MacCMSResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode maccms json: %w", err)
	}
	return &parsed, nil
}

// UpsertItem merges a collected item using default collection rules (backward-compatible).
func (s *Service) UpsertItem(ctx context.Context, localCategoryID int64, item MacCMSItem) (created bool, err error) {
	created, _, err = s.UpsertItemWithRules(ctx, localCategoryID, item, DefaultCollectRules())
	return created, err
}

// UpsertItemWithRules applies MacCMS-grade filter keywords, field replacements, secondary update rules,
// random initial hits, and normalized download links while strictly respecting locked_fields.
func (s *Service) UpsertItemWithRules(ctx context.Context, localCategoryID int64, item MacCMSItem, rules CollectRules) (created bool, skipped bool, err error) {
	year, _ := strconv.Atoi(strings.TrimSpace(item.VodYear))
	if shouldSkip, _ := rules.ShouldSkip(item, year); shouldSkip {
		return false, true, nil
	}
	rules.ApplyReplacements(&item)

	normTitle := NormalizeTitle(item.VodName)
	rating, _ := strconv.ParseFloat(strings.TrimSpace(item.VodScore), 64)
	doubanID := ""
	if item.VodDoubanID > 0 {
		doubanID = strconv.FormatInt(item.VodDoubanID, 10)
	}

	var video domain.Video
	var findErr error = gorm.ErrRecordNotFound
	// Douban ID takes priority over title+year matching (MacCMS advanced dedup best practice)
	if doubanID != "" {
		findErr = s.db.WithContext(ctx).Where("douban_id = ?", doubanID).First(&video).Error
	}
	if findErr == gorm.ErrRecordNotFound {
		findErr = s.db.WithContext(ctx).
			Where("normalized_title = ? AND release_year = ? AND category_id = ?", normTitle, year, localCategoryID).
			First(&video).Error
	}

	// Respect per-source MacCMS DataOpt policy: 1=add only (skip existing), 2=update only (skip new)
	if findErr == gorm.ErrRecordNotFound && rules.DataOpt == 2 {
		return false, true, nil
	}
	if findErr == nil && rules.DataOpt == 1 {
		return false, true, nil
	}

	posterURL := strings.TrimSpace(item.VodPic)
	shouldLocalizePoster := s.storage != nil && !rules.SkipPosterLocalize && posterURL != ""

	now := time.Now()
	if findErr == gorm.ErrRecordNotFound {
		created = true
		slug := fmt.Sprintf("v-%d-%s", now.UnixMilli(), normTitle)
		if len(slug) > 150 {
			slug = slug[:150]
		}
		initialStatus := rules.DefaultStatus
		if initialStatus != domain.VideoStatusDraft && initialStatus != domain.VideoStatusPublished {
			initialStatus = domain.VideoStatusPublished
		}
		video = domain.Video{
			CategoryID:      localCategoryID,
			Slug:            slug,
			Title:           strings.TrimSpace(item.VodName),
			NormalizedTitle: normTitle,
			Letter:          initialLetter(item.VodName),
			SubTitle:        strings.TrimSpace(item.VodSub),
			PosterURL:       posterURL,
			Synopsis:        strings.TrimSpace(item.VodContent),
			ReleaseYear:     int16(year),
			Region:          strings.TrimSpace(item.VodArea),
			Language:        strings.TrimSpace(item.VodLang),
			Directors:       splitCSV(item.VodDirector),
			Actors:          splitCSV(item.VodActor),
			Genres:          splitCSV(item.VodClass),
			Remarks:         strings.TrimSpace(item.VodRemarks),
			Rating:          rating,
			HitsTotal:       rules.RandomInitialHits(),
			DoubanID:        doubanID,
			Status:          initialStatus,
			PublishedAt:     now,
		}
		if err = s.db.WithContext(ctx).Create(&video).Error; err != nil {
			return false, false, err
		}
		if shouldLocalizePoster {
			s.enqueuePosterLocalize(video.ID, posterURL)
		}
	} else if findErr != nil {
		return false, false, findErr
	} else {
		// Update unlocked fields allowed by secondary update policy
		updates := map[string]any{"updated_at": now}
		if rules.AllowsUpdate("remarks") && !video.IsFieldLocked("remarks") && item.VodRemarks != "" {
			updates["remarks"] = strings.TrimSpace(item.VodRemarks)
		}
		if rules.AllowsUpdate("poster_url") && !video.IsFieldLocked("poster_url") && posterURL != "" {
			updates["poster_url"] = posterURL
		} else if !video.IsFieldLocked("poster_url") && posterURL != "" && video.PosterURL == "" {
			updates["poster_url"] = posterURL
		}
		if rules.AllowsUpdate("synopsis") && !video.IsFieldLocked("synopsis") && item.VodContent != "" {
			updates["synopsis"] = strings.TrimSpace(item.VodContent)
		} else if !video.IsFieldLocked("synopsis") && item.VodContent != "" && video.Synopsis == "" {
			updates["synopsis"] = strings.TrimSpace(item.VodContent)
		}
		if err = s.db.WithContext(ctx).Model(&video).Updates(updates).Error; err != nil {
			return false, false, err
		}
		if shouldLocalizePoster && (rules.AllowsUpdate("poster_url") || video.PosterURL == "") && !video.IsFieldLocked("poster_url") {
			s.enqueuePosterLocalize(video.ID, posterURL)
		}
	}

	if created || rules.AllowsUpdate("episodes") {
		lines := ParseMacCMSPlaylist(item.VodPlayFrom, item.VodPlayURL)
		for _, line := range lines {
			sampleURL := ""
			if len(line.Episodes) > 0 {
				sampleURL = line.Episodes[0].URL
			}
			var src domain.PlaySource
			if err := s.db.WithContext(ctx).Where("code = ?", line.SourceCode).First(&src).Error; err == gorm.ErrRecordNotFound {
				inferredType := inferSourceType(line.SourceCode, sampleURL)
				parserMode := "direct_hls"
				sortOrder := 10
				if inferredType == domain.SourceTypeParserIframe {
					parserMode = "iframe"
					sortOrder = 50
				}
				src = domain.PlaySource{
					Code:         line.SourceCode,
					Name:         domain.FriendlyPlaySourceName(line.SourceCode, inferredType),
					SourceType:   inferredType,
					ParserConfig: domain.JSONMap{"mode": parserMode},
					SortOrder:    sortOrder,
					IsEnabled:    true,
				}
				if err := s.db.WithContext(ctx).Create(&src).Error; err != nil {
					return created, false, err
				}
			} else if err != nil {
				return created, false, err
			}

			for _, ep := range line.Episodes {
				var existing domain.VideoEpisode
				epErr := s.db.WithContext(ctx).
					Where("video_id = ? AND source_id = ? AND episode_no = ?", video.ID, src.ID, ep.EpisodeNo).
					First(&existing).Error
				if epErr == gorm.ErrRecordNotFound {
					record := domain.VideoEpisode{
						VideoID:   video.ID,
						SourceID:  src.ID,
						EpisodeNo: ep.EpisodeNo,
						Title:     ep.Title,
						PlayURL:   ep.URL,
						SortOrder: ep.EpisodeNo,
						RawHash:   ep.RawHash,
					}
					if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
						return created, false, err
					}
				} else if epErr == nil && existing.RawHash != ep.RawHash {
					_ = s.db.WithContext(ctx).Model(&existing).Updates(map[string]any{
						"title":    ep.Title,
						"play_url": ep.URL,
						"raw_hash": ep.RawHash,
					}).Error
				}
			}
		}
	}

	if rules.SyncDownloads && (created || rules.AllowsUpdate("downloads")) && strings.TrimSpace(item.VodDownURL) != "" {
		dls := ParseMacCMSDownloads(item.VodDownFrom, item.VodDownURL)
		if len(dls) > 0 {
			for i := range dls {
				dls[i].VideoID = video.ID
				var exist domain.VideoDownload
				if err := s.db.WithContext(ctx).
					Where("video_id = ? AND download_url = ?", video.ID, dls[i].DownloadURL).
					First(&exist).Error; err == gorm.ErrRecordNotFound {
					_ = s.db.WithContext(ctx).Create(&dls[i]).Error
				}
			}
		}
	}

	return created, false, nil
}

func splitCSV(raw string) domain.StringSlice {
	if strings.TrimSpace(raw) == "" {
		return domain.StringSlice{}
	}
	replacer := strings.NewReplacer("，", ",", "/", ",", " ", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	out := make(domain.StringSlice, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func inferSourceType(sourceCode, sampleURL string) string {
	lowURL := strings.ToLower(strings.TrimSpace(sampleURL))
	if qIdx := strings.IndexAny(lowURL, "?#"); qIdx >= 0 {
		lowURL = lowURL[:qIdx]
	}
	if strings.HasSuffix(lowURL, ".m3u8") ||
		strings.Contains(lowURL, ".m3u8") ||
		strings.HasSuffix(lowURL, ".mp4") ||
		strings.HasSuffix(lowURL, ".webm") ||
		strings.HasSuffix(lowURL, ".flv") ||
		strings.HasSuffix(lowURL, ".mkv") {
		return domain.SourceTypeExternalM3U8
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(sourceCode)), "m3u8") {
		return domain.SourceTypeExternalM3U8
	}
	// Non-stream URLs (e.g. /share/..., /s/..., web player pages) must play in iframe mode
	return domain.SourceTypeParserIframe
}

func initialLetter(title string) string {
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
