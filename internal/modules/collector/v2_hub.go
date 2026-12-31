package collector

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

// StartAsyncWithCategory starts an async collection job optionally scoped to a single remote category (t=<remoteTypeID>).
func (r *Runner) StartAsyncWithCategory(ctx context.Context, sourceID int64, hoursWindow, startPage int, remoteTypeID, triggerType string) (*domain.CollectLog, error) {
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
	if tid := strings.TrimSpace(remoteTypeID); tid != "" {
		if src.SyncPolicy == nil {
			src.SyncPolicy = domain.JSONMap{}
		}
		ap := policyString(src.SyncPolicy, "attach_param")
		if ap == "" {
			src.SyncPolicy["attach_param"] = "t=" + tid
		} else {
			src.SyncPolicy["attach_param"] = ap + "&t=" + tid
		}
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

// RunAllEnabled launches incremental collection (e.g. hours=24) for every enabled collect source.
func (r *Runner) RunAllEnabled(ctx context.Context, hours int) ([]domain.CollectLog, error) {
	var sources []domain.CollectSource
	if err := r.db.WithContext(ctx).Where("is_enabled = ?", true).Order("id ASC").Find(&sources).Error; err != nil {
		return nil, err
	}
	started := make([]domain.CollectLog, 0, len(sources))
	for _, src := range sources {
		if logRec, err := r.StartAsync(ctx, src.ID, hours, "batch_all"); err == nil && logRec != nil {
			started = append(started, *logRec)
		}
	}
	return started, nil
}

type SyncCategoriesReport struct {
	CreatedCategories int            `json:"created_categories"`
	MappedCount       int            `json:"mapped_count"`
	Mappings          []MappingInput `json:"mappings"`
}

// SyncMissingCategoriesAndMap fetches remote categories, matches existing local ones by name,
// automatically creates missing local subcategories under the right top-level parent (电影/电视剧/动漫/综艺),
// and persists all category bindings in one click (MacCMS ResourceHub UX).
func (r *Runner) SyncMissingCategoriesAndMap(ctx context.Context, sourceID int64) (*SyncCategoriesReport, error) {
	var src domain.CollectSource
	if err := r.db.WithContext(ctx).First(&src, sourceID).Error; err != nil {
		return nil, fmt.Errorf("collect source not found: %w", err)
	}
	attachParam := policyString(src.SyncPolicy, "attach_param")
	remote, err := r.svc.FetchRemoteCategoriesWithParam(ctx, src.APIURL, attachParam)
	if err != nil {
		return nil, err
	}

	var locals []domain.Category
	if err := r.db.WithContext(ctx).Order("sort_order ASC, id ASC").Find(&locals).Error; err != nil {
		return nil, err
	}

	byName := make(map[string]domain.Category, len(locals))
	bySlug := make(map[string]bool, len(locals))
	var movieParentID, seriesParentID, animeParentID, varietyParentID int64
	for _, c := range locals {
		byName[strings.TrimSpace(c.Name)] = c
		bySlug[strings.ToLower(c.Slug)] = true
		if c.ParentID == 0 {
			low := strings.ToLower(c.Slug)
			switch {
			case strings.Contains(low, "movie") || strings.Contains(c.Name, "电影"):
				movieParentID = c.ID
			case strings.Contains(low, "series") || strings.Contains(c.Name, "电视") || strings.Contains(c.Name, "剧"):
				seriesParentID = c.ID
			case strings.Contains(low, "anime") || strings.Contains(c.Name, "动漫"):
				animeParentID = c.ID
			case strings.Contains(low, "variety") || strings.Contains(c.Name, "综艺"):
				varietyParentID = c.ID
			}
		}
	}

	createdCnt := 0
	mappings := make([]MappingInput, 0, len(remote))
	sortBase := len(locals) + 1

	for _, rc := range remote {
		name := strings.TrimSpace(rc.TypeName)
		if name == "" || strings.TrimSpace(rc.TypeID) == "" {
			continue
		}
		if existing, ok := byName[name]; ok {
			mappings = append(mappings, MappingInput{
				RemoteTypeID:    rc.TypeID,
				RemoteTypeName:  name,
				LocalCategoryID: existing.ID,
			})
			continue
		}
		// Infer sensible parent category for auto-created subcategory
		var parentID int64
		switch {
		case strings.Contains(name, "动漫") || strings.Contains(name, "动画") || strings.Contains(name, "番剧"):
			parentID = animeParentID
		case strings.Contains(name, "综艺") || strings.Contains(name, "脱口秀") || strings.Contains(name, "晚会"):
			parentID = varietyParentID
		case strings.Contains(name, "剧") && !strings.Contains(name, "剧情片"):
			parentID = seriesParentID
		case strings.Contains(name, "片") || strings.Contains(name, "电影") || strings.Contains(name, "纪录"):
			parentID = movieParentID
		}

		slug := fmt.Sprintf("c-%d-%s", sourceID, strings.TrimSpace(rc.TypeID))
		for i := 1; bySlug[strings.ToLower(slug)]; i++ {
			slug = fmt.Sprintf("c-%d-%s-%d", sourceID, strings.TrimSpace(rc.TypeID), i)
		}
		newCat := domain.Category{
			ParentID:     parentID,
			ModelType:    "video",
			Name:         name,
			Slug:         slug,
			SortOrder:    sortBase,
			IsVisible:    true,
			FilterSchema: domain.JSONMap{},
		}
		if err := r.db.WithContext(ctx).Create(&newCat).Error; err != nil {
			continue
		}
		sortBase++
		createdCnt++
		byName[name] = newCat
		bySlug[strings.ToLower(slug)] = true
		mappings = append(mappings, MappingInput{
			RemoteTypeID:    rc.TypeID,
			RemoteTypeName:  name,
			LocalCategoryID: newCat.ID,
		})
	}

	if err := r.SaveMappings(ctx, sourceID, mappings); err != nil {
		return nil, err
	}
	return &SyncCategoriesReport{
		CreatedCategories: createdCnt,
		MappedCount:       len(mappings),
		Mappings:          mappings,
	}, nil
}
