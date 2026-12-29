package main

import (
	"context"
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
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/media"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/modules/search"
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
	if err := pluginMgr.LoadAll(); err != nil {
		logger.Warn("plugin scan warning", "err", err)
	}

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

	rootCtx, cancelRoot := context.WithCancel(context.Background())
	defer cancelRoot()
	go collectorRunner.StartScheduler(rootCtx)
	go hitsBuf.Start(rootCtx, 30*time.Second)
	go mediaSvc.StartEmbeddedWorker(rootCtx)

	handler := httpapi.NewRouter(httpapi.Dependencies{
		Config:          cfg,
		DB:              db,
		Cache:           cacheStore,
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
		Theme:           themeEngine,
		Plugins:         pluginMgr,
	})

	srv := &http.Server{
		Addr:              cfg.App.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		logger.Info("OpenVOD CMS v1.0 GA server listening",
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
