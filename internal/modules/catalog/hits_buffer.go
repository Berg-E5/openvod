package catalog

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"gorm.io/gorm"
)

const hitsHashKey = "openvod:hits:buffer"

// HitsBuffer aggregates high-concurrency video hit increments in cache.Store (memory or Redis),
// flushes them in batches, and runs automated rolling resets for day / week / month ranking counters.
type HitsBuffer struct {
	store cache.Store
	db    *gorm.DB
}

func NewHitsBuffer(db *gorm.DB, store cache.Store) *HitsBuffer {
	if store == nil {
		store = cache.NewMemoryStore()
	}
	return &HitsBuffer{
		store: store,
		db:    db,
	}
}

func (h *HitsBuffer) Record(videoID int64) {
	if videoID <= 0 {
		return
	}
	_ = h.store.HIncrBy(context.Background(), hitsHashKey, strconv.FormatInt(videoID, 10), 1)
}

func (h *HitsBuffer) CheckRollingResets(ctx context.Context) {
	now := time.Now()
	dayKey := now.Format("2006-01-02")
	isoYear, isoWeek := now.ISOWeek()
	weekKey := fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
	monthKey := now.Format("2006-01")

	h.resetIfChanged(ctx, "last_day_reset", dayKey, "hits_day")
	h.resetIfChanged(ctx, "last_week_reset", weekKey, "hits_week")
	h.resetIfChanged(ctx, "last_month_reset", monthKey, "hits_month")
}

func (h *HitsBuffer) resetIfChanged(ctx context.Context, keyName, currentVal, column string) {
	var rec domain.SystemSetting
	err := h.db.WithContext(ctx).Where("group_name = ? AND key_name = ?", "hits", keyName).First(&rec).Error
	if err == nil {
		if prev, ok := rec.ValueJSON["value"].(string); ok && prev == currentVal {
			return
		}
		// Boundary crossed -> reset rolling column
		_ = h.db.WithContext(ctx).Model(&domain.Video{}).Where("1 = 1").Update(column, 0).Error
	}
	_ = h.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "hits",
		KeyName:   keyName,
		ValueJSON: domain.JSONMap{"value": currentVal},
		UpdatedAt: time.Now(),
	}).Error
}

func (h *HitsBuffer) Flush(ctx context.Context) int {
	h.CheckRollingResets(ctx)
	batch, err := h.store.HGetAllAndDel(ctx, hitsHashKey)
	if err != nil || len(batch) == 0 {
		return 0
	}

	flushed := 0
	for vidStr, delta := range batch {
		vid, err := strconv.ParseInt(vidStr, 10, 64)
		if err != nil || delta <= 0 {
			continue
		}
		if err := h.db.WithContext(ctx).Model(&domain.Video{}).
			Where("id = ?", vid).
			Updates(map[string]any{
				"hits_total": gorm.Expr("hits_total + ?", delta),
				"hits_day":   gorm.Expr("hits_day + ?", delta),
				"hits_week":  gorm.Expr("hits_week + ?", delta),
				"hits_month": gorm.Expr("hits_month + ?", delta),
			}).Error; err == nil {
			flushed++
		}
	}
	return flushed
}

func (h *HitsBuffer) Start(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			h.Flush(context.Background())
			return
		case <-ticker.C:
			h.Flush(ctx)
		}
	}
}
