package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/theme"
	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
	"io"
	"net/http"
	"strconv"
	"time"
)

func mountAdminEcosystemRoutes(adm chi.Router, deps Dependencies, audit auditFunc) {
	// V1.0 GA: Redeem Cards & Ad Slots
	adm.Get("/cards", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Commerce.ListCards(r.Context(), 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/cards/generate", func(w http.ResponseWriter, r *http.Request) {
		var in commerce.GenerateCardsInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		cards, err := deps.Commerce.GenerateCards(r.Context(), in)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "cards.generate", in.CardType, fmt.Sprintf("count=%d value=%d", len(cards), in.Value))
		writeJSON(w, http.StatusCreated, map[string]any{"items": cards})
	})
	adm.Delete("/cards/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid card id")
			return
		}
		_ = deps.Commerce.DeleteCard(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})

	adm.Get("/ads", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Commerce.ListAdSlots(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Put("/ads/{slotKey}", func(w http.ResponseWriter, r *http.Request) {
		slotKey := chi.URLParam(r, "slotKey")
		var slot domain.AdSlot
		if err := json.NewDecoder(r.Body).Decode(&slot); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		slot.SlotKey = slotKey
		saved, err := deps.Commerce.UpsertAdSlot(r.Context(), slot)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "ads.update", slotKey, fmt.Sprintf("enabled=%v", saved.IsEnabled))
		writeJSON(w, http.StatusOK, saved)
	})

	// V1.0 GA + V1.6 Super-Admin RBAC: Admin 2FA (TOTP), Audit Logs & Multi-Admin Accounts
	adm.With(deps.Identity.RequireSuperAdmin).Get("/security/2fa/setup", func(w http.ResponseWriter, r *http.Request) {
		claims := identity.ClaimsFromContext(r.Context())
		res, err := deps.Identity.SetupTOTP(r.Context(), claims.UserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/security/2fa/enable", func(w http.ResponseWriter, r *http.Request) {
		claims := identity.ClaimsFromContext(r.Context())
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := deps.Identity.EnableTOTP(r.Context(), claims.UserID, body.Code); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "security.2fa.enable", claims.Username, "TOTP enabled")
		writeJSON(w, http.StatusOK, map[string]any{"enabled": true})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/security/2fa/disable", func(w http.ResponseWriter, r *http.Request) {
		claims := identity.ClaimsFromContext(r.Context())
		var body struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if err := deps.Identity.DisableTOTP(r.Context(), claims.UserID, body.Code); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "security.2fa.disable", claims.Username, "TOTP disabled")
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
	})
	adm.Put("/security/password", func(w http.ResponseWriter, r *http.Request) {
		claims := identity.ClaimsFromContext(r.Context())
		var body struct {
			OldPassword string `json:"old_password"`
			NewPassword string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Identity.ChangePassword(r.Context(), claims.UserID, body.OldPassword, body.NewPassword); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "security.password.change", claims.Username, "password updated")
		writeJSON(w, http.StatusOK, map[string]any{"updated": true})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/audit-logs", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Identity.ListAuditLogs(r.Context(), 80)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/admins", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Identity.ListAdminAccounts(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/admins", func(w http.ResponseWriter, r *http.Request) {
		var in identity.CreateAdminInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		u, err := deps.Identity.CreateAdminAccount(r.Context(), in)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "admin.create", u.Username, "role="+u.Role)
		writeJSON(w, http.StatusCreated, u)
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/admins/{id}/role", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid admin id")
			return
		}
		var body struct {
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		actor := identity.ClaimsFromContext(r.Context())
		updated, err := deps.Identity.UpdateAdminRole(r.Context(), actor.UserID, id, body.Role)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "admin.role_update", updated.Username, "role="+updated.Role)
		writeJSON(w, http.StatusOK, updated)
	})

	// Themes ZIP Upload, Activation & Visual Settings
	adm.Get("/themes", func(w http.ResponseWriter, r *http.Request) {
		var activeTheme any
		var activeSettings map[string]any
		var available []theme.Manifest
		if deps.Theme != nil {
			activeTheme = deps.Theme.ActiveManifest()
			activeSettings = deps.Theme.Settings()
			available = deps.Theme.ListAvailable()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"active":          activeTheme,
			"active_settings": activeSettings,
			"available":       available,
		})
	})
	adm.Post("/themes/upload", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "failed to parse zip upload")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, "missing file field")
			return
		}
		defer file.Close()
		buf, err := io.ReadAll(io.LimitReader(file, 32<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		manifest, err := deps.Theme.InstallFromZip(bytes.NewReader(buf), int64(len(buf)))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "theme.upload", manifest.ID, manifest.Version)
		writeJSON(w, http.StatusCreated, manifest)
	})
	adm.Post("/themes/{id}/activate", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		themeID := chi.URLParam(r, "id")
		if err := deps.Theme.SwitchTheme(themeID); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		_ = deps.DB.Model(&domain.ThemeRecord{}).Where("1 = 1").Update("is_active", false).Error
		var rec domain.ThemeRecord
		if err := deps.DB.First(&rec, "id = ?", themeID).Error; err == nil {
			_ = deps.DB.Model(&rec).Update("is_active", true).Error
			deps.Theme.ApplySettings(rec.SettingsValues)
		}
		audit(r, "theme.activate", themeID, "")
		writeJSON(w, http.StatusOK, map[string]any{"active_theme": themeID})
	})
	adm.Put("/themes/{id}/settings", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		themeID := chi.URLParam(r, "id")
		var values map[string]any
		if err := json.NewDecoder(r.Body).Decode(&values); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		deps.Theme.ApplySettings(values)
		var rec domain.ThemeRecord
		if err := deps.DB.First(&rec, "id = ?", themeID).Error; err == gorm.ErrRecordNotFound {
			m := deps.Theme.ActiveManifest()
			rec = domain.ThemeRecord{
				ID:             themeID,
				Name:           m.Name,
				Version:        m.Version,
				Engine:         m.Engine,
				Author:         m.Author,
				SettingsValues: domain.JSONMap(values),
				IsActive:       true,
				InstalledAt:    time.Now(),
			}
			_ = deps.DB.Create(&rec).Error
		} else if err == nil {
			_ = deps.DB.Model(&rec).Update("settings_values", domain.JSONMap(values)).Error
		}
		writeJSON(w, http.StatusOK, map[string]any{"settings": deps.Theme.Settings()})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/themes/{id}/files", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		files, err := deps.Theme.ListThemeFiles(chi.URLParam(r, "id"))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": files})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Get("/themes/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		themeID := chi.URLParam(r, "id")
		relPath := r.URL.Query().Get("path")
		content, err := deps.Theme.ReadThemeFile(themeID, relPath)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": relPath, "content": content})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/themes/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		if deps.Theme == nil {
			writeError(w, http.StatusBadRequest, 40001, "SSR theme engine is disabled")
			return
		}
		themeID := chi.URLParam(r, "id")
		var body struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Theme.WriteThemeFile(themeID, body.Path, body.Content); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "theme.edit_file", themeID+"/"+body.Path, fmt.Sprintf("bytes=%d", len(body.Content)))
		writeJSON(w, http.StatusOK, map[string]any{"saved": true, "path": body.Path})
	})

	// Goja Plugins Lifecycle & Official Plugin Store (v1.1)
	adm.Get("/store/plugins", func(w http.ResponseWriter, r *http.Request) {
		apps, err := deps.Plugins.ListStoreApps()
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": apps})
	})
	adm.Post("/store/plugins/{id}/install", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		m, err := deps.Plugins.InstallFromStore(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "plugin.store_install", m.ID, m.Version)
		writeJSON(w, http.StatusCreated, m)
	})

	adm.Get("/plugins", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"items": deps.Plugins.ListStates()})
	})
	adm.Delete("/plugins/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := deps.Plugins.UninstallPlugin(r.Context(), id); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "plugin.uninstall", id, "")
		writeJSON(w, http.StatusOK, map[string]any{"uninstalled": id})
	})
	adm.HandleFunc("/plugins/{id}/call/*", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		sub := chi.URLParam(r, "*")
		servePluginRoute(w, r, deps.Plugins, id, sub, false)
	})
	adm.Post("/plugins/upload", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "failed to parse plugin zip")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, "missing file field")
			return
		}
		defer file.Close()
		buf, err := io.ReadAll(io.LimitReader(file, 10<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		m, err := deps.Plugins.InstallFromZip(r.Context(), bytes.NewReader(buf), int64(len(buf)))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "plugin.upload", m.ID, m.Version)
		writeJSON(w, http.StatusCreated, m)
	})
	adm.Post("/plugins/{id}/toggle", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Plugins.SetEnabled(r.Context(), id, req.Enabled); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "plugin.toggle", id, fmt.Sprintf("enabled=%v", req.Enabled))
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "is_enabled": req.Enabled})
	})
	adm.Put("/plugins/{id}/config", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		var cfg map[string]any
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Plugins.UpdateConfig(r.Context(), id, cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": true})
	})

	// Comments Moderation & V1.4 Governance
	adm.Get("/comments", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Community.ListComments(r.Context(), nil, true)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/comments/{id}/approve", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid comment id")
			return
		}
		if err := deps.Community.ApproveComment(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "comment.approve", strconv.FormatInt(id, 10), "")
		writeJSON(w, http.StatusOK, map[string]any{"approved": id})
	})
	adm.Delete("/comments/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid comment id")
			return
		}
		_ = deps.Community.DeleteComment(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Get("/governance", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Community.GetGovernance(r.Context()))
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/governance", func(w http.ResponseWriter, r *http.Request) {
		var cfg community.GovernanceConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Community.SaveGovernance(r.Context(), cfg); err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "governance.update", "site", fmt.Sprintf("audit=%v allow_reg=%v maint=%v", cfg.CommentAudit, cfg.AllowRegister, cfg.MaintenanceMode))
		writeJSON(w, http.StatusOK, cfg)
	})

	// V1.1: Editorial Topics, Dead-Link Health Probe, Search Insights, Orders & System Settings
	adm.Get("/topics", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Catalog.ListTopics(r.Context(), true)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.Post("/topics", func(w http.ResponseWriter, r *http.Request) {
		var t domain.Topic
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.CreateTopic(r.Context(), &t); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "topic.create", t.Slug, t.Title)
		writeJSON(w, http.StatusCreated, t)
	})
	adm.Put("/topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid topic id")
			return
		}
		var t domain.Topic
		if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		updated, err := deps.Catalog.UpdateTopic(r.Context(), id, &t)
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	})
	adm.Delete("/topics/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid topic id")
			return
		}
		_ = deps.Catalog.DeleteTopic(r.Context(), id)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	})
	adm.Put("/topics/{id}/videos", func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseIDParam(r, "id")
		if !ok {
			writeError(w, http.StatusBadRequest, 40001, "invalid topic id")
			return
		}
		var body struct {
			VideoIDs []int64 `json:"video_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, 40001, "invalid json")
			return
		}
		if err := deps.Catalog.SetTopicVideos(r.Context(), id, body.VideoIDs); err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": len(body.VideoIDs)})
	})

	adm.Post("/health/probe", func(w http.ResponseWriter, r *http.Request) {
		if deps.Health == nil {
			writeError(w, http.StatusBadRequest, 40001, "health checker disabled")
			return
		}
		var body struct {
			Limit int `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		report, err := deps.Health.RunProbe(r.Context(), body.Limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "health.probe", "episodes", fmt.Sprintf("checked=%d dead=%d", report.CheckedTotal, report.DeadTotal))
		writeJSON(w, http.StatusOK, report)
	})
	adm.Get("/health/logs", func(w http.ResponseWriter, r *http.Request) {
		if deps.Health == nil {
			writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
			return
		}
		items, err := deps.Health.RecentLogs(r.Context(), 50)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})

	adm.Get("/analytics/searches", func(w http.ResponseWriter, r *http.Request) {
		hot, _ := deps.Catalog.ListHotSearches(r.Context(), 20)
		missing, _ := deps.Catalog.ListMissingSearches(r.Context(), 20)
		writeJSON(w, http.StatusOK, map[string]any{
			"hot":     hot,
			"missing": missing,
		})
	})

	adm.Get("/orders", func(w http.ResponseWriter, r *http.Request) {
		items, err := deps.Commerce.ListOrders(r.Context(), 0, 100)
		if err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Post("/orders/{orderNo}/mark-paid", func(w http.ResponseWriter, r *http.Request) {
		orderNo := chi.URLParam(r, "orderNo")
		settled, err := deps.Commerce.CompleteOrder(r.Context(), orderNo, "MANUAL-"+time.Now().Format("20060102150405"))
		if err != nil {
			writeError(w, http.StatusBadRequest, 40001, err.Error())
			return
		}
		audit(r, "order.mark_paid", orderNo, fmt.Sprintf("amount=%d", settled.AmountCents))
		writeJSON(w, http.StatusOK, settled)
	})

	adm.With(deps.Identity.RequireSuperAdmin).Get("/settings", func(w http.ResponseWriter, r *http.Request) {
		var rows []domain.SystemSetting
		_ = deps.DB.Order("group_name ASC, key_name ASC").Find(&rows).Error
		writeJSON(w, http.StatusOK, map[string]any{"items": rows})
	})
	adm.With(deps.Identity.RequireSuperAdmin).Put("/settings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			GroupName string `json:"group_name"`
			KeyName   string `json:"key_name"`
			Value     any    `json:"value"`
			IsSecret  bool   `json:"is_secret"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.GroupName == "" || req.KeyName == "" {
			writeError(w, http.StatusBadRequest, 40001, "group_name and key_name are required")
			return
		}
		rec := domain.SystemSetting{
			GroupName: req.GroupName,
			KeyName:   req.KeyName,
			ValueJSON: domain.JSONMap{"value": req.Value},
			IsSecret:  req.IsSecret,
			UpdatedAt: time.Now(),
		}
		if err := deps.DB.Save(&rec).Error; err != nil {
			writeError(w, http.StatusInternalServerError, 50001, err.Error())
			return
		}
		audit(r, "settings.update", req.GroupName+"."+req.KeyName, "")
		writeJSON(w, http.StatusOK, rec)
	})
}
