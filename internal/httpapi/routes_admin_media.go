package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/media"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func mountAdminMediaRoutes(adm chi.Router, deps Dependencies, audit auditFunc) {
	// MacCMS Collector Sources, Mappings & Async Jobs
	adm.Get("/collect/sources", func(w http.ResponseWriter, r *http.Request) {
		var sources []domain.CollectSource
		deps.DB.Order("id DESC").Find(&sources)
		writeJSON(w, http.StatusOK, map[string]any{"items": sources})
	})
	adm.Post("/collect/sources", func(w http.ResponseWriter, r *http.Request) {
		var src domain.CollectSource
		if err := json.NewDecoder(r.Body).Decode(&src); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
			return
		}
		if src.Name == "" || src.APIURL == "" {
			writeError(w, http.StatusBadRequest, 40001, "name and api_url are required")
			return
		}
		if src.Protocol == "" {
			src.Protocol = "maccms_json"
		}
		if src.RateLimitQPS <= 0 {
			src.RateLimitQPS = 5
		}
		if err := deps.DB.Create(&src).Error; err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "collect.source.create", src.Name, src.APIURL)
		writeJSON(w, http.StatusCreated, src)
	})
	adm.Put("/collect/sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var existing domain.CollectSource
		if err := deps.DB.First(&existing, id).Error; err != nil {
			writeError(w, http.StatusNotFound, 40401, "collect source not found")
			return
		}
		var patch domain.CollectSource
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
			return
		}
		if strings.TrimSpace(patch.Name) != "" {
			existing.Name = strings.TrimSpace(patch.Name)
		}
		if strings.TrimSpace(patch.APIURL) != "" {
			existing.APIURL = strings.TrimSpace(patch.APIURL)
		}
		if strings.TrimSpace(patch.Protocol) != "" {
			existing.Protocol = strings.TrimSpace(patch.Protocol)
		}
		if patch.RateLimitQPS > 0 {
			existing.RateLimitQPS = patch.RateLimitQPS
		}
		existing.CronExpr = strings.TrimSpace(patch.CronExpr)
		existing.IsEnabled = patch.IsEnabled
		if patch.SyncPolicy != nil {
			existing.SyncPolicy = patch.SyncPolicy
		}
		existing.UpdatedAt = time.Now()
		if err := deps.DB.Save(&existing).Error; err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "collect.source.update", existing.Name, existing.APIURL)
		writeJSON(w, http.StatusOK, existing)
	})
	adm.Post("/collect/test", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			APIURL      string `json:"api_url"`
			AttachParam string `json:"attach_param"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.APIURL) == "" {
			writeError(w, http.StatusBadRequest, 40001, "api_url is required")
			return
		}
		res, err := deps.Collector.TestSourceConnectivity(r.Context(), req.APIURL, req.AttachParam)
		if err != nil {
			writeError(w, http.StatusBadGateway, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.Delete("/collect/sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		_ = deps.DB.Where("collect_source_id = ?", id).Delete(&domain.CollectMapping{}).Error
		_ = deps.DB.Delete(&domain.CollectSource{}, id).Error
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Get("/collect/sources/{id}/remote-categories", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var src domain.CollectSource
		if err := deps.DB.First(&src, id).Error; err != nil {
			writeError(w, http.StatusNotFound, 40401, "collect source not found")
			return
		}
		attachParam := ""
		if src.SyncPolicy != nil {
			if v, ok := src.SyncPolicy["attach_param"].(string); ok {
				attachParam = v
			}
		}
		cats, err := deps.Collector.FetchRemoteCategoriesWithParam(r.Context(), src.APIURL, attachParam)
		if err != nil {
			writeError(w, http.StatusBadGateway, 50001, "拉取远端分类失败: "+err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": cats})
	})
	adm.Get("/collect/sources/{id}/mappings", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		items, err := deps.CollectorRunner.GetMappings(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/collect/sources/{id}/mappings", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var payload struct {
			Mappings []collector.MappingInput `json:"mappings"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.CollectorRunner.SaveMappings(r.Context(), id, payload.Mappings); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": len(payload.Mappings)})
	})
	adm.Post("/collect/sources/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var body struct {
			Hours        int    `json:"hours"`
			StartPage    int    `json:"start_page"`
			RemoteTypeID string `json:"remote_type_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		logRec, err := deps.CollectorRunner.StartAsyncWithCategory(r.Context(), id, body.Hours, body.StartPage, body.RemoteTypeID, "manual")
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, logRec)
	})
	adm.Post("/collect/run-all", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Hours int `json:"hours"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Hours <= 0 {
			body.Hours = 24
		}
		logs, err := deps.CollectorRunner.RunAllEnabled(r.Context(), body.Hours)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "collect.run_all", fmt.Sprintf("hours=%d", body.Hours), fmt.Sprintf("started=%d", len(logs)))
		writeJSON(w, http.StatusAccepted, map[string]any{"started": len(logs), "logs": logs})
	})
	adm.Post("/collect/sources/{id}/sync-categories", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		rep, err := deps.CollectorRunner.SyncMissingCategoriesAndMap(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusBadGateway, 50001, "一键同步分类失败: "+err.Error())
			return
		}
		audit(r, "collect.sync_categories", strconv.FormatInt(id, 10), fmt.Sprintf("created=%d mapped=%d", rep.CreatedCategories, rep.MappedCount))
		writeJSON(w, http.StatusOK, rep)
	})
	adm.Get("/collect/rules", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Collector.LoadGlobalRules(r.Context()))
	})
	adm.Put("/collect/rules", func(w http.ResponseWriter, r *http.Request) {
		var rules collector.CollectRules
		if err := json.NewDecoder(r.Body).Decode(&rules); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Collector.SaveGlobalRules(r.Context(), rules); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "collect.rules.update", "global_rules", fmt.Sprintf("filters=%d replaces=%d", len(rules.FilterKeywords), len(rules.ReplaceRules)))
		writeJSON(w, http.StatusOK, rules)
	})
	adm.Get("/collect/sources/{id}/browse", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var src domain.CollectSource
		if err := deps.DB.First(&src, id).Error; err != nil {
			writeError(w, http.StatusNotFound, 40401, "collect source not found")
			return
		}
		pg, _ := strconv.Atoi(r.URL.Query().Get("pg"))
		res, err := deps.Collector.BrowseRemote(r.Context(), src.APIURL, r.URL.Query().Get("wd"), r.URL.Query().Get("t"), pg)
		if err != nil {
			writeError(w, http.StatusBadGateway, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.Post("/collect/sources/{id}/cherry-pick", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var src domain.CollectSource
		if err := deps.DB.First(&src, id).Error; err != nil {
			writeError(w, http.StatusNotFound, 40401, "collect source not found")
			return
		}
		var req struct {
			IDs             []int64 `json:"ids"`
			LocalCategoryID int64   `json:"local_category_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		rep, err := deps.Collector.CherryPickIDs(r.Context(), src.APIURL, req.IDs, req.LocalCategoryID)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "collect.cherry_pick", src.Name, fmt.Sprintf("created=%d updated=%d", rep.Created, rep.Updated))
		writeJSON(w, http.StatusOK, rep)
	})
	adm.Post("/collect/sources/{id}/auto-map", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid source id")
			return
		}
		var src domain.CollectSource
		if err := deps.DB.First(&src, id).Error; err != nil {
			writeError(w, http.StatusNotFound, 40401, "collect source not found")
			return
		}
		attachParam := ""
		if src.SyncPolicy != nil {
			if v, ok := src.SyncPolicy["attach_param"].(string); ok {
				attachParam = v
			}
		}
		remote, err := deps.Collector.FetchRemoteCategoriesWithParam(r.Context(), src.APIURL, attachParam)
		if err != nil {
			writeError(w, http.StatusBadGateway, 50001, err.Error())
			return
		}
		local, _ := deps.Catalog.ListAllCategories(r.Context())
		mapped := collector.AutoMapCategories(remote, local)
		if err := deps.CollectorRunner.SaveMappings(r.Context(), id, mapped); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"mapped_count": len(mapped), "mappings": mapped})
	})
	adm.Post("/collect/logs/{logID}/cancel", func(w http.ResponseWriter, r *http.Request) {
		logID, ok := parseIDParam(r, "logID")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid log id")
			return
		}
		cancelled := deps.CollectorRunner.CancelJob(logID)
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": cancelled})
	})
	adm.Get("/collect/logs", func(w http.ResponseWriter, r *http.Request) {
		srcID, _ := strconv.ParseInt(r.URL.Query().Get("source_id"), 10, 64)
		logs, err := deps.CollectorRunner.ListLogs(r.Context(), srcID, 30)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": logs})
	})

	// Generic Admin Image Upload (Posters, Backdrops, Site Logo, Favicon, Article & Topic Covers)
	adm.Post("/upload/image", func(w http.ResponseWriter, r *http.Request) {
		if deps.Storage == nil {
			writeError(w, http.StatusBadRequest, 40001, "对象存储未初始化")
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "解析上传图片失败（单张不超过 8MB）")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, "请选择要上传的图片文件")
			return
		}
		defer file.Close()

		ext := strings.ToLower(filepath.Ext(hdr.Filename))
		allowedMIME := map[string]string{
			".jpg":  "image/jpeg",
			".jpeg": "image/jpeg",
			".png":  "image/png",
			".webp": "image/webp",
			".gif":  "image/gif",
			".svg":  "image/svg+xml",
			".ico":  "image/x-icon",
		}
		ct, ok := allowedMIME[ext]
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "仅支持 jpg / png / webp / gif / svg / ico 格式图片")
			return
		}
		raw, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if len(raw) == 0 || len(raw) > 8<<20 {
			writeError(w, http.StatusBadRequest, 40001, "图片大小需在 1B ~ 8MB 之间")
			return
		}
		rnd := make([]byte, 8)
		_, _ = rand.Read(rnd)
		key := fmt.Sprintf("images/%s/%s%s", time.Now().Format("200601"), hex.EncodeToString(rnd), ext)
		if err := deps.Storage.Put(r.Context(), key, bytes.NewReader(raw), ct); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, "图片保存失败: "+err.Error())
			return
		}
		url := deps.Storage.PublicURL(key)
		audit(r, "upload.image", key, fmt.Sprintf("bytes=%d", len(raw)))
		writeJSON(w, http.StatusCreated, map[string]any{"url": url, "key": key})
	})

	// Media Upload, Transcode Jobs & Real-Time SSE Progress Stream
	adm.Post("/media/upload/init", func(w http.ResponseWriter, r *http.Request) {
		var req media.InitUploadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		var uid *int64
		if c := identity.ClaimsFromContext(r.Context()); c != nil {
			uid = &c.UserID
		}
		res, err := deps.Media.InitUpload(r.Context(), uid, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.Put("/media/upload/{uploadID}/chunk", func(w http.ResponseWriter, r *http.Request) {
		uploadID := chi.URLParam(r, "uploadID")
		idx, _ := strconv.Atoi(r.URL.Query().Get("index"))
		if err := deps.Media.SaveChunk(uploadID, idx, r.Body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"chunk": idx, "received": true})
	})
	adm.Post("/media/upload/complete", func(w http.ResponseWriter, r *http.Request) {
		var req media.CompleteUploadRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		job, err := deps.Media.CompleteUpload(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, job)
	})
	adm.Get("/media/assets", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Media.ListAssets(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/media/assets/{id}/retranscode", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid asset id")
			return
		}
		var req struct {
			Preset         string `json:"preset"`
			EncryptHLS     bool   `json:"encrypt_hls"`
			GenerateSprite bool   `json:"generate_sprite"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		job, err := deps.Media.Retranscode(r.Context(), id, req.Preset, req.EncryptHLS, req.GenerateSprite)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusAccepted, job)
	})
	adm.Delete("/media/assets/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid asset id")
			return
		}
		if err := deps.Media.DeleteAsset(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "media.delete", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Get("/transcode/jobs", func(w http.ResponseWriter, r *http.Request) {
		jobs, err := deps.Media.ListJobs(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": jobs})
	})
	adm.Get("/transcode/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		ch, unsubscribe := deps.Media.SubscribeProgress()
		defer unsubscribe()

		_, _ = fmt.Fprint(w, "event: ready\ndata: {\"connected\":true}\n\n")
		flusher.Flush()

		ping := time.NewTicker(20 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case ev := <-ch:
				b, _ := json.Marshal(ev)
				_, _ = fmt.Fprintf(w, "event: progress\ndata: %s\n\n", string(b))
				flusher.Flush()
			case <-ping.C:
				_, _ = fmt.Fprint(w, ": heartbeat\n\n")
				flusher.Flush()
			}
		}
	})
}
