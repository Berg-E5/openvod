package httpapi

import (
	"encoding/json"
	"fmt"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/scraper"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"strconv"
)

func mountAdminCatalogRoutes(adm chi.Router, deps Dependencies, audit auditFunc) {
	adm.Get("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		var videoCount, epCount, assetCount, sourceCount, catCount, commentCount, danmakuCount, cardCount int64
		deps.DB.Model(&domain.Video{}).Count(&videoCount)
		deps.DB.Model(&domain.VideoEpisode{}).Count(&epCount)
		deps.DB.Model(&domain.MediaAsset{}).Count(&assetCount)
		deps.DB.Model(&domain.CollectSource{}).Count(&sourceCount)
		deps.DB.Model(&domain.Category{}).Count(&catCount)
		deps.DB.Model(&domain.Comment{}).Count(&commentCount)
		deps.DB.Model(&domain.Danmaku{}).Count(&danmakuCount)
		deps.DB.Model(&domain.RedeemCard{}).Where("used_by IS NULL").Count(&cardCount)

		var activeTheme any
		if deps.Theme != nil {
			activeTheme = deps.Theme.ActiveManifest()
		}
		cacheMode := "memory"
		if deps.Cache != nil {
			cacheMode = deps.Cache.Mode()
		}
		searchMode := "db"
		if deps.Search != nil {
			searchMode = deps.Search.Name()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"categories_total": catCount,
			"videos_total":     videoCount,
			"episodes_total":   epCount,
			"media_assets":     assetCount,
			"collect_sources":  sourceCount,
			"comments_total":   commentCount,
			"danmaku_total":    danmakuCount,
			"unused_cards":     cardCount,
			"cache_mode":       cacheMode,
			"search_mode":      searchMode,
			"active_theme":     activeTheme,
			"loaded_plugins":   deps.Plugins.ListManifests(),
		})
	})

	adm.Get("/dashboard/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		siteName := deps.Config.App.Name
		if deps.Community != nil {
			sc := deps.Community.GetSiteConfig(r.Context(), siteName)
			if sc.SiteName != "" {
				siteName = sc.SiteName
			}
		}
		activeThemeID := deps.Config.App.ActiveTheme
		if deps.Theme != nil {
			if m := deps.Theme.ActiveManifest(); m.ID != "" {
				activeThemeID = m.ID
			}
		}
		diag := deps.Catalog.BuildDashboardDiagnostics(r.Context(), siteName, activeThemeID)
		writeJSON(w, http.StatusOK, diag)
	})

	// Categories CRUD + V1.4 MacCMS-Grade Tree, Batch Inline Save, Transfer Data & Status Toggle
	adm.Get("/categories", func(w http.ResponseWriter, r *http.Request) {
		cats, err := deps.Catalog.ListAllCategories(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": cats})
	})
	adm.Get("/categories/tree", func(w http.ResponseWriter, r *http.Request) {
		tree, err := deps.Catalog.ListCategoryTree(r.Context(), r.URL.Query().Get("model_type"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": tree})
	})
	adm.Put("/categories/batch", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Items []catalog.CategoryInlinePatch `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		cnt, err := deps.Catalog.BatchUpdateCategories(r.Context(), body.Items)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "category.batch_update", fmt.Sprintf("count=%d", cnt), "")
		writeJSON(w, http.StatusOK, map[string]any{"updated": cnt})
	})
	adm.Post("/categories/transfer", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FromIDs  []int64 `json:"from_ids"`
			TargetID int64   `json:"target_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		moved, err := deps.Catalog.TransferCategoryData(r.Context(), body.FromIDs, body.TargetID)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "category.transfer", fmt.Sprintf("target=%d", body.TargetID), fmt.Sprintf("moved=%d", moved))
		writeJSON(w, http.StatusOK, map[string]any{"moved_videos": moved})
	})
	adm.Put("/categories/status", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			IDs       []int64 `json:"ids"`
			IsVisible bool    `json:"is_visible"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		affected, err := deps.Catalog.SetCategoriesStatus(r.Context(), body.IDs, body.IsVisible)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "category.batch_status", fmt.Sprintf("visible=%v", body.IsVisible), fmt.Sprintf("affected=%d", affected))
		writeJSON(w, http.StatusOK, map[string]any{"affected": affected})
	})
	adm.Post("/categories", func(w http.ResponseWriter, r *http.Request) {
		var cat domain.Category
		if err := json.NewDecoder(r.Body).Decode(&cat); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.CreateCategory(r.Context(), &cat); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "category.create", cat.Slug, cat.Name)
		writeJSON(w, http.StatusCreated, cat)
	})
	adm.Put("/categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid category id")
			return
		}
		var patch domain.Category
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Catalog.UpdateCategory(r.Context(), id, &patch)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/categories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid category id")
			return
		}
		if err := deps.Catalog.DeleteCategory(r.Context(), id); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "category.delete", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	// Videos, Episodes, Recycle Bin & Subtitle Upload
	adm.Get("/videos", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		catID, _ := strconv.ParseInt(q.Get("category_id"), 10, 64)
		srcID, _ := strconv.ParseInt(q.Get("source_id"), 10, 64)
		page, _ := strconv.Atoi(q.Get("page"))
		pageSize, _ := strconv.Atoi(q.Get("page_size"))
		recycle := q.Get("recycle") == "1" || q.Get("recycle") == "true"
		var statusPtr *int16
		if st := q.Get("status"); st != "" {
			if v, err := strconv.Atoi(st); err == nil {
				s16 := int16(v)
				statusPtr = &s16
			}
		}
		res, err := deps.Catalog.AdminListVideos(r.Context(), catalog.AdminVideoQuery{
			CategoryID: catID,
			Status:     statusPtr,
			SourceID:   srcID,
			PicFilter:  q.Get("pic"),
			Sort:       q.Get("sort"),
			Recycle:    recycle,
			Keyword:    q.Get("q"),
			Page:       page,
			PageSize:   pageSize,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":         res.Items,
			"pagination":    res.Pagination,
			"recycle_count": deps.Catalog.RecycleBinCount(r.Context()),
		})
	})
	adm.Post("/videos", func(w http.ResponseWriter, r *http.Request) {
		var v domain.Video
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.CreateVideo(r.Context(), &v); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if deps.Search != nil {
			_ = deps.Search.IndexVideo(r.Context(), v)
		}
		if v.Status == domain.VideoStatusPublished && deps.Plugins != nil {
			_, _ = deps.Plugins.RunHook(r.Context(), "video.after_publish", map[string]any{"id": v.ID, "slug": v.Slug, "title": v.Title})
		}
		audit(r, "video.create", v.Slug, v.Title)
		writeJSON(w, http.StatusCreated, v)
	})
	adm.Get("/videos/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		v, err := deps.Catalog.AdminGetVideo(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, 40401, "video not found")
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	adm.Put("/videos/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		var in catalog.UpdateVideoInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Catalog.UpdateVideo(r.Context(), id, in)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if deps.Search != nil {
			_ = deps.Search.IndexVideo(r.Context(), *updated)
		}
		if updated.Status == domain.VideoStatusPublished && deps.Plugins != nil {
			_, _ = deps.Plugins.RunHook(r.Context(), "video.after_publish", map[string]any{"id": updated.ID, "slug": updated.Slug, "title": updated.Title})
		}
		audit(r, "video.update", strconv.FormatInt(id, 10), updated.Title)
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Post("/videos/{id}/scrape-tmdb", func(w http.ResponseWriter, r *http.Request) {
		if deps.Scraper == nil {
			writeError(w, http.StatusBadRequest, 40001, "scraper disabled")
			return
		}
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		var req scraper.ScrapeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		updated, err := deps.Scraper.ScrapeVideo(r.Context(), id, req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if deps.Search != nil {
			_ = deps.Search.IndexVideo(r.Context(), *updated)
		}
		audit(r, "video.scrape_tmdb", strconv.FormatInt(id, 10), updated.TMDBID)
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/videos/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		if err := deps.Catalog.DeleteVideo(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		if deps.Search != nil {
			_ = deps.Search.DeleteVideo(r.Context(), id)
		}
		audit(r, "video.delete", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Post("/videos/batch", func(w http.ResponseWriter, r *http.Request) {
		var req catalog.BatchVideoRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		affected, err := deps.Catalog.BatchUpdateVideos(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "video.batch."+req.Action, fmt.Sprintf("count=%d", len(req.IDs)), fmt.Sprintf("affected=%d", affected))
		writeJSON(w, http.StatusOK, map[string]any{"affected": affected})
	})
	adm.Post("/videos/restore", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []int64 `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		restored, err := deps.Catalog.RestoreVideos(r.Context(), req.IDs)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "video.restore", fmt.Sprintf("count=%d", len(req.IDs)), fmt.Sprintf("restored=%d", restored))
		writeJSON(w, http.StatusOK, map[string]any{"restored": restored})
	})
	adm.Post("/videos/purge", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			IDs []int64 `json:"ids"`
			All bool    `json:"all"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		purged, err := deps.Catalog.PurgeVideos(r.Context(), req.IDs, req.All)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "video.purge", fmt.Sprintf("all=%v", req.All), fmt.Sprintf("purged=%d", purged))
		writeJSON(w, http.StatusOK, map[string]any{"purged": purged})
	})
	adm.Post("/videos/batch-by-filter", func(w http.ResponseWriter, r *http.Request) {
		var req catalog.BatchByFilterRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		res, err := deps.Catalog.BatchUpdateVideosByFilter(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if !req.DryRun {
			audit(r, "video.batch_filter."+req.Action, fmt.Sprintf("matched=%d", res.Matched), fmt.Sprintf("affected=%d", res.Affected))
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.Get("/videos/duplicates", func(w http.ResponseWriter, r *http.Request) {
		groups, err := deps.Catalog.FindDuplicateVideos(r.Context(), 50)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": groups})
	})
	adm.Post("/videos/merge", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			KeepID  int64   `json:"keep_id"`
			DropIDs []int64 `json:"drop_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		rep, err := deps.Catalog.MergeDuplicateVideos(r.Context(), req.KeepID, req.DropIDs)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "video.merge_duplicates", strconv.FormatInt(req.KeepID, 10), fmt.Sprintf("merged=%d moved_eps=%d", rep.MergedVideos, rep.MovedEpisodes))
		writeJSON(w, http.StatusOK, rep)
	})
	adm.Get("/videos/{id}/downloads", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		items, err := deps.Catalog.ListVideoDownloads(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/videos/{id}/downloads", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		var body struct {
			Items []domain.VideoDownload `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.SaveVideoDownloads(r.Context(), id, body.Items); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": len(body.Items)})
	})

	adm.Get("/videos/{id}/episodes", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		lines, err := deps.Catalog.AdminGetVideoEpisodes(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"play_lines": lines})
	})
	adm.Put("/videos/{id}/episodes", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid video id")
			return
		}
		var req catalog.SaveEpisodesRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.SaveVideoEpisodes(r.Context(), id, req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": true})
	})
	adm.Post("/episodes/{id}/subtitles", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid episode id")
			return
		}
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid multipart upload")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, "missing subtitle file")
			return
		}
		defer file.Close()
		raw, err := io.ReadAll(io.LimitReader(file, 4<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		track, err := deps.Media.UploadSubtitle(r.Context(), id, r.FormValue("lang"), r.FormValue("label"), hdr.Filename, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, track)
	})

	// Play Sources CRUD
	adm.Get("/play-sources", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Catalog.ListPlaySources(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/play-sources", func(w http.ResponseWriter, r *http.Request) {
		var src domain.PlaySource
		if err := json.NewDecoder(r.Body).Decode(&src); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.CreatePlaySource(r.Context(), &src); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, src)
	})
	adm.Put("/play-sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid play source id")
			return
		}
		var patch domain.PlaySource
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Catalog.UpdatePlaySource(r.Context(), id, &patch)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/play-sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid play source id")
			return
		}
		if err := deps.Catalog.DeletePlaySource(r.Context(), id); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Post("/play-sources/batch", func(w http.ResponseWriter, r *http.Request) {
		var req catalog.BatchPlaySourcesRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		affected, err := deps.Catalog.BatchPlaySources(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "play_source.batch."+req.Action, fmt.Sprintf("count=%d", len(req.IDs)), fmt.Sprintf("affected=%d", affected))
		writeJSON(w, http.StatusOK, map[string]any{"affected": affected})
	})
	adm.Put("/play-sources/sort", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Items []catalog.PlaySourceSortItem `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Catalog.SavePlaySourcesSort(r.Context(), body.Items)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "play_source.sort", fmt.Sprintf("updated=%d", updated), "")
		writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
	})
	adm.Post("/play-sources/smart-optimize", func(w http.ResponseWriter, r *http.Request) {
		var req catalog.SmartOptimizePlaySourcesRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		rep, err := deps.Catalog.SmartOptimizePlaySources(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "play_source.smart_optimize", fmt.Sprintf("total=%d", rep.Total), fmt.Sprintf("renamed=%d healthy=%d dead=%d", rep.Renamed, rep.Healthy, rep.Dead))
		writeJSON(w, http.StatusOK, rep)
	})
}
