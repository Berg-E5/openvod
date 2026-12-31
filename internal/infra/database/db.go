package database

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func isSQLiteMemory(dsn string) bool {
	low := strings.ToLower(strings.TrimSpace(dsn))
	return low == ":memory:" || strings.Contains(low, "mode=memory") || strings.HasPrefix(low, "file::memory:")
}

func decorateSQLiteDSN(dsn string) string {
	if isSQLiteMemory(dsn) {
		return dsn
	}
	if strings.Contains(strings.ToLower(dsn), "_pragma=") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "_pragma=journal_mode(WAL)&_pragma=busy_timeout(15000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=cache_size(-32000)"
}

func Open(cfg config.DatabaseConfig) (*gorm.DB, error) {
	var dialector gorm.Dialector
	isSQLite := false

	switch strings.ToLower(cfg.Driver) {
	case "postgres", "postgresql":
		dialector = postgres.Open(cfg.DSN)
	case "mysql":
		dialector = mysql.Open(cfg.DSN)
	case "sqlite", "sqlite3":
		isSQLite = true
		if !isSQLiteMemory(cfg.DSN) {
			if dir := filepath.Dir(strings.Split(cfg.DSN, "?")[0]); dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return nil, fmt.Errorf("create sqlite data dir: %w", err)
				}
			}
		}
		dialector = sqlite.Open(decorateSQLiteDSN(cfg.DSN))
	default:
		return nil, fmt.Errorf("unsupported database driver: %s (expected postgres|mysql|sqlite)", cfg.Driver)
	}

	gormLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             500 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			Colorful:                  false,
		},
	)

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open %s database: %w", cfg.Driver, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if isSQLite {
		// Serialize SQLite writes through a single pooled connection + WAL + 15s busy_timeout
		// so heavy background collection never causes SQLITE_BUSY on auth/member/admin requests.
		sqlDB.SetMaxOpenConns(1)
		sqlDB.SetMaxIdleConns(1)
		sqlDB.SetConnMaxLifetime(0)
		_ = db.Exec("PRAGMA busy_timeout = 15000;").Error
		_ = db.Exec("PRAGMA foreign_keys = ON;").Error
		if !isSQLiteMemory(cfg.DSN) {
			_ = db.Exec("PRAGMA journal_mode = WAL;").Error
			_ = db.Exec("PRAGMA synchronous = NORMAL;").Error
		}
	} else {
		if cfg.MaxOpenConns > 0 {
			sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
		}
		if cfg.MaxIdleConns > 0 {
			sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
		}
		sqlDB.SetConnMaxLifetime(30 * time.Minute)
	}

	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&domain.Category{},
		&domain.Video{},
		&domain.Tag{},
		&domain.VideoTag{},
		&domain.PlaySource{},
		&domain.User{},
		&domain.MediaAsset{},
		&domain.VideoEpisode{},
		&domain.TranscodeJob{},
		&domain.CollectSource{},
		&domain.CollectMapping{},
		&domain.CollectLog{},
		&domain.UserHistory{},
		&domain.UserFavorite{},
		&domain.Danmaku{},
		&domain.Comment{},
		&domain.ThemeRecord{},
		&domain.PluginRecord{},
		&domain.PluginKV{},
		&domain.SystemSetting{},
		&domain.RedeemCard{},
		&domain.AdSlot{},
		&domain.AuditLog{},
		&domain.Topic{},
		&domain.TopicVideo{},
		&domain.SearchKeyword{},
		&domain.Order{},
		&domain.UserPurchase{},
		&domain.UserCheckin{},
		&domain.Referral{},
		&domain.LinkHealthCheck{},
		&domain.VideoDownload{},
		&domain.Article{},
		&domain.VideoReport{},
		&domain.Guestbook{},
		&domain.FriendLink{},
		&domain.MemberGroup{},
		&domain.PointLog{},
		&domain.Actor{},
	)
}

// EnsureDefaultMemberGroups guarantees the 4 standard MacCMS-grade member tiers exist even on upgraded databases.
func EnsureDefaultMemberGroups(db *gorm.DB) error {
	defaults := []domain.MemberGroup{
		{ID: 1, Code: "guest", Name: "游客", Level: 0, UpgradePoints: 0, ValidDays: 0, CanWatchVIP: false, CanDownload: false, AdFree: false, TryseeSec: 60, DiscountPct: 100, CategoryPopedom: domain.JSONMap{}, IsEnabled: true},
		{ID: 2, Code: "member", Name: "普通会员", Level: 1, UpgradePoints: 0, ValidDays: 0, CanWatchVIP: false, CanDownload: true, AdFree: false, TryseeSec: 120, DiscountPct: 100, CategoryPopedom: domain.JSONMap{}, IsEnabled: true},
		{ID: 3, Code: "vip_silver", Name: "白银 VIP", Level: 2, UpgradePoints: 300, PointsDay: 20, PointsWeek: 90, PointsMonth: 300, PointsYear: 2600, ValidDays: 30, CanWatchVIP: true, CanDownload: true, AdFree: true, TryseeSec: 0, DiscountPct: 90, CategoryPopedom: domain.JSONMap{}, IsEnabled: true},
		{ID: 4, Code: "vip_gold", Name: "黄金至尊 VIP", Level: 3, UpgradePoints: 800, PointsDay: 40, PointsWeek: 180, PointsMonth: 600, PointsYear: 4800, ValidDays: 90, CanWatchVIP: true, CanDownload: true, AdFree: true, TryseeSec: 0, DiscountPct: 75, CategoryPopedom: domain.JSONMap{}, IsEnabled: true},
	}
	for _, g := range defaults {
		var existing domain.MemberGroup
		if err := db.Where("code = ?", g.Code).First(&existing).Error; err == gorm.ErrRecordNotFound {
			_ = db.Create(&g).Error
		} else if err == nil && g.PointsMonth > 0 && existing.PointsMonth == 0 {
			_ = db.Model(&existing).Updates(map[string]any{
				"points_day":   g.PointsDay,
				"points_week":  g.PointsWeek,
				"points_month": g.PointsMonth,
				"points_year":  g.PointsYear,
			}).Error
		}
	}
	return nil
}

// SeedDefaults initializes starter categories, play sources, default theme and ad slots.
// Only in non-production (development) mode does it seed a default admin account and demo video;
// production launches must complete the Web Setup Wizard to set custom credentials.
func SeedDefaults(db *gorm.DB, seedDevDemo bool) error {
	_ = EnsureDefaultMemberGroups(db)
	var catCount int64
	if err := db.Model(&domain.Category{}).Count(&catCount).Error; err != nil {
		return err
	}
	if catCount > 0 {
		return nil
	}

	categories := []domain.Category{
		{
			Name: "电影", Slug: "movie", SortOrder: 1, IsVisible: true,
			FilterSchema: domain.JSONMap{
				"genres":  []string{"科幻", "动作", "悬疑", "喜剧", "剧情", "动画"},
				"regions": []string{"中国大陆", "中国香港", "美国", "日本", "韩国", "欧洲"},
				"years":   []int{2026, 2025, 2024, 2023, 2022, 2021},
			},
		},
		{
			Name: "电视剧", Slug: "series", SortOrder: 2, IsVisible: true,
			FilterSchema: domain.JSONMap{
				"genres":  []string{"都市", "古装", "悬疑", "科幻", "爱情"},
				"regions": []string{"中国大陆", "美国", "韩国", "日本", "英国"},
				"years":   []int{2026, 2025, 2024, 2023, 2022},
			},
		},
		{
			Name: "动漫", Slug: "anime", SortOrder: 3, IsVisible: true,
			FilterSchema: domain.JSONMap{
				"genres":  []string{"热血", "奇幻", "科幻", "日常", "治愈"},
				"regions": []string{"日本", "中国大陆", "欧美"},
				"years":   []int{2026, 2025, 2024, 2023},
			},
		},
		{
			Name: "综艺", Slug: "variety", SortOrder: 4, IsVisible: true,
			FilterSchema: domain.JSONMap{
				"genres":  []string{"真人秀", "脱口秀", "音乐", "访谈"},
				"regions": []string{"中国大陆", "韩国", "欧美"},
				"years":   []int{2026, 2025, 2024},
			},
		},
	}
	if err := db.Create(&categories).Error; err != nil {
		return err
	}

	sources := []domain.PlaySource{
		{
			Code: "self_hls", Name: "自有极速线路", SourceType: domain.SourceTypeHostedHLS,
			ParserConfig: domain.JSONMap{"mode": "direct_hls"}, SortOrder: 1, IsEnabled: true,
			Remarks: "FFmpeg 自有切片与对象存储分发线路",
		},
		{
			Code: "demo_m3u8", Name: "标准 M3U8 采集线路", SourceType: domain.SourceTypeExternalM3U8,
			ParserConfig: domain.JSONMap{"mode": "direct_hls", "enable_ad_filter": false}, SortOrder: 2, IsEnabled: true,
			Remarks: "兼容 MacCMS 规范的外链 M3U8 线路",
		},
	}
	if err := db.Create(&sources).Error; err != nil {
		return err
	}

	defaultTheme := domain.ThemeRecord{
		ID:      "default",
		Name:    "Cinema Dark 默认暗夜主题",
		Version: "1.0.0",
		Engine:  "pongo2",
		Author:  "OpenVOD Team",
		SettingsValues: domain.JSONMap{
			"site_title":    "OpenVOD 影院",
			"primary_color": "#E11D48",
			"hero_limit":    6,
		},
		IsActive:    true,
		InstalledAt: time.Now(),
	}
	_ = db.Create(&defaultTheme).Error

	defaultAds := []domain.AdSlot{
		{SlotKey: "home_top", Name: "首页顶部横幅广告位", HTMLCode: "", IsEnabled: false},
		{SlotKey: "detail_banner", Name: "详情页中部广告位", HTMLCode: "", IsEnabled: false},
		{SlotKey: "player_top", Name: "播放器上方公告/广告位", HTMLCode: "", IsEnabled: false},
	}
	for _, ad := range defaultAds {
		_ = db.FirstOrCreate(&ad, domain.AdSlot{SlotKey: ad.SlotKey}).Error
	}

	if !seedDevDemo {
		return nil
	}

	// Development-only starter admin (admin / openvod123) and legal Blender demo stream.
	hash, err := bcrypt.GenerateFromPassword([]byte("openvod123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	admin := domain.User{
		Username:     "admin",
		Email:        "admin@openvod.local",
		Nickname:     "超级管理员",
		PasswordHash: string(hash),
		Role:         "super_admin",
		Status:       1,
	}
	if err := db.Create(&admin).Error; err != nil {
		return err
	}

	now := time.Now()
	demoVideo := domain.Video{
		CategoryID:      categories[0].ID,
		Slug:            "big-buck-bunny-hls-demo",
		Title:           "Big Buck Bunny（开源测试片）",
		NormalizedTitle: "big buck bunny",
		SubTitle:        "OpenVOD 双模前台与 HLS 播放器演示影片",
		PosterURL:       "https://peach.blender.org/wp-content/uploads/title_anouncement.jpg",
		BackdropURL:     "https://peach.blender.org/wp-content/uploads/bbb-splash.png",
		Synopsis:        "Blender 基金会开源动画短片，用于演示 OpenVOD CMS 规范化剧集表、多线路切换、Go 内置 SSR 模板渲染与 Headless Next.js 前台接口联调。",
		ReleaseYear:     2026,
		Region:          "欧洲",
		Language:        "英语",
		Directors:       domain.StringSlice{"Sacha Goedegebure"},
		Actors:          domain.StringSlice{"Blender Foundation"},
		Genres:          domain.StringSlice{"动画", "喜剧"},
		Remarks:         "1080P HLS",
		IsCompleted:     true,
		Rating:          9.2,
		HitsTotal:       1280,
		Status:          domain.VideoStatusPublished,
		IsFeatured:      true,
		PublishedAt:     now,
	}
	if err := db.Create(&demoVideo).Error; err != nil {
		return err
	}

	demoEpisode := domain.VideoEpisode{
		VideoID:     demoVideo.ID,
		SourceID:    sources[1].ID,
		EpisodeNo:   1,
		Title:       "HD 正片",
		PlayURL:     "https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8",
		DurationSec: 596,
		SortOrder:   1,
	}
	return db.Create(&demoEpisode).Error
}
