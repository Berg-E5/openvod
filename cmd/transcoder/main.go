package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/modules/media"
)

// Standalone FFmpeg Transcoder Worker (scales horizontally on dedicated CPU/GPU nodes).
func main() {
	cfgPath := flag.String("config", "config.yaml", "path to YAML configuration file")
	inputFile := flag.String("once-input", "", "optional single-shot local file to test FFmpeg HLS packaging")
	outDir := flag.String("once-output", "./data/hls_test", "output directory for -once-input mode")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	transcoder := media.NewTranscoder(cfg.Transcoder.FFmpegBin, cfg.Transcoder.FFprobeBin, cfg.Transcoder.HWAccel)

	if *inputFile != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		playlist, err := transcoder.TranscodeToHLS(ctx, *inputFile, *outDir, "auto_remux", "")
		if err != nil {
			logger.Error("one-shot transcode failed", "err", err)
			os.Exit(1)
		}
		logger.Info("one-shot HLS packaging complete", "playlist", playlist)
		return
	}

	db, err := database.Open(cfg.Database)
	if err != nil {
		logger.Error("connect db failed", "err", err)
		os.Exit(1)
	}
	store, err := storage.NewDriver(cfg.Storage)
	if err != nil {
		logger.Error("init storage failed", "err", err)
		os.Exit(1)
	}

	signer := security.NewURLSigner(cfg.Security.PlaySignSecret, cfg.Security.PlaySignTTLSec)
	mediaSvc := media.NewService(db, cfg, store, signer, nil, logger)

	logger.Info("OpenVOD Transcoder Worker started", "hw_accel", cfg.Transcoder.HWAccel, "storage", store.Name())
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	mediaSvc.StartEmbeddedWorker(ctx)
	logger.Info("transcoder worker stopped")
}
