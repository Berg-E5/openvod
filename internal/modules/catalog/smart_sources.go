package catalog

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"gorm.io/gorm"
)

// SmartOptimizePlaySourcesRequest configures one-click play-line self-healing & optimization.
type SmartOptimizePlaySourcesRequest struct {
	AutoRename      *bool `json:"auto_rename"`
	AutoProbe       *bool `json:"auto_probe"`
	AutoSort        *bool `json:"auto_sort"`
	AutoDisableDead *bool `json:"auto_disable_dead"`
}

type SmartOptimizeItemResult struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	OldName       string `json:"old_name"`
	NewName       string `json:"new_name"`
	Renamed       bool   `json:"renamed"`
	OldSourceType string `json:"old_source_type"`
	SourceType    string `json:"source_type"`
	TypeFixed     bool   `json:"type_fixed"`
	EpisodeCount  int64  `json:"episode_count"`
	SampleURL     string `json:"sample_url,omitempty"`
	HealthStatus  string `json:"health_status"` // healthy | degraded | dead | empty | untested
	LatencyMS     int    `json:"latency_ms"`
	HTTPStatus    int    `json:"http_status"`
	ErrorMsg      string `json:"error_msg,omitempty"`
	SortOrder     int    `json:"sort_order"`
	IsEnabled     bool   `json:"is_enabled"`
}

type SmartOptimizeReport struct {
	Total     int                       `json:"total"`
	Renamed   int                       `json:"renamed"`
	TypeFixed int                       `json:"type_fixed"`
	Healthy   int                       `json:"healthy"`
	Degraded  int                       `json:"degraded"`
	Dead      int                       `json:"dead"`
	Empty     int                       `json:"empty"`
	Disabled  int                       `json:"disabled"`
	Items     []SmartOptimizeItemResult `json:"items"`
}

// SetProbeHTTPClient overrides the HTTP client used for probing play lines (primarily for unit tests).
func (s *Service) SetProbeHTTPClient(client *http.Client) {
	s.probeClient = client
}

func (s *Service) getProbeClient() *http.Client {
	if s.probeClient != nil {
		return s.probeClient
	}
	return security.NewSSRFSafeHTTPClient(6 * time.Second)
}

func boolOrDefault(ptr *bool, def bool) bool {
	if ptr == nil {
		return def
	}
	return *ptr
}

// SmartOptimizePlaySources probes all play sources concurrently, fixes mismatched source_type,
// beautifies raw collector codes into friendly Chinese display names, records health/latency
// metrics into parser_config, and ranks the fastest healthy HLS lines first.
func (s *Service) SmartOptimizePlaySources(ctx context.Context, req SmartOptimizePlaySourcesRequest) (*SmartOptimizeReport, error) {
	autoRename := boolOrDefault(req.AutoRename, true)
	autoProbe := boolOrDefault(req.AutoProbe, true)
	autoSort := boolOrDefault(req.AutoSort, true)
	autoDisableDead := boolOrDefault(req.AutoDisableDead, false)

	var sources []domain.PlaySource
	if err := s.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&sources).Error; err != nil {
		return nil, err
	}

	type epCountRow struct {
		SourceID int64
		Cnt      int64
	}
	var countRows []epCountRow
	_ = s.db.WithContext(ctx).Model(&domain.VideoEpisode{}).
		Select("source_id, COUNT(*) AS cnt").
		Group("source_id").
		Scan(&countRows).Error
	countMap := make(map[int64]int64, len(countRows))
	for _, r := range countRows {
		countMap[r.SourceID] = r.Cnt
	}

	type workItem struct {
		idx       int
		src       domain.PlaySource
		epCount   int64
		sampleURL string
		hasAsset  bool
		res       SmartOptimizeItemResult
	}

	items := make([]workItem, len(sources))
	for i, src := range sources {
		var sampleEp domain.VideoEpisode
		sampleURL := ""
		hasAsset := false
		if countMap[src.ID] > 0 {
			if err := s.db.WithContext(ctx).
				Where("source_id = ?", src.ID).
				Order("id DESC").
				First(&sampleEp).Error; err == nil {
				sampleURL = strings.TrimSpace(sampleEp.PlayURL)
				hasAsset = sampleEp.AssetID != nil && *sampleEp.AssetID > 0
			}
		}
		items[i] = workItem{
			idx:       i,
			src:       src,
			epCount:   countMap[src.ID],
			sampleURL: sampleURL,
			hasAsset:  hasAsset,
			res: SmartOptimizeItemResult{
				ID:            src.ID,
				Code:          src.Code,
				OldName:       src.Name,
				NewName:       src.Name,
				OldSourceType: src.SourceType,
				SourceType:    src.SourceType,
				EpisodeCount:  countMap[src.ID],
				SampleURL:     sampleURL,
				HealthStatus:  "untested",
				SortOrder:     src.SortOrder,
				IsEnabled:     src.IsEnabled,
			},
		}
	}

	// Step 1: Infer/fix source_type & rename raw names before probing
	for i := range items {
		w := &items[i]
		src := &w.src
		if src.ParserConfig == nil {
			src.ParserConfig = domain.JSONMap{}
		}
		primaryParser, _ := src.ParserConfig["primary_parser"].(string)
		primaryParser = strings.TrimSpace(primaryParser)

		if w.sampleURL != "" && src.SourceType != domain.SourceTypeHostedHLS {
			inferred := inferTypeFromSample(src.Code, w.sampleURL, primaryParser)
			if inferred != "" && inferred != src.SourceType {
				src.SourceType = inferred
				w.res.SourceType = inferred
				w.res.TypeFixed = true
				if inferred == domain.SourceTypeParserIframe {
					src.ParserConfig["mode"] = "iframe"
				} else if inferred == domain.SourceTypeExternalM3U8 {
					src.ParserConfig["mode"] = "direct_hls"
				}
			}
		}

		if autoRename && domain.IsRawPlaySourceName(src.Name, src.Code) {
			friendly := domain.FriendlyPlaySourceName(src.Code, src.SourceType)
			if friendly != "" && friendly != src.Name {
				src.Name = friendly
				w.res.NewName = friendly
				w.res.Renamed = true
			}
		}
	}

	// Step 2: Concurrently probe sample episode URLs (bounded concurrency = 6)
	client := s.getProbeClient()
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	nowRFC := time.Now().Format(time.RFC3339)

	for i := range items {
		w := &items[i]
		if w.epCount == 0 && w.src.SourceType != domain.SourceTypeHostedHLS {
			w.res.HealthStatus = "empty"
			continue
		}
		if w.src.SourceType == domain.SourceTypeHostedHLS || w.hasAsset || strings.HasPrefix(w.sampleURL, "/media/") {
			w.res.HealthStatus = "healthy"
			w.res.LatencyMS = 1
			w.res.HTTPStatus = 200
			continue
		}
		if !autoProbe || w.sampleURL == "" {
			w.res.HealthStatus = "untested"
			continue
		}
		wg.Add(1)
		go func(item *workItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			primaryParser, _ := item.src.ParserConfig["primary_parser"].(string)
			probeURL := item.sampleURL
			expectHLS := item.src.SourceType == domain.SourceTypeExternalM3U8 && strings.TrimSpace(primaryParser) == "" && strings.Contains(strings.ToLower(probeURL), ".m3u8")
			if strings.TrimSpace(primaryParser) != "" {
				probeURL = strings.TrimSpace(primaryParser) + item.sampleURL
				expectHLS = false
			}
			status, httpCode, latencyMS, errMsg := probePlayURL(ctx, client, probeURL, expectHLS)
			item.res.HealthStatus = status
			item.res.HTTPStatus = httpCode
			item.res.LatencyMS = latencyMS
			item.res.ErrorMsg = errMsg
		}(w)
	}
	wg.Wait()

	// Step 3: Compute smart priority sorting
	if autoSort {
		sort.SliceStable(items, func(i, j int) bool {
			ti := smartRankTier(items[i].src.SourceType, items[i].res.HealthStatus)
			tj := smartRankTier(items[j].src.SourceType, items[j].res.HealthStatus)
			if ti != tj {
				return ti < tj
			}
			// Within healthy/degraded tiers, sort by latency ASC, then episode count DESC
			if ti <= 3 {
				li, lj := items[i].res.LatencyMS, items[j].res.LatencyMS
				if li > 0 && lj > 0 && li != lj {
					return li < lj
				}
			}
			if items[i].epCount != items[j].epCount {
				return items[i].epCount > items[j].epCount
			}
			return items[i].src.ID < items[j].src.ID
		})
	}

	report := &SmartOptimizeReport{
		Total: len(items),
		Items: make([]SmartOptimizeItemResult, 0, len(items)),
	}

	// Step 4: Persist updates inside a single clean transaction
	activeRank := 1
	deadRank := 900
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for i := range items {
			w := &items[i]
			src := &w.src
			if src.ParserConfig == nil {
				src.ParserConfig = domain.JSONMap{}
			}
			src.ParserConfig["health_status"] = w.res.HealthStatus
			src.ParserConfig["last_latency_ms"] = w.res.LatencyMS
			src.ParserConfig["last_http_status"] = w.res.HTTPStatus
			src.ParserConfig["last_checked_at"] = nowRFC
			src.ParserConfig["last_error"] = w.res.ErrorMsg
			src.ParserConfig["episode_count"] = w.epCount

			if autoSort {
				if w.res.HealthStatus == "dead" {
					src.SortOrder = deadRank
					deadRank++
				} else {
					src.SortOrder = activeRank
					activeRank++
				}
				w.res.SortOrder = src.SortOrder
			}

			if autoDisableDead && w.res.HealthStatus == "dead" && src.IsEnabled {
				src.IsEnabled = false
				w.res.IsEnabled = false
				report.Disabled++
			}

			if err := tx.Save(src).Error; err != nil {
				return err
			}

			if w.res.Renamed {
				report.Renamed++
			}
			if w.res.TypeFixed {
				report.TypeFixed++
			}
			switch w.res.HealthStatus {
			case "healthy":
				report.Healthy++
			case "degraded":
				report.Degraded++
			case "dead":
				report.Dead++
			case "empty":
				report.Empty++
			}
			report.Items = append(report.Items, w.res)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return report, nil
}

func inferTypeFromSample(code, sampleURL, primaryParser string) string {
	low := strings.ToLower(strings.TrimSpace(sampleURL))
	if low == "" {
		return ""
	}
	if qIdx := strings.IndexAny(low, "?#"); qIdx >= 0 {
		low = low[:qIdx]
	}
	isStream := strings.HasSuffix(low, ".m3u8") || strings.Contains(low, ".m3u8") ||
		strings.HasSuffix(low, ".mp4") || strings.HasSuffix(low, ".webm") ||
		strings.HasSuffix(low, ".flv") || strings.HasSuffix(low, ".mkv")
	if isStream && primaryParser == "" {
		return domain.SourceTypeExternalM3U8
	}
	if strings.Contains(low, "/share/") || strings.Contains(low, "/s/") || !isStream {
		if !strings.Contains(strings.ToLower(code), "m3u8") || strings.Contains(low, "/share/") || strings.Contains(low, "/s/") {
			return domain.SourceTypeParserIframe
		}
	}
	return ""
}

func smartRankTier(sourceType, healthStatus string) int {
	if healthStatus == "dead" {
		return 5
	}
	if healthStatus == "empty" || healthStatus == "untested" {
		if sourceType == domain.SourceTypeHostedHLS {
			return 0
		}
		return 4
	}
	if healthStatus == "degraded" {
		return 3
	}
	// healthy
	switch sourceType {
	case domain.SourceTypeHostedHLS:
		return 0
	case domain.SourceTypeExternalM3U8:
		return 1
	default:
		return 2
	}
}

func probePlayURL(ctx context.Context, client *http.Client, targetURL string, expectHLS bool) (status string, httpCode int, latencyMS int, errMsg string) {
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "dead", 0, 0, "无效的播放地址"
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	req.Header.Set("Accept", "*/*")

	start := time.Now()
	resp, err := client.Do(req)
	latencyMS = int(time.Since(start).Milliseconds())
	if latencyMS <= 0 {
		latencyMS = 1
	}
	if err != nil {
		return "dead", 0, latencyMS, err.Error()
	}
	defer resp.Body.Close()
	httpCode = resp.StatusCode

	snippetBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	snippet := string(snippetBytes)

	if httpCode < 200 || httpCode >= 400 {
		return "dead", httpCode, latencyMS, fmt.Sprintf("HTTP %d", httpCode)
	}
	if expectHLS {
		if !strings.Contains(strings.ToUpper(snippet), "#EXTM3U") {
			return "degraded", httpCode, latencyMS, "响应内容不是标准 M3U8 索引"
		}
	}
	if latencyMS > 4000 {
		return "degraded", httpCode, latencyMS, fmt.Sprintf("线路响应较慢 (%dms)", latencyMS)
	}
	return "healthy", httpCode, latencyMS, ""
}

// --- Smart Dashboard Diagnostics ---

type DashboardOnboarding struct {
	HasSiteBrand        bool   `json:"has_site_brand"`
	HasCollectSources   bool   `json:"has_collect_sources"`
	HasVideos           bool   `json:"has_videos"`
	HasOptimizedSources bool   `json:"has_optimized_sources"`
	ActiveThemeID       string `json:"active_theme_id"`
	SiteName            string `json:"site_name"`
}

type DashboardDiagSummary struct {
	RawPlaySources         int64 `json:"raw_play_sources"`
	DeadPlaySources        int64 `json:"dead_play_sources"`
	UnprobedPlaySources    int64 `json:"unprobed_play_sources"`
	UnmappedCollectSources int64 `json:"unmapped_collect_sources"`
	NoEpisodesVideos       int64 `json:"no_episodes_videos"`
	EmptyPosterVideos      int64 `json:"empty_poster_videos"`
	OpenReports            int64 `json:"open_reports"`
	OpenRequests           int64 `json:"open_requests"`
}

type DashboardAlert struct {
	ID          string `json:"id"`
	Severity    string `json:"severity"` // warning | info
	Title       string `json:"title"`
	Detail      string `json:"detail"`
	ActionLabel string `json:"action_label"`
	ActionType  string `json:"action_type"` // smart_optimize | navigate
	TargetTab   string `json:"target_tab"`
}

type DashboardDiagnostics struct {
	Onboarding DashboardOnboarding  `json:"onboarding"`
	Summary    DashboardDiagSummary `json:"summary"`
	Alerts     []DashboardAlert     `json:"alerts"`
}

func (s *Service) BuildDashboardDiagnostics(ctx context.Context, siteName, activeThemeID string) *DashboardDiagnostics {
	diag := &DashboardDiagnostics{
		Onboarding: DashboardOnboarding{
			SiteName:      siteName,
			ActiveThemeID: activeThemeID,
			HasSiteBrand:  strings.TrimSpace(siteName) != "" && !strings.EqualFold(strings.TrimSpace(siteName), "OpenVOD"),
		},
		Alerts: make([]DashboardAlert, 0, 6),
	}

	var videoCount, collectCount int64
	_ = s.db.WithContext(ctx).Model(&domain.Video{}).Count(&videoCount).Error
	_ = s.db.WithContext(ctx).Model(&domain.CollectSource{}).Count(&collectCount).Error
	diag.Onboarding.HasVideos = videoCount > 0
	diag.Onboarding.HasCollectSources = collectCount > 0

	// 1. Inspect PlaySources for raw codes, unprobed sources, or dead sources
	var playSources []domain.PlaySource
	_ = s.db.WithContext(ctx).Find(&playSources).Error
	var rawSamples []string
	var deadSamples []string
	var checkedCount int64
	for _, src := range playSources {
		if domain.IsRawPlaySourceName(src.Name, src.Code) {
			diag.Summary.RawPlaySources++
			if len(rawSamples) < 3 {
				rawSamples = append(rawSamples, src.Name)
			}
		}
		hs, _ := src.ParserConfig["health_status"].(string)
		if hs == "" || hs == "untested" {
			diag.Summary.UnprobedPlaySources++
		} else {
			checkedCount++
			if hs == "dead" && src.IsEnabled {
				diag.Summary.DeadPlaySources++
				if len(deadSamples) < 3 {
					deadSamples = append(deadSamples, src.Name)
				}
			}
		}
	}
	diag.Onboarding.HasOptimizedSources = len(playSources) > 0 && diag.Summary.RawPlaySources == 0 && checkedCount > 0

	// 2. Inspect CollectSources with 0 category mappings
	if collectCount > 0 {
		var collectSources []domain.CollectSource
		_ = s.db.WithContext(ctx).Find(&collectSources).Error
		for _, cs := range collectSources {
			var mapCnt int64
			_ = s.db.WithContext(ctx).Model(&domain.CollectMapping{}).Where("collect_source_id = ?", cs.ID).Count(&mapCnt).Error
			if mapCnt == 0 {
				diag.Summary.UnmappedCollectSources++
			}
		}
	}

	// 3. Videos without episodes / missing posters
	_ = s.db.WithContext(ctx).Model(&domain.Video{}).
		Where("NOT EXISTS (SELECT 1 FROM video_episodes ve WHERE ve.video_id = videos.id)").
		Count(&diag.Summary.NoEpisodesVideos).Error
	_ = s.db.WithContext(ctx).Model(&domain.Video{}).
		Where("TRIM(COALESCE(poster_url, '')) = ''").
		Count(&diag.Summary.EmptyPosterVideos).Error

	// 4. Open viewer reports & movie requests
	_ = s.db.WithContext(ctx).Model(&domain.VideoReport{}).Where("status = ?", "open").Count(&diag.Summary.OpenReports).Error
	_ = s.db.WithContext(ctx).Model(&domain.Guestbook{}).Where("status = ?", "open").Count(&diag.Summary.OpenRequests).Error

	// Compose prioritized actionable alerts
	if diag.Summary.RawPlaySources > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "raw_play_sources",
			Severity:    "warning",
			Title:       fmt.Sprintf("发现 %d 条播放线路仍显示原始采集代号", diag.Summary.RawPlaySources),
			Detail:      fmt.Sprintf("例如 %s 对观众不够直观，可一键自动美化为中文线路名并按实测延迟优选排序。", strings.Join(rawSamples, "、")),
			ActionLabel: "一键美化并测速优选",
			ActionType:  "smart_optimize",
			TargetTab:   "sources",
		})
	} else if diag.Summary.UnprobedPlaySources > 0 && len(playSources) > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "unprobed_play_sources",
			Severity:    "info",
			Title:       fmt.Sprintf("有 %d 条播放线路尚未测速巡检", diag.Summary.UnprobedPlaySources),
			Detail:      "运行智能测速优选可自动将最快的 HLS 直连线路置顶，并将慢速或失效线路自动降权。",
			ActionLabel: "立即测速优选",
			ActionType:  "smart_optimize",
			TargetTab:   "sources",
		})
	}

	if diag.Summary.DeadPlaySources > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "dead_play_sources",
			Severity:    "warning",
			Title:       fmt.Sprintf("检测到 %d 条启用的播放线路已失效", diag.Summary.DeadPlaySources),
			Detail:      fmt.Sprintf("线路 %s 最近一次巡检失败，建议前往播放线路管理停用或重新测速。", strings.Join(deadSamples, "、")),
			ActionLabel: "管理播放线路",
			ActionType:  "navigate",
			TargetTab:   "sources",
		})
	}

	if diag.Summary.UnmappedCollectSources > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "unmapped_collect_sources",
			Severity:    "warning",
			Title:       fmt.Sprintf("%d 个采集资源站尚未绑定分类映射", diag.Summary.UnmappedCollectSources),
			Detail:      "未绑定分类的采集站执行一键采集时会跳过影片，请前往采集中心点击“绑定分类”。",
			ActionLabel: "去绑定分类",
			ActionType:  "navigate",
			TargetTab:   "collector",
		})
	}

	if diag.Summary.NoEpisodesVideos > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "no_episodes_videos",
			Severity:    "info",
			Title:       fmt.Sprintf("有 %d 部影片当前无任何播放地址", diag.Summary.NoEpisodesVideos),
			Detail:      "可在影片库中按“无播放地址”快速筛选并批量下架或补采。",
			ActionLabel: "前往影片库清理",
			ActionType:  "navigate",
			TargetTab:   "videos",
		})
	}

	if diag.Summary.OpenReports > 0 || diag.Summary.OpenRequests > 0 {
		diag.Alerts = append(diag.Alerts, DashboardAlert{
			ID:          "open_feedback",
			Severity:    "warning",
			Title:       fmt.Sprintf("待处理观众反馈：%d 条报错 / %d 条求片留言", diag.Summary.OpenReports, diag.Summary.OpenRequests),
			Detail:      "及时处理失效报错和求片能显著提升站点留存与复访率。",
			ActionLabel: "立即处理反馈",
			ActionType:  "navigate",
			TargetTab:   "feedback",
		})
	}

	return diag
}
