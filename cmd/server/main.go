package main

import (
	"context"
	"encoding/json"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/httpapi"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/mailer"
	"github.com/Berg-E5/openvod/internal/infra/metrics"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/healthcheck"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/media"
	"github.com/Berg-E5/openvod/internal/modules/migrator"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/modules/scraper"
	"github.com/Berg-E5/openvod/internal/modules/search"
	"github.com/Berg-E5/openvod/internal/modules/seo"
	"github.com/Berg-E5/openvod/internal/modules/watchparty"
	"github.com/Berg-E5/openvod/internal/plugin"
	"github.com/Berg-E5/openvod/internal/theme"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to YAML configuration file")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	db, err := database.Open(cfg.Database)
	if err != nil {
		logger.Error("failed to connect database", "err", err)
		os.Exit(1)
	}
	if err := database.AutoMigrate(db); err != nil {
		logger.Error("failed to run migrations", "err", err)
		os.Exit(1)
	}
	_ = database.EnsureDefaultMemberGroups(db)
	if err := database.SeedDefaults(db, cfg.App.Env != "production"); err != nil {
		logger.Warn("seed defaults warning", "err", err)
	}

	cacheStore, err := cache.NewStore(cfg.Redis)
	if err != nil {
		logger.Error("failed to init cache store", "err", err)
		os.Exit(1)
	}
	defer cacheStore.Close()

	store, err := storage.NewDriver(cfg.Storage)
	if err != nil {
		logger.Error("failed to init storage driver", "err", err)
		os.Exit(1)
	}

	searchEngine := search.NewEngine(cfg.Search)

	pluginMgr := plugin.NewManager(cfg.App.PluginsDir, db, logger)
	pluginMgr.SetStoreDir("./store")

	var themeEngine *theme.Engine
	if cfg.App.EnableSSR {
		activeID := cfg.App.ActiveTheme
		var activeThemeRec domain.ThemeRecord
		if err := db.Where("is_active = ?", true).First(&activeThemeRec).Error; err == nil && activeThemeRec.ID != "" {
			activeID = activeThemeRec.ID
		}
		themeEngine, err = theme.NewEngine(cfg.App.ThemesDir, activeID)
		if err != nil {
			logger.Error("failed to init SSR theme engine", "err", err)
			os.Exit(1)
		}
		if len(activeThemeRec.SettingsValues) > 0 {
			themeEngine.ApplySettings(activeThemeRec.SettingsValues)
		}
	}

	jwtMgr := security.NewJWTManager(cfg.Security.JWTSecret, 24*time.Hour)
	signer := security.NewURLSigner(cfg.Security.PlaySignSecret, cfg.Security.PlaySignTTLSec)

	identitySvc := identity.NewService(db, jwtMgr, cfg, *cfgPath)
	catalogSvc := catalog.NewService(db)
	catalogSvc.SetSearchEngine(searchEngine)
	hitsBuf := catalog.NewHitsBuffer(db, cacheStore)
	playbackSvc := playback.NewService(db, store, signer, pluginMgr)
	collectorSvc := collector.NewService(db)
	collectorSvc.SetStorage(store)
	collectorRunner := collector.NewRunner(collectorSvc, db, pluginMgr, logger)
	m3u8Proxy := collector.NewM3U8Proxy(cacheStore)
	mediaSvc := media.NewService(db, cfg, store, signer, pluginMgr, logger)
	communitySvc := community.NewService(db)
	commerceSvc := commerce.NewService(db)
	commerceSvc.SetPluginManager(pluginMgr)
	identitySvc.SetOnRegister(func(ctx context.Context, inviteCode string, newUserID int64) {
		_, _ = commerceSvc.ApplyReferral(ctx, inviteCode, newUserID)
	})

	tmdbSvc := scraper.NewTMDBService(db)
	seoSvc := seo.NewService(db)
	healthSvc := healthcheck.NewService(db, pluginMgr)
	migratorSvc := migrator.NewService(db, collectorSvc)
	watchPartyHub := watchparty.NewHub()
	mailerSvc := mailer.NewService(db)
	metricsReg := metrics.NewRegistry()

	// Wire permission-gated HostBridges for Official Store Plugins (tvbox-source, maccms-v10-migrator, etc.)
	pluginMgr.SetHostBridges(plugin.HostBridges{
		ListCategories: func(ctx context.Context) ([]map[string]any, error) {
			cats, err := catalogSvc.ListAllCategories(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(cats))
			for _, c := range cats {
				if !c.IsVisible {
					continue
				}
				out = append(out, map[string]any{"id": c.ID, "name": c.Name, "slug": c.Slug})
			}
			return out, nil
		},
		ListVideos: func(ctx context.Context, opts map[string]any) (map[string]any, error) {
			q := catalog.VideoQuery{Page: 1, PageSize: 20}
			if v, ok := asInt(opts["page"]); ok && v > 0 {
				q.Page = v
			}
			if v, ok := asInt(opts["page_size"]); ok && v > 0 {
				q.PageSize = v
			}
			if v, ok := asInt(opts["category_id"]); ok && v > 0 {
				q.CategoryID = int64(v)
			}
			if kw, ok := opts["keyword"].(string); ok {
				q.Keyword = kw
			}
			res, err := catalogSvc.ListVideos(ctx, q)
			if err != nil {
				return nil, err
			}
			items := make([]map[string]any, 0, len(res.Items))
			for _, v := range res.Items {
				catName := ""
				if v.Category != nil {
					catName = v.Category.Name
				}
				items = append(items, map[string]any{
					"id":            v.ID,
					"title":         v.Title,
					"sub_title":     v.SubTitle,
					"slug":          v.Slug,
					"category_id":   v.CategoryID,
					"category_name": catName,
					"poster_url":    v.PosterURL,
					"remarks":       v.Remarks,
					"release_year":  v.ReleaseYear,
					"region":        v.Region,
					"rating":        v.Rating,
					"updated_at":    v.UpdatedAt.Format("2006-01-02 15:04:05"),
				})
			}
			return map[string]any{
				"items":       items,
				"total":       res.Pagination.Total,
				"total_pages": res.Pagination.TotalPages,
			}, nil
		},
		GetVideoDetail: func(ctx context.Context, id int64) (map[string]any, error) {
			det, err := catalogSvc.GetVideoDetailByID(ctx, id)
			if err != nil {
				return nil, err
			}
			catName := ""
			if det.Video.Category != nil {
				catName = det.Video.Category.Name
			}
			lines := make([]map[string]any, 0, len(det.PlayLines))
			for _, l := range det.PlayLines {
				eps := make([]map[string]any, 0, len(l.Episodes))
				for _, ep := range l.Episodes {
					eps = append(eps, map[string]any{
						"id":       ep.ID,
						"title":    ep.Title,
						"play_url": ep.PlayURL,
					})
				}
				lines = append(lines, map[string]any{
					"source":   map[string]any{"id": l.Source.ID, "code": l.Source.Code, "name": l.Source.Name},
					"episodes": eps,
				})
			}
			return map[string]any{
				"video": map[string]any{
					"id":            det.Video.ID,
					"title":         det.Video.Title,
					"sub_title":     det.Video.SubTitle,
					"slug":          det.Video.Slug,
					"category_id":   det.Video.CategoryID,
					"category_name": catName,
					"poster_url":    det.Video.PosterURL,
					"remarks":       det.Video.Remarks,
					"release_year":  det.Video.ReleaseYear,
					"region":        det.Video.Region,
					"language":      det.Video.Language,
					"directors":     []string(det.Video.Directors),
					"actors":        []string(det.Video.Actors),
					"genres":        []string(det.Video.Genres),
					"synopsis":      det.Video.Synopsis,
					"rating":        det.Video.Rating,
					"douban_id":     det.Video.DoubanID,
					"updated_at":    det.Video.UpdatedAt.Format("2006-01-02 15:04:05"),
				},
				"play_lines": lines,
			}, nil
		},
		ImportMacCMS: func(ctx context.Context, opts map[string]any) (map[string]any, error) {
			raw, _ := json.Marshal(opts)
			var mOpts migrator.MacCMSv10Options
			if err := json.Unmarshal(raw, &mOpts); err != nil {
				return nil, err
			}
			rep, err := migratorSvc.ImportMacCMSv10(ctx, mOpts)
			if err != nil {
				return nil, err
			}
			repBytes, _ := json.Marshal(rep)
			var out map[string]any
			_ = json.Unmarshal(repBytes, &out)
			return out, nil
		},
	})

	if err := pluginMgr.LoadAll(); err != nil {
		logger.Warn("plugin scan warning", "err", err)
	}

	rootCtx, cancelRoot := context.WithCancel(context.Background())
	defer cancelRoot()
	go collectorRunner.StartScheduler(rootCtx)
	go hitsBuf.Start(rootCtx, 30*time.Second)
	go mediaSvc.StartEmbeddedWorker(rootCtx)

	handler := httpapi.NewRouter(httpapi.Dependencies{
		Config:          cfg,
		DB:              db,
		Cache:           cacheStore,
		Storage:         store,
		Search:          searchEngine,
		Signer:          signer,
		Identity:        identitySvc,
		Catalog:         catalogSvc,
		Hits:            hitsBuf,
		Playback:        playbackSvc,
		Collector:       collectorSvc,
		CollectorRunner: collectorRunner,
		M3U8Proxy:       m3u8Proxy,
		Media:           mediaSvc,
		Community:       communitySvc,
		Commerce:        commerceSvc,
		Scraper:         tmdbSvc,
		SEO:             seoSvc,
		Health:          healthSvc,
		WatchParty:      watchPartyHub,
		Theme:           themeEngine,
		Plugins:         pluginMgr,
		Mailer:          mailerSvc,
		Metrics:         metricsReg,
	})

	srv := &http.Server{
		Addr:              cfg.App.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("OpenVOD CMS v2.0.0 server listening",
			"addr", cfg.App.ListenAddr,
			"db", cfg.Database.Driver,
			"cache", cacheStore.Mode(),
			"search", searchEngine.Name(),
			"storage", store.Name(),
			"ssr", cfg.App.EnableSSR,
			"admin_path", cfg.App.AdminPath,
		)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	cancelRoot()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	logger.Info("shutting down OpenVOD server gracefully...")
	_ = srv.Shutdown(ctx)
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}
