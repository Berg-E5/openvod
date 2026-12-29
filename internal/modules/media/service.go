package media

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/plugin"
	"gorm.io/gorm"
)

type uploadSession struct {
	UploadID       string
	AssetID        int64
	FileHash       string
	Ext            string
	Preset         string
	EncryptHLS     bool
	GenerateSprite bool
	Dir            string
	CreatedAt      time.Time
}

type ProgressEvent struct {
	JobID       int64  `json:"job_id"`
	AssetID     int64  `json:"asset_id"`
	Status      string `json:"status"`
	ProgressPct int    `json:"progress_pct"`
}

type Service struct {
	db         *gorm.DB
	cfg        *config.Config
	store      storage.Driver
	signer     *security.URLSigner
	transcoder *Transcoder
	plugins    *plugin.Manager
	logger     *slog.Logger

	mu          sync.Mutex
	sessions    map[string]*uploadSession
	wakeCh      chan struct{}
	subMu       sync.RWMutex
	subscribers map[chan ProgressEvent]struct{}
}

func NewService(
	db *gorm.DB,
	cfg *config.Config,
	store storage.Driver,
	signer *security.URLSigner,
	plugins *plugin.Manager,
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		db:          db,
		cfg:         cfg,
		store:       store,
		signer:      signer,
		transcoder:  NewTranscoder(cfg.Transcoder.FFmpegBin, cfg.Transcoder.FFprobeBin, cfg.Transcoder.HWAccel),
		plugins:     plugins,
		logger:      logger,
		sessions:    make(map[string]*uploadSession),
		wakeCh:      make(chan struct{}, 16),
		subscribers: make(map[chan ProgressEvent]struct{}),
	}
}

func (s *Service) SubscribeProgress() (chan ProgressEvent, func()) {
	ch := make(chan ProgressEvent, 32)
	s.subMu.Lock()
	s.subscribers[ch] = struct{}{}
	s.subMu.Unlock()
	return ch, func() {
		s.subMu.Lock()
		delete(s.subscribers, ch)
		close(ch)
		s.subMu.Unlock()
	}
}

func (s *Service) broadcastProgress(ev ProgressEvent) {
	s.subMu.RLock()
	defer s.subMu.RUnlock()
	for ch := range s.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

type InitUploadRequest struct {
	Title                      string `json:"title"`
	Filename                   string `json:"filename"`
	FileHash                   string `json:"file_hash"`
	FileSize                   int64  `json:"file_size"`
	Preset                     string `json:"preset"`
	EncryptHLS                 bool   `json:"encrypt_hls"`
	GenerateSprite             bool   `json:"generate_sprite"`
	DeleteSourceAfterTranscode bool   `json:"delete_source_after_transcode"`
}

type InitUploadResponse struct {
	Instant   bool              `json:"instant"`
	Mode      string            `json:"mode"` // instant | local_chunk | s3_direct
	UploadID  string            `json:"upload_id,omitempty"`
	UploadURL string            `json:"upload_url,omitempty"`
	ChunkSize int64             `json:"chunk_size,omitempty"`
	Asset     domain.MediaAsset `json:"asset"`
}

func (s *Service) InitUpload(ctx context.Context, uploaderID *int64, req InitUploadRequest) (*InitUploadResponse, error) {
	req.FileHash = strings.ToLower(strings.TrimSpace(req.FileHash))
	if len(req.FileHash) < 16 {
		return nil, errors.New("file_hash (SHA256) 不能为空")
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = strings.TrimSuffix(filepath.Base(req.Filename), filepath.Ext(req.Filename))
	}
	if req.Preset == "" {
		req.Preset = "auto_remux"
	}

	// 1. SHA256 Instant-Upload deduplication check
	var existing domain.MediaAsset
	if err := s.db.WithContext(ctx).Where("file_hash = ?", req.FileHash).First(&existing).Error; err == nil {
		if existing.TranscodeStatus == 3 || existing.TranscodeStatus == 2 || existing.TranscodeStatus == 1 {
			return &InitUploadResponse{
				Instant: true,
				Mode:    "instant",
				Asset:   existing,
			}, nil
		}
		// Clean up unfinished previous upload record with same hash
		_ = s.db.WithContext(ctx).Delete(&existing).Error
	}

	ext := strings.ToLower(filepath.Ext(req.Filename))
	if ext == "" {
		ext = ".mp4"
	}
	sourceKey := filepath.ToSlash(filepath.Join("sources", req.FileHash+ext))

	asset := domain.MediaAsset{
		Title:                      req.Title,
		FileHash:                   req.FileHash,
		StorageDriver:              s.store.Name(),
		Bucket:                     s.cfg.Storage.S3.Bucket,
		SourceKey:                  sourceKey,
		FileSize:                   req.FileSize,
		TranscodeStatus:            0, // uploading
		DeleteSourceAfterTranscode: req.DeleteSourceAfterTranscode,
		UploadedBy:                 uploaderID,
	}
	if err := s.db.WithContext(ctx).Create(&asset).Error; err != nil {
		return nil, err
	}

	uploadID := randID()

	// 2. S3 / Cloudflare R2 Direct Presigned PUT mode
	if s3Driver, ok := s.store.(*storage.S3Driver); ok {
		putURL, err := s3Driver.PresignPut(sourceKey, 60*time.Minute)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.sessions[uploadID] = &uploadSession{
			UploadID:       uploadID,
			AssetID:        asset.ID,
			FileHash:       req.FileHash,
			Ext:            ext,
			Preset:         req.Preset,
			EncryptHLS:     req.EncryptHLS,
			GenerateSprite: req.GenerateSprite,
			CreatedAt:      time.Now(),
		}
		s.mu.Unlock()
		return &InitUploadResponse{
			Mode:      "s3_direct",
			UploadID:  uploadID,
			UploadURL: putURL,
			Asset:     asset,
		}, nil
	}

	// 3. Local chunked upload mode
	chunkDir := filepath.Join(s.cfg.Transcoder.WorkDir, "uploads", uploadID)
	if err := os.MkdirAll(chunkDir, 0o755); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.sessions[uploadID] = &uploadSession{
		UploadID:       uploadID,
		AssetID:        asset.ID,
		FileHash:       req.FileHash,
		Ext:            ext,
		Preset:         req.Preset,
		EncryptHLS:     req.EncryptHLS,
		GenerateSprite: req.GenerateSprite,
		Dir:            chunkDir,
		CreatedAt:      time.Now(),
	}
	s.mu.Unlock()

	return &InitUploadResponse{
		Mode:      "local_chunk",
		UploadID:  uploadID,
		ChunkSize: 5 * 1024 * 1024, // 5MB chunks
		Asset:     asset,
	}, nil
}

func (s *Service) SaveChunk(uploadID string, index int, r io.Reader) error {
	s.mu.Lock()
	sess, ok := s.sessions[uploadID]
	s.mu.Unlock()
	if !ok || sess.Dir == "" {
		return errors.New("upload session not found")
	}
	if index < 0 || index > 10000 {
		return errors.New("invalid chunk index")
	}
	chunkPath := filepath.Join(sess.Dir, fmt.Sprintf("chunk_%05d", index))
	f, err := os.Create(chunkPath)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

type CompleteUploadRequest struct {
	UploadID    string `json:"upload_id"`
	TotalChunks int    `json:"total_chunks"`
}

func (s *Service) CompleteUpload(ctx context.Context, req CompleteUploadRequest) (*domain.TranscodeJob, error) {
	s.mu.Lock()
	sess, ok := s.sessions[req.UploadID]
	if ok {
		delete(s.sessions, req.UploadID)
	}
	s.mu.Unlock()
	if !ok {
		return nil, errors.New("upload session not found or already completed")
	}

	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, sess.AssetID).Error; err != nil {
		return nil, err
	}

	// Merge local chunks and verify SHA256
	if sess.Dir != "" {
		defer os.RemoveAll(sess.Dir)
		if req.TotalChunks <= 0 {
			req.TotalChunks = 1
		}
		mergedPath := filepath.Join(sess.Dir, "merged"+sess.Ext)
		outFile, err := os.Create(mergedPath)
		if err != nil {
			return nil, err
		}
		hasher := sha256.New()
		mw := io.MultiWriter(outFile, hasher)
		var totalBytes int64
		for i := 0; i < req.TotalChunks; i++ {
			cf, err := os.Open(filepath.Join(sess.Dir, fmt.Sprintf("chunk_%05d", i)))
			if err != nil {
				outFile.Close()
				return nil, fmt.Errorf("missing chunk %d: %w", i, err)
			}
			n, err := io.Copy(mw, cf)
			cf.Close()
			if err != nil {
				outFile.Close()
				return nil, err
			}
			totalBytes += n
		}
		outFile.Close()

		actualHash := hex.EncodeToString(hasher.Sum(nil))
		if actualHash != sess.FileHash {
			return nil, fmt.Errorf("sha256 checksum mismatch: expected %s got %s", sess.FileHash, actualHash)
		}

		if err := s.store.PutFile(ctx, asset.SourceKey, mergedPath, "video/mp4"); err != nil {
			return nil, fmt.Errorf("store uploaded video: %w", err)
		}
		_ = s.db.WithContext(ctx).Model(&asset).Updates(map[string]any{
			"file_size":        totalBytes,
			"transcode_status": 1,
		}).Error
	} else {
		_ = s.db.WithContext(ctx).Model(&asset).Update("transcode_status", 1).Error
	}

	job := domain.TranscodeJob{
		AssetID:        asset.ID,
		Preset:         sess.Preset,
		EncryptHLS:     sess.EncryptHLS,
		GenerateSprite: sess.GenerateSprite,
		Status:         "pending",
		HWAccel:        s.cfg.Transcoder.HWAccel,
		MaxAttempts:    3,
	}
	if err := s.db.WithContext(ctx).Create(&job).Error; err != nil {
		return nil, err
	}

	s.notifyWorker()
	return &job, nil
}

func (s *Service) Retranscode(ctx context.Context, assetID int64, preset string, encryptHLS, generateSprite bool) (*domain.TranscodeJob, error) {
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, assetID).Error; err != nil {
		return nil, err
	}
	if preset == "" {
		preset = "auto_remux"
	}
	_ = s.db.WithContext(ctx).Model(&asset).Update("transcode_status", 1).Error
	job := domain.TranscodeJob{
		AssetID:        asset.ID,
		Preset:         preset,
		EncryptHLS:     encryptHLS,
		GenerateSprite: generateSprite,
		Status:         "pending",
		HWAccel:        s.cfg.Transcoder.HWAccel,
		MaxAttempts:    3,
	}
	if err := s.db.WithContext(ctx).Create(&job).Error; err != nil {
		return nil, err
	}
	s.notifyWorker()
	return &job, nil
}

func (s *Service) DeleteAsset(ctx context.Context, assetID int64) error {
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, assetID).Error; err != nil {
		return err
	}
	if asset.SourceKey != "" {
		_ = s.store.Delete(ctx, asset.SourceKey)
	}
	if asset.FileHash != "" {
		_ = s.store.DeletePrefix(ctx, filepath.ToSlash(filepath.Join("hls", asset.FileHash)))
	}
	_ = s.db.WithContext(ctx).Where("asset_id = ?", assetID).Delete(&domain.TranscodeJob{}).Error
	return s.db.WithContext(ctx).Delete(&asset).Error
}

func (s *Service) ListAssets(ctx context.Context) ([]domain.MediaAsset, error) {
	var items []domain.MediaAsset
	err := s.db.WithContext(ctx).Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *Service) ListJobs(ctx context.Context) ([]domain.TranscodeJob, error) {
	var items []domain.TranscodeJob
	err := s.db.WithContext(ctx).Order("created_at DESC").Limit(50).Find(&items).Error
	return items, err
}

func (s *Service) notifyWorker() {
	select {
	case s.wakeCh <- struct{}{}:
	default:
	}
}

// StartEmbeddedWorker processes pending transcode jobs asynchronously inside cmd/server (for single-binary deployments).
func (s *Service) StartEmbeddedWorker(ctx context.Context) {
	ticker := time.NewTicker(4 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wakeCh:
			s.processNextPending(ctx)
		case <-ticker.C:
			s.processNextPending(ctx)
		}
	}
}

func (s *Service) processNextPending(ctx context.Context) {
	var job domain.TranscodeJob
	if err := s.db.WithContext(ctx).Where("status = ?", "pending").Order("created_at ASC").First(&job).Error; err != nil {
		return
	}
	if err := s.ProcessJob(ctx, &job); err != nil {
		s.logger.Error("transcode job failed", "job_id", job.ID, "asset_id", job.AssetID, "err", err)
	}
}

func (s *Service) ProcessJob(ctx context.Context, job *domain.TranscodeJob) error {
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, job.AssetID).Error; err != nil {
		return err
	}

	now := time.Now()
	_ = s.db.WithContext(ctx).Model(job).Updates(map[string]any{
		"status":     "running",
		"started_at": now,
		"attempts":   job.Attempts + 1,
		"worker_id":  "embedded-worker",
	}).Error
	_ = s.db.WithContext(ctx).Model(&asset).Update("transcode_status", 2).Error

	workDir := filepath.Join(s.cfg.Transcoder.WorkDir, fmt.Sprintf("job_%d", job.ID))
	outDir := filepath.Join(workDir, "hls")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return s.failJob(job, &asset, err)
	}
	defer os.RemoveAll(workDir)

	// Resolve source file locally (either directly from local storage or downloaded from S3)
	inputPath, isLocal := s.store.LocalPath(asset.SourceKey)
	if !isLocal {
		rc, err := s.store.Open(ctx, asset.SourceKey)
		if err != nil {
			return s.failJob(job, &asset, fmt.Errorf("download source from storage: %w", err))
		}
		inputPath = filepath.Join(workDir, "input"+filepath.Ext(asset.SourceKey))
		f, err := os.Create(inputPath)
		if err != nil {
			rc.Close()
			return s.failJob(job, &asset, err)
		}
		_, copyErr := io.Copy(f, rc)
		f.Close()
		rc.Close()
		if copyErr != nil {
			return s.failJob(job, &asset, copyErr)
		}
	}

	lastBroadcast := -5
	opts := TranscodeOptions{
		Preset:         job.Preset,
		EncryptHLS:     job.EncryptHLS,
		GenerateSprite: job.GenerateSprite,
		GeneratePoster: true,
		OnProgress: func(pct int) {
			if pct-lastBroadcast >= 5 || pct == 100 {
				lastBroadcast = pct
				_ = s.db.WithContext(ctx).Model(job).Update("progress_pct", pct).Error
				s.broadcastProgress(ProgressEvent{
					JobID:       job.ID,
					AssetID:     asset.ID,
					Status:      "running",
					ProgressPct: pct,
				})
			}
		},
	}

	var keyID, keyCipher string
	if job.EncryptHLS {
		var rawKey []byte
		var ivHex string
		var err error
		keyID, rawKey, ivHex, err = generateHLSKey()
		if err != nil {
			return s.failJob(job, &asset, err)
		}
		keyCipher, err = EncryptKeyCipher(s.cfg.Security.PlaySignSecret, rawKey)
		if err != nil {
			return s.failJob(job, &asset, err)
		}
		opts.KeyURI = fmt.Sprintf("__OPENVOD_KEY__/%s", keyID)
		opts.KeyRaw = rawKey
		opts.IVHex = ivHex
	}

	out, err := s.transcoder.Transcode(ctx, inputPath, outDir, opts)
	if err != nil {
		return s.failJob(job, &asset, err)
	}

	// Upload all generated HLS outputs recursively (supports nested ABR variant folders like 1080p/, 720p/)
	hlsPrefix := filepath.ToSlash(filepath.Join("hls", asset.FileHash))
	if err := filepath.WalkDir(outDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(outDir, p)
		if err != nil {
			return err
		}
		key := hlsPrefix + "/" + filepath.ToSlash(rel)
		ct := contentTypeForExt(filepath.Ext(d.Name()))
		return s.store.PutFile(ctx, key, p, ct)
	}); err != nil {
		return s.failJob(job, &asset, fmt.Errorf("upload hls outputs: %w", err))
	}

	assetUpdates := map[string]any{
		"master_m3u8_key":  hlsPrefix + "/master.m3u8",
		"renditions":       domain.JSONMap{"variants": out.Renditions},
		"video_codec":      out.Probe.VideoCodec,
		"audio_codec":      out.Probe.AudioCodec,
		"width":            out.Probe.Width,
		"height":           out.Probe.Height,
		"duration_sec":     out.Probe.DurationSec,
		"transcode_status": 3,
	}
	if out.PosterPath != "" {
		assetUpdates["poster_key"] = hlsPrefix + "/poster.jpg"
	}
	if out.SpriteVTTPath != "" {
		assetUpdates["sprite_vtt_key"] = hlsPrefix + "/sprite.vtt"
		assetUpdates["sprite_img_key"] = hlsPrefix + "/sprite.jpg"
	}
	if keyID != "" {
		assetUpdates["hls_key_id"] = keyID
		assetUpdates["hls_key_cipher"] = keyCipher
	}
	if err := s.db.WithContext(ctx).Model(&asset).Updates(assetUpdates).Error; err != nil {
		return s.failJob(job, &asset, fmt.Errorf("update media_asset metadata: %w", err))
	}

	doneAt := time.Now()
	_ = s.db.WithContext(ctx).Model(job).Updates(map[string]any{
		"status":       "completed",
		"progress_pct": 100,
		"finished_at":  doneAt,
	}).Error
	s.broadcastProgress(ProgressEvent{JobID: job.ID, AssetID: asset.ID, Status: "completed", ProgressPct: 100})

	if asset.DeleteSourceAfterTranscode && asset.SourceKey != "" {
		_ = s.store.Delete(ctx, asset.SourceKey)
	}

	if s.plugins != nil {
		_, _ = s.plugins.RunHook(ctx, "transcode.completed", map[string]any{
			"asset_id":        asset.ID,
			"title":           asset.Title,
			"master_m3u8_key": hlsPrefix + "/master.m3u8",
			"duration_sec":    out.Probe.DurationSec,
		})
	}
	s.logger.Info("transcode completed", "job_id", job.ID, "asset_id", asset.ID, "encrypt_hls", job.EncryptHLS)
	return nil
}

func (s *Service) failJob(job *domain.TranscodeJob, asset *domain.MediaAsset, err error) error {
	now := time.Now()
	_ = s.db.Model(job).Updates(map[string]any{
		"status":        "failed",
		"error_message": err.Error(),
		"finished_at":   now,
	}).Error
	_ = s.db.Model(asset).Update("transcode_status", 4).Error
	s.broadcastProgress(ProgressEvent{JobID: job.ID, AssetID: asset.ID, Status: "failed", ProgressPct: int(job.ProgressPct)})
	return err
}

// RenderSignedPlaylist rewrites master.m3u8 (both single-variant and multi-variant ABR master playlists)
// so sub-playlists, AES-128 keys, and .ts segments carry short-lived HMAC signatures.
func (s *Service) RenderSignedPlaylist(ctx context.Context, assetID int64) (string, error) {
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, assetID).Error; err != nil {
		return "", err
	}
	if asset.MasterM3U8Key == "" {
		return "", errors.New("asset HLS playlist not ready")
	}
	return s.rewriteM3U8(ctx, &asset, asset.MasterM3U8Key)
}

// RenderSignedVariant serves a signed sub-variant playlist (e.g. 1080p/index.m3u8) for multi-bitrate ABR streams.
func (s *Service) RenderSignedVariant(ctx context.Context, assetID int64, variant string) (string, error) {
	if strings.Contains(variant, "..") || strings.Contains(variant, "/") || strings.Contains(variant, "\\") {
		return "", errors.New("invalid variant name")
	}
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).First(&asset, assetID).Error; err != nil {
		return "", err
	}
	variantKey := filepath.ToSlash(filepath.Join("hls", asset.FileHash, variant, "index.m3u8"))
	return s.rewriteM3U8(ctx, &asset, variantKey)
}

func (s *Service) rewriteM3U8(ctx context.Context, asset *domain.MediaAsset, playlistKey string) (string, error) {
	rc, err := s.store.Open(ctx, playlistKey)
	if err != nil {
		return "", err
	}
	defer rc.Close()

	basePrefix := filepath.ToSlash(filepath.Dir(playlistKey))
	var out strings.Builder
	scanner := bufio.NewScanner(rc)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "#EXT-X-KEY:") && strings.Contains(trimmed, "__OPENVOD_KEY__/") && asset.HLSKeyID != "" {
			keyEndpoint := strings.TrimRight(s.cfg.App.BaseURL, "/") + "/api/v1/public/hls/key/" + asset.HLSKeyID
			signedKeyURL := s.signer.SignURL(keyEndpoint)
			line = strings.ReplaceAll(line, "__OPENVOD_KEY__/"+asset.HLSKeyID, signedKeyURL)
		} else if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if strings.HasSuffix(trimmed, "/index.m3u8") {
				variantName := strings.TrimSuffix(trimmed, "/index.m3u8")
				varEndpoint := fmt.Sprintf("%s/api/v1/public/hls/variant/%d/%s",
					strings.TrimRight(s.cfg.App.BaseURL, "/"), asset.ID, variantName)
				line = s.signer.SignURL(varEndpoint)
			} else {
				segKey := basePrefix + "/" + trimmed
				segPublicURL := s.store.PublicURL(segKey)
				line = s.signer.SignURL(segPublicURL)
			}
		}
		out.WriteString(line + "\n")
	}
	return out.String(), scanner.Err()
}

// ServeHLSKey validates signature and returns the raw 16-byte AES-128 key for encrypted HLS playback.
func (s *Service) ServeHLSKey(ctx context.Context, keyID string, reqPath string, exp int64, sig string) ([]byte, error) {
	if !s.signer.Verify(reqPath, exp, sig) {
		return nil, errors.New("invalid or expired hls key signature")
	}
	var asset domain.MediaAsset
	if err := s.db.WithContext(ctx).Where("hls_key_id = ?", keyID).First(&asset).Error; err != nil {
		return nil, err
	}
	return DecryptKeyCipher(s.cfg.Security.PlaySignSecret, asset.HLSKeyCipher)
}

func contentTypeForExt(ext string) string {
	switch strings.ToLower(ext) {
	case ".m3u8":
		return "application/vnd.apple.mpegurl"
	case ".ts":
		return "video/mp2t"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".vtt":
		return "text/vtt"
	default:
		return "application/octet-stream"
	}
}

func randID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
