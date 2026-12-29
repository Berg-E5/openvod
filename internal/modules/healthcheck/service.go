package healthcheck

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/plugin"
	"gorm.io/gorm"
)

type Service struct {
	db         *gorm.DB
	plugins    *plugin.Manager
	httpClient *http.Client
}

func NewService(db *gorm.DB, plugins *plugin.Manager) *Service {
	return &Service{
		db:         db,
		plugins:    plugins,
		httpClient: security.NewSSRFSafeHTTPClient(6 * time.Second),
	}
}

type SourceHealth struct {
	SourceID     int64   `json:"source_id"`
	SourceCode   string  `json:"source_code"`
	Checked      int     `json:"checked"`
	Alive        int     `json:"alive"`
	Dead         int     `json:"dead"`
	HealthRate   float64 `json:"health_rate"`
	AvgLatencyMS int     `json:"avg_latency_ms"`
}

type RunReport struct {
	CheckedTotal int                      `json:"checked_total"`
	AliveTotal   int                      `json:"alive_total"`
	DeadTotal    int                      `json:"dead_total"`
	Sources      []SourceHealth           `json:"sources"`
	DeadLinks    []domain.LinkHealthCheck `json:"dead_links"`
}

// RunProbe concurrently checks external M3U8 episode links, persists logs, and triggers health.dead_link plugin alerts.
func (s *Service) RunProbe(ctx context.Context, limit int) (*RunReport, error) {
	if limit <= 0 || limit > 200 {
		limit = 40
	}

	var episodes []domain.VideoEpisode
	if err := s.db.WithContext(ctx).
		Preload("Source").
		Where("play_url LIKE 'http%'").
		Order("updated_at DESC").
		Limit(limit).
		Find(&episodes).Error; err != nil {
		return nil, err
	}

	results := make([]domain.LinkHealthCheck, len(episodes))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup

	for i, ep := range episodes {
		wg.Add(1)
		go func(idx int, episode domain.VideoEpisode) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			srcCode := ""
			if episode.Source != nil {
				srcCode = episode.Source.Code
			}
			results[idx] = s.probeOne(ctx, episode.SourceID, srcCode, episode.ID, episode.PlayURL)
		}(i, ep)
	}
	wg.Wait()

	if len(results) > 0 {
		_ = s.db.WithContext(ctx).Create(&results).Error
	}

	report := &RunReport{CheckedTotal: len(results)}
	bySrc := map[int64]*SourceHealth{}
	latSum := map[int64]int{}

	for _, r := range results {
		sh, ok := bySrc[r.SourceID]
		if !ok {
			sh = &SourceHealth{SourceID: r.SourceID, SourceCode: r.SourceCode}
			bySrc[r.SourceID] = sh
		}
		sh.Checked++
		latSum[r.SourceID] += r.LatencyMS
		if r.IsAlive {
			sh.Alive++
			report.AliveTotal++
		} else {
			sh.Dead++
			report.DeadTotal++
			report.DeadLinks = append(report.DeadLinks, r)
		}
	}

	for sid, sh := range bySrc {
		if sh.Checked > 0 {
			sh.HealthRate = float64(sh.Alive) * 100 / float64(sh.Checked)
			sh.AvgLatencyMS = latSum[sid] / sh.Checked
		}
		report.Sources = append(report.Sources, *sh)
	}

	if report.DeadTotal > 0 && s.plugins != nil {
		_, _ = s.plugins.RunHook(ctx, "health.dead_link", map[string]any{
			"checked_total": report.CheckedTotal,
			"dead_total":    report.DeadTotal,
			"alive_total":   report.AliveTotal,
			"message":       fmt.Sprintf("OpenVOD 死链巡检告警：本次检测 %d 条播放源，发现 %d 条失效链接", report.CheckedTotal, report.DeadTotal),
		})
	}
	return report, nil
}

func (s *Service) probeOne(ctx context.Context, sourceID int64, sourceCode string, epID int64, rawURL string) domain.LinkHealthCheck {
	rec := domain.LinkHealthCheck{
		SourceID:   sourceID,
		SourceCode: sourceCode,
		EpisodeID:  epID,
		PlayURL:    rawURL,
		CheckedAt:  time.Now(),
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		rec.ErrorMsg = err.Error()
		return rec
	}
	req.Header.Set("User-Agent", "OpenVOD-HealthChecker/1.1")
	req.Header.Set("Range", "bytes=0-1023")

	resp, err := s.httpClient.Do(req)
	rec.LatencyMS = int(time.Since(start).Milliseconds())
	if err != nil {
		rec.ErrorMsg = err.Error()
		return rec
	}
	defer resp.Body.Close()

	rec.HTTPStatus = resp.StatusCode
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		preview, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		if strings.Contains(strings.ToLower(rawURL), ".m3u8") && !strings.Contains(string(preview), "#EXTM3U") {
			rec.ErrorMsg = "response missing #EXTM3U header"
			return rec
		}
		rec.IsAlive = true
		return rec
	}
	rec.ErrorMsg = fmt.Sprintf("http status %d", resp.StatusCode)
	return rec
}

func (s *Service) RecentLogs(ctx context.Context, limit int) ([]domain.LinkHealthCheck, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var items []domain.LinkHealthCheck
	err := s.db.WithContext(ctx).Order("checked_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}
