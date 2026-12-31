package httpapi

import (
	"encoding/json"
	"fmt"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/mailer"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/seo"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func mountAdminEditorialAndOpsRoutes(adm chi.Router, deps Dependencies, audit auditFunc) {
	// V1.2: Articles/News, Playback Error Reports, Guestbook Replies, Friend Links & Site Popup
	adm.Get("/articles", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Community.ListArticles(r.Context(), "", true, 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/articles", func(w http.ResponseWriter, r *http.Request) {
		var art domain.Article
		if err := json.NewDecoder(r.Body).Decode(&art); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.CreateArticle(r.Context(), &art); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "article.create", art.Slug, art.Title)
		writeJSON(w, http.StatusCreated, art)
	})
	adm.Put("/articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid article id")
			return
		}
		var patch domain.Article
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Community.UpdateArticle(r.Context(), id, &patch)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/articles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid article id")
			return
		}
		_ = deps.Community.DeleteArticle(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	adm.Get("/reports", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Community.ListReports(r.Context(), r.URL.Query().Get("status"), 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid report id")
			return
		}
		var body struct {
			Status    string `json:"status"`
			AdminNote string `json:"admin_note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		updated, err := deps.Community.ResolveReport(r.Context(), id, body.Status, body.AdminNote)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "report.resolve", strconv.FormatInt(id, 10), body.Status)
		writeJSON(w, http.StatusOK, updated)
	})

	adm.Get("/gbook", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Community.ListGuestbook(r.Context(), "", 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/gbook/{id}/reply", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid gbook id")
			return
		}
		var body struct {
			Reply  string `json:"reply"`
			Status string `json:"status"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		updated, err := deps.Community.ReplyGuestbook(r.Context(), id, body.Reply, body.Status)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/gbook/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid gbook id")
			return
		}
		_ = deps.Community.DeleteGuestbook(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	adm.Get("/links", func(w http.ResponseWriter, r *http.Request) {
		items, _ := deps.Community.ListFriendLinks(r.Context(), false)
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/links", func(w http.ResponseWriter, r *http.Request) {
		var link domain.FriendLink
		if err := json.NewDecoder(r.Body).Decode(&link); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.CreateFriendLink(r.Context(), &link); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, link)
	})
	adm.Delete("/links/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid link id")
			return
		}
		_ = deps.Community.DeleteFriendLink(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	adm.Get("/site/config", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name))
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/site/config", func(w http.ResponseWriter, r *http.Request) {
		var cfg community.SiteConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.SaveSiteConfig(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		if cfg.SiteName != "" {
			deps.Config.App.Name = cfg.SiteName
		}
		audit(r, "site.config.update", cfg.SiteName, cfg.SiteURL)
		writeJSON(w, http.StatusOK, deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name))
	})
	adm.Get("/app/config", func(w http.ResponseWriter, r *http.Request) {
		siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
		writeJSON(w, http.StatusOK, deps.Community.GetAppConfig(r.Context(), siteCfg.SiteName))
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/app/config", func(w http.ResponseWriter, r *http.Request) {
		var cfg community.AppClientConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.SaveAppConfig(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "app.config.update", cfg.AppName, cfg.LatestVersion)
		writeJSON(w, http.StatusOK, deps.Community.GetAppConfig(r.Context(), deps.Config.App.Name))
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/ops/data-replace", func(w http.ResponseWriter, r *http.Request) {
		var req catalog.DataReplaceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		res, err := deps.Catalog.DataReplace(r.Context(), req)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		if !req.DryRun {
			audit(r, "ops.data_replace", res.Table+"."+res.Field, fmt.Sprintf("updated=%d", res.Updated))
		}
		writeJSON(w, http.StatusOK, res)
	})

	adm.Get("/site/popup", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Community.GetSitePopup(r.Context()))
	})
	adm.Put("/site/popup", func(w http.ResponseWriter, r *http.Request) {
		var cfg community.SitePopupConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.SaveSitePopup(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "site.popup.update", cfg.Version, cfg.Title)
		writeJSON(w, http.StatusOK, cfg)
	})

	// V1.3: Member Groups, Point Ledger, Actor Profiles + TMDB Person Scrape, SEO Templates & Ops Maintenance
	adm.Get("/member-groups", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Commerce.ListMemberGroups(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/member-groups/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid group id")
			return
		}
		var patch domain.MemberGroup
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Commerce.UpdateMemberGroup(r.Context(), id, &patch)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "member_group.update", updated.Code, updated.Name)
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Get("/point-logs", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Commerce.ListPointLogs(r.Context(), 0, 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	// V1.4: Admin Member Management (MacCMS user/index + user/info)
	adm.Get("/users", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		groupID, _ := strconv.ParseInt(q.Get("group_id"), 10, 64)
		page, _ := strconv.Atoi(q.Get("page"))
		pageSize, _ := strconv.Atoi(q.Get("page_size"))
		var statusPtr *int16
		if st := strings.TrimSpace(q.Get("status")); st != "" {
			if v, err := strconv.Atoi(st); err == nil {
				s16 := int16(v)
				statusPtr = &s16
			}
		}
		res, err := deps.Identity.AdminListUsers(r.Context(), q.Get("q"), groupID, statusPtr, page, pageSize)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.Put("/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid user id")
			return
		}
		var in identity.AdminUpdateUserInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Identity.AdminUpdateUser(r.Context(), id, in)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "user.update", updated.Username, fmt.Sprintf("group=%d points=%d status=%d", updated.GroupID, updated.Points, updated.Status))
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Put("/users/{id}/status", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid user id")
			return
		}
		var body struct {
			Status int16 `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Identity.AdminSetUserStatus(r.Context(), id, body.Status); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "user.status", strconv.FormatInt(id, 10), fmt.Sprintf("status=%d", body.Status))
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": body.Status})
	})
	adm.Delete("/users/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid user id")
			return
		}
		if err := deps.Identity.AdminDeleteUser(r.Context(), id); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "user.delete", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	adm.Get("/actors", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Catalog.AdminListActors(r.Context(), r.URL.Query().Get("q"), 80)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/actors", func(w http.ResponseWriter, r *http.Request) {
		var a domain.Actor
		if err := json.NewDecoder(r.Body).Decode(&a); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		saved, err := deps.Catalog.UpsertActor(r.Context(), &a)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, saved)
	})
	adm.Delete("/actors/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid actor id")
			return
		}
		_ = deps.Catalog.DeleteActor(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Post("/actors/scrape-tmdb", func(w http.ResponseWriter, r *http.Request) {
		if deps.Scraper == nil {
			writeError(w, http.StatusBadRequest, 40001, "scraper disabled")
			return
		}
		var req struct {
			Name   string `json:"name"`
			APIKey string `json:"api_key"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		saved, err := deps.Scraper.ScrapeActor(r.Context(), req.Name, req.APIKey)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "actor.scrape_tmdb", saved.Name, strconv.FormatInt(saved.TMDBPersonID, 10))
		writeJSON(w, http.StatusOK, saved)
	})

	adm.Get("/seo/templates", func(w http.ResponseWriter, r *http.Request) {
		if deps.SEO == nil {
			writeJSON(w, http.StatusOK, seo.DefaultSEOTemplates())
			return
		}
		writeJSON(w, http.StatusOK, deps.SEO.LoadTemplates(r.Context()))
	})
	adm.Put("/seo/templates", func(w http.ResponseWriter, r *http.Request) {
		if deps.SEO == nil {
			writeError(w, http.StatusBadRequest, 40001, "seo disabled")
			return
		}
		var tpl seo.SEOTemplates
		if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.SEO.SaveTemplates(r.Context(), tpl); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "seo.templates.update", "seo", "updated variable SEO templates")
		writeJSON(w, http.StatusOK, tpl)
	})

	adm.Post("/ops/flush-hits", func(w http.ResponseWriter, r *http.Request) {
		flushed := 0
		if deps.Hits != nil {
			flushed = deps.Hits.Flush(r.Context())
		}
		audit(r, "ops.flush_hits", "hits_buffer", fmt.Sprintf("flushed=%d", flushed))
		writeJSON(w, http.StatusOK, map[string]any{"flushed_videos": flushed})
	})
	adm.Post("/ops/reindex-search", func(w http.ResponseWriter, r *http.Request) {
		var vids []domain.Video
		_ = deps.DB.Where("status = ?", domain.VideoStatusPublished).Find(&vids).Error
		indexed := 0
		if deps.Search != nil {
			for _, v := range vids {
				if err := deps.Search.IndexVideo(r.Context(), v); err == nil {
					indexed++
				}
			}
		}
		audit(r, "ops.reindex_search", "search", fmt.Sprintf("indexed=%d", indexed))
		writeJSON(w, http.StatusOK, map[string]any{"indexed": indexed})
	})
	adm.Post("/ops/purge-cache", func(w http.ResponseWriter, r *http.Request) {
		epoch := cache.BumpEpoch(r.Context(), deps.Cache)
		audit(r, "ops.purge_cache", "cache", "epoch="+epoch)
		writeJSON(w, http.StatusOK, map[string]any{"purged": true, "epoch": epoch})
	})
	adm.Get("/ops/metrics-summary", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Metrics.Summary(r.Context(), deps.DB))
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/smtp", func(w http.ResponseWriter, r *http.Request) {
		cfg := deps.Mailer.GetConfig(r.Context())
		hasPwd := cfg.Password != ""
		cfg.Password = ""
		writeJSON(w, http.StatusOK, map[string]any{"config": cfg, "has_password": hasPwd})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/smtp", func(w http.ResponseWriter, r *http.Request) {
		var cfg mailer.SMTPConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Mailer.SaveConfig(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "smtp.update", cfg.Host, fmt.Sprintf("enabled=%v verify_reg=%v", cfg.Enabled, cfg.RequireVerifyOnRegister))
		writeJSON(w, http.StatusOK, map[string]any{"saved": true})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/smtp/test", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ToEmail string `json:"to_email"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.ToEmail) == "" {
			writeError(w, http.StatusBadRequest, 40001, "请填写测试收件人邮箱")
			return
		}
		if err := deps.Mailer.SendHTML(r.Context(), body.ToEmail, "["+deps.Config.App.Name+"] SMTP 邮件连通性测试",
			"<p>恭喜！您的 OpenVOD CMS SMTP 邮件服务配置成功，已可正常发送注册验证码与找回密码邮件。</p>"); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sent": true})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/ops/backup", func(w http.ResponseWriter, r *http.Request) {
		format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
		if format == "" {
			format = "json"
		}
		ts := time.Now().Format("20060102-150405")
		if format == "sqlite" {
			if deps.Config.Database.Driver != "sqlite" {
				writeError(w, http.StatusBadRequest, 40001, "当前数据库非 SQLite，请使用 format=json 导出跨方言全量备份包")
				return
			}
			snapPath, cleanup, err := database.ExportSQLiteSnapshot(r.Context(), deps.DB)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			defer cleanup()
			raw, err := os.ReadFile(snapPath)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			audit(r, "ops.backup", "sqlite", fmt.Sprintf("bytes=%d", len(raw)))
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="openvod-backup-%s.db"`, ts))
			_, _ = w.Write(raw)
			return
		}
		raw, err := database.ExportJSONBackup(r.Context(), deps.DB, "2.2.0")
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "ops.backup", "json", fmt.Sprintf("bytes=%d", len(raw)))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="openvod-backup-%s.json"`, ts))
		_, _ = w.Write(raw)
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/ops/restore", func(w http.ResponseWriter, r *http.Request) {
		var raw []byte
		var err error
		if strings.Contains(r.Header.Get("Content-Type"), "multipart/form-data") {
			if err := r.ParseMultipartForm(64 << 20); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "解析上传备份文件失败")
				return
			}
			f, _, fErr := r.FormFile("file")
			if fErr != nil {
				writeError(w, http.StatusBadRequest, 40001, "请上传 JSON 备份文件 (file)")
				return
			}
			defer f.Close()
			raw, err = io.ReadAll(io.LimitReader(f, 64<<20))
		} else {
			raw, err = io.ReadAll(io.LimitReader(r.Body, 64<<20))
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, "读取备份数据失败")
			return
		}
		report, err := database.RestoreJSONBackup(r.Context(), deps.DB, raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		cache.BumpEpoch(r.Context(), deps.Cache)
		audit(r, "ops.restore", "json", fmt.Sprintf("source=%s videos=%d", report.SourceVersion, report.Restored["videos"]))
		writeJSON(w, http.StatusOK, report)
	})
}
