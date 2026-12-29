package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/plugin"
	"gorm.io/gorm"
)

type RemoteCategory struct {
	TypeID   string `json:"type_id"`
	TypeName string `json:"type_name"`
}

type rawMacCMSListResp struct {
	Code  int `json:"code"`
	Class []struct {
		TypeID   any    `json:"type_id"`
		TypeName string `json:"type_name"`
	} `json:"class"`
}

type Runner struct {
	svc        *Service
	db         *gorm.DB
	plugins    *plugin.Manager
	logger     *slog.Logger
	mu         sync.Mutex
	activeJobs map[int64]context.CancelFunc // logID -> cancel
}

func NewRunner(svc *Service, db *gorm.DB, plugins *plugin.Manager, logger *slog.Logger) *Runner {
	if logger == nil {
		logger = slog.Default()
	}
	return &Runner{
		svc:        svc,
		db:         db,
		plugins:    plugins,
		logger:     logger,
		activeJobs: make(map[int64]context.CancelFunc),
	}
}

// SetHTTPClient overrides the underlying HTTP client (used in integration tests with httptest).
func (s *Service) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.httpClient = c
	}
}

// FetchRemoteCategories fetches ?ac=list from a MacCMS resource API to list remote categories for mapping.
func (s *Service) FetchRemoteCategories(ctx context.Context, apiURL string) ([]RemoteCategory, error) {
	return s.FetchRemoteCategoriesWithParam(ctx, apiURL, "")
}

func (s *Service) FetchRemoteCategoriesWithParam(ctx context.Context, apiURL, attachParam string) ([]RemoteCategory, error) {
	u, err := url.Parse(apiURL)
	if err != nil {
		return nil, fmt.Errorf("invalid api_url: %w", err)
	}
	q := u.Query()
	q.Set("ac", "list")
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

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OpenVOD-Collector/1.0")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("upstream returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(strings.TrimSpace(string(body)), "<") {
		return ParseMacCMSXMLCategories(body)
	}
	var parsed rawMacCMSListResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode maccms list json: %w", err)
	}

	out := make([]RemoteCategory, 0, len(parsed.Class))
	for _, c := range parsed.Class {
		tid := stringifyID(c.TypeID)
		if tid == "" {
			continue
		}
		out = append(out, RemoteCategory{
			TypeID:   tid,
			TypeName: strings.TrimSpace(c.TypeName),
		})
	}
	return out, nil
}

func (r *Runner) GetMappings(ctx context.Context, sourceID int64) ([]domain.CollectMapping, error) {
	var items []domain.CollectMapping
	err := r.db.WithContext(ctx).Where("collect_source_id = ?", sourceID).Find(&items).Error
	return items, err
}

type MappingInput struct {
	RemoteTypeID    string `json:"remote_type_id"`
	RemoteTypeName  string `json:"remote_type_name"`
	LocalCategoryID int64  `json:"local_category_id"`
}

func (r *Runner) SaveMappings(ctx context.Context, sourceID int64, items []MappingInput) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("collect_source_id = ?", sourceID).Delete(&domain.CollectMapping{}).Error; err != nil {
			return err
		}
		for _, item := range items {
			if strings.TrimSpace(item.RemoteTypeID) == "" || item.LocalCategoryID <= 0 {
				continue
			}
			rec := domain.CollectMapping{
				CollectSourceID: sourceID,
				RemoteTypeID:    strings.TrimSpace(item.RemoteTypeID),
				RemoteTypeName:  strings.TrimSpace(item.RemoteTypeName),
				LocalCategoryID: item.LocalCategoryID,
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Runner) ListLogs(ctx context.Context, sourceID int64, limit int) ([]domain.CollectLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	tx := r.db.WithContext(ctx).Model(&domain.CollectLog{})
	if sourceID > 0 {
		tx = tx.Where("collect_source_id = ?", sourceID)
	}
	var logs []domain.CollectLog
	err := tx.Order("started_at DESC, id DESC").Limit(limit).Find(&logs).Error
	return logs, err
}

// StartAsync launches a background collection job starting from page 1.
func (r *Runner) StartAsync(ctx context.Context, sourceID int64, hoursWindow int, triggerType string) (*domain.CollectLog, error) {
	return r.StartAsyncWithPage(ctx, sourceID, hoursWindow, 1, triggerType)
}

// StartAsyncWithPage launches a background collection job with optional checkpoint resume (startPage >= 1).
func (r *Runner) StartAsyncWithPage(ctx context.Context, sourceID int64, hoursWindow, startPage int, triggerType string) (*domain.CollectLog, error) {
	if startPage <= 0 {
		startPage = 1
	}
	var src domain.CollectSource
	if err := r.db.WithContext(ctx).First(&src, sourceID).Error; err != nil {
		return nil, fmt.Errorf("collect source not found: %w", err)
	}
	if triggerType == "" {
		triggerType = "manual"
	}

	logRec := domain.CollectLog{
		CollectSourceID: src.ID,
		TriggerType:     triggerType,
		HoursWindow:     hoursWindow,
		CurrentPage:     startPage - 1,
		Status:          "running",
		StartedAt:       time.Now(),
	}
	if err := r.db.WithContext(ctx).Create(&logRec).Error; err != nil {
		return nil, err
	}

	jobCtx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.activeJobs[logRec.ID] = cancel
	r.mu.Unlock()

	go r.executeJob(jobCtx, src, logRec.ID, hoursWindow, startPage)
	return &logRec, nil
}

func (r *Runner) CancelJob(logID int64) bool {
	r.mu.Lock()
	cancel, ok := r.activeJobs[logID]
	r.mu.Unlock()
	if ok {
		cancel()
		return true
	}
	return false
}

// RunSync executes a collect job synchronously (useful for tests or CLI runs).
func (r *Runner) RunSync(ctx context.Context, sourceID int64, hoursWindow int) (*domain.CollectLog, error) {
	var src domain.CollectSource
	if err := r.db.WithContext(ctx).First(&src, sourceID).Error; err != nil {
		return nil, err
	}
	logRec := domain.CollectLog{
		CollectSourceID: src.ID,
		TriggerType:     "manual",
		HoursWindow:     hoursWindow,
		Status:          "running",
		StartedAt:       time.Now(),
	}
	if err := r.db.WithContext(ctx).Create(&logRec).Error; err != nil {
		return nil, err
	}
	r.executeJob(ctx, src, logRec.ID, hoursWindow, 1)
	var finalLog domain.CollectLog
	_ = r.db.WithContext(ctx).First(&finalLog, logRec.ID).Error
	return &finalLog, nil
}

func (r *Runner) executeJob(ctx context.Context, src domain.CollectSource, logID int64, hoursWindow, startPage int) {
	defer func() {
		r.mu.Lock()
		delete(r.activeJobs, logID)
		r.mu.Unlock()
	}()

	if startPage <= 0 {
		startPage = 1
	}
	rules := r.svc.LoadGlobalRules(ctx)
	attachParam := policyString(src.SyncPolicy, "attach_param")
	filterFrom := policyString(src.SyncPolicy, "filter_from")
	filterYears := parseAllowedYears(policyString(src.SyncPolicy, "filter_year"))
	rules.DataOpt = policyInt(src.SyncPolicy, "data_opt")
	if strings.EqualFold(policyString(src.SyncPolicy, "sync_pic_opt"), "disable") {
		rules.SkipPosterLocalize = true
	}

	mappings, _ := r.GetMappings(ctx, src.ID)
	catMap := make(map[string]int64, len(mappings))
	for _, m := range mappings {
		catMap[m.RemoteTypeID] = m.LocalCategoryID
	}

	qps := src.RateLimitQPS
	if qps <= 0 {
		qps = 5
	}
	interval := time.Second / time.Duration(qps)

	var createdCnt, updatedCnt, skippedCnt, failedCnt int
	var totalPages, currentPage int
	var errSummary string
	finalStatus := "completed"

	for page := startPage; ; page++ {
		if ctx.Err() != nil {
			finalStatus = "cancelled"
			errSummary = "job cancelled by user"
			break
		}
		if page > startPage {
			select {
			case <-ctx.Done():
				finalStatus = "cancelled"
				errSummary = "job cancelled by user"
			case <-time.After(interval):
			}
			if finalStatus == "cancelled" {
				break
			}
		}

		resp, err := r.svc.FetchPageWithParam(ctx, src.APIURL, attachParam, page, hoursWindow)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				finalStatus = "cancelled"
			} else {
				finalStatus = "failed"
			}
			errSummary = err.Error()
			break
		}

		currentPage = page
		if resp.PageCount > 0 {
			totalPages = resp.PageCount
		} else if totalPages == 0 {
			totalPages = 1
		}

		for _, item := range resp.List {
			remoteTID := strconv.FormatInt(item.TypeID, 10)
			localCatID, mapped := catMap[remoteTID]
			if !mapped {
				skippedCnt++
				continue
			}

			// MacCMS per-source filter_year allowlist (e.g. "2024,2025,2026")
			if len(filterYears) > 0 && !filterYears[strings.TrimSpace(item.VodYear)] {
				skippedCnt++
				continue
			}

			// MacCMS per-source filter_from player code allowlist
			if filterFrom != "" {
				filterPlaySourcesByCode(&item, filterFrom)
				if strings.TrimSpace(item.VodPlayFrom) == "" {
					skippedCnt++
					continue
				}
			}

			// Optional Goja plugin collect.item_transform hook
			if r.plugins != nil {
				hookOut, _ := r.plugins.RunHook(ctx, "collect.item_transform", map[string]any{
					"title":   item.VodName,
					"remarks": item.VodRemarks,
					"year":    item.VodYear,
					"skip":    false,
				})
				if hookOut != nil {
					if skip, ok := hookOut["skip"].(bool); ok && skip {
						skippedCnt++
						continue
					}
					if t, ok := hookOut["title"].(string); ok && t != "" {
						item.VodName = t
					}
					if rem, ok := hookOut["remarks"].(string); ok && rem != "" {
						item.VodRemarks = rem
					}
				}
			}

			created, skipped, err := r.svc.UpsertItemWithRules(ctx, localCatID, item, rules)
			if err != nil {
				failedCnt++
				r.logger.Warn("collector upsert failed", "source", src.Name, "title", item.VodName, "err", err)
				continue
			}
			if skipped {
				skippedCnt++
				continue
			}
			if created {
				createdCnt++
			} else {
				updatedCnt++
			}

			if r.plugins != nil {
				_, _ = r.plugins.RunHook(ctx, "video.after_publish", map[string]any{
					"title": item.VodName,
					"slug":  NormalizeTitle(item.VodName),
				})
			}
		}

		_ = r.db.Model(&domain.CollectLog{}).Where("id = ?", logID).Updates(map[string]any{
			"current_page":  currentPage,
			"total_pages":   totalPages,
			"created_count": createdCnt,
			"updated_count": updatedCnt,
			"skipped_count": skippedCnt,
			"failed_count":  failedCnt,
		}).Error

		if page >= totalPages || len(resp.List) == 0 {
			break
		}
	}

	now := time.Now()
	_ = r.db.Model(&domain.CollectLog{}).Where("id = ?", logID).Updates(map[string]any{
		"status":        finalStatus,
		"current_page":  currentPage,
		"total_pages":   totalPages,
		"created_count": createdCnt,
		"updated_count": updatedCnt,
		"skipped_count": skippedCnt,
		"failed_count":  failedCnt,
		"error_summary": errSummary,
		"finished_at":   now,
	}).Error

	if finalStatus == "completed" {
		_ = r.db.Model(&domain.CollectSource{}).Where("id = ?", src.ID).Updates(map[string]any{
			"last_synced_at": now,
			"last_cursor":    "",
		}).Error
	} else if currentPage > 0 {
		_ = r.db.Model(&domain.CollectSource{}).Where("id = ?", src.ID).Update("last_cursor", strconv.Itoa(currentPage)).Error
	}
}

// StartScheduler periodically triggers incremental 24h collection for sources configured with @every <duration> or @hourly/@daily.
func (r *Runner) StartScheduler(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var sources []domain.CollectSource
			if err := r.db.WithContext(ctx).Where("is_enabled = ? AND cron_expr <> ''", true).Find(&sources).Error; err != nil {
				continue
			}
			now := time.Now()
			for _, src := range sources {
				interval := parseScheduleInterval(src.CronExpr)
				if interval <= 0 {
					continue
				}
				if src.LastSyncedAt == nil || now.Sub(*src.LastSyncedAt) >= interval {
					if _, err := r.StartAsync(ctx, src.ID, 24, "cron"); err != nil {
						r.logger.Warn("scheduled collect start failed", "source_id", src.ID, "err", err)
					}
				}
			}
		}
	}
}

func parseScheduleInterval(expr string) time.Duration {
	e := strings.TrimSpace(strings.ToLower(expr))
	switch e {
	case "@hourly":
		return time.Hour
	case "@daily":
		return 24 * time.Hour
	}
	if strings.HasPrefix(e, "@every ") {
		if d, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(e, "@every "))); err == nil && d >= 5*time.Minute {
			return d
		}
	}
	return 0
}

func stringifyID(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return ""
	}
}

func policyString(m domain.JSONMap, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key]; ok && v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

func policyInt(m domain.JSONMap, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	default:
		return 0
	}
}

func parseAllowedYears(csv string) map[string]bool {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return nil
	}
	out := map[string]bool{}
	for _, p := range strings.Split(strings.ReplaceAll(csv, "，", ","), ",") {
		if y := strings.TrimSpace(p); y != "" {
			out[y] = true
		}
	}
	return out
}
