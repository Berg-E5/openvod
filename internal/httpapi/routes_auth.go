package httpapi

import (
	"encoding/json"
	"errors"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strings"
)

func mountAuthAndMemberRoutes(api chi.Router, deps Dependencies, authRateLimit func(http.Handler) http.Handler) {
	// --- Setup Wizard API ---
	api.Route("/setup", func(setup chi.Router) {
		setup.Get("/status", func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, deps.Identity.SetupStatus(r.Context()))
		})
		setup.Post("/test-db", func(w http.ResponseWriter, r *http.Request) {
			var req identity.TestDBRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			if err := deps.Identity.TestDB(req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"connected": true})
		})
		setup.Post("/install", func(w http.ResponseWriter, r *http.Request) {
			var req identity.InstallRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			res, err := deps.Identity.Install(r.Context(), req)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})
	})

	// --- Auth API (Protected by strict brute-force rate limit) ---
	api.Route("/auth", func(auth chi.Router) {
		auth.Get("/config", func(w http.ResponseWriter, r *http.Request) {
			gov := deps.Community.GetGovernance(r.Context())
			smtpEnabled := false
			verifyRequired := false
			if deps.Mailer != nil {
				sc := deps.Mailer.GetConfig(r.Context())
				smtpEnabled = sc.Enabled
				verifyRequired = sc.Enabled && sc.RequireVerifyOnRegister
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"allow_register":        gov.AllowRegister,
				"smtp_enabled":          smtpEnabled,
				"email_verify_required": verifyRequired,
			})
		})

		auth.With(authRateLimit).Post("/send-code", func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Email   string `json:"email"`
				Purpose string `json:"purpose"` // register | reset_password
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			if req.Purpose == "" {
				req.Purpose = "register"
			}
			if err := deps.Identity.SendEmailCode(r.Context(), deps.Cache, deps.Mailer, req.Email, req.Purpose); err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"sent": true})
		})

		auth.With(authRateLimit).Post("/reset-password", func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Email       string `json:"email"`
				Code        string `json:"code"`
				NewPassword string `json:"new_password"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			if err := deps.Identity.ResetPasswordWithEmailCode(r.Context(), deps.Cache, req.Email, req.Code, req.NewPassword); err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"reset": true})
		})

		auth.With(authRateLimit).Post("/register", func(w http.ResponseWriter, r *http.Request) {
			if !deps.Community.GetGovernance(r.Context()).AllowRegister {
				writeError(w, http.StatusForbidden, 40301, "站点已暂时关闭新会员注册")
				return
			}
			var req identity.RegisterRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			if deps.Mailer != nil {
				sc := deps.Mailer.GetConfig(r.Context())
				if sc.Enabled && sc.RequireVerifyOnRegister {
					if err := deps.Identity.VerifyAndConsumeEmailCode(r.Context(), deps.Cache, req.Email, "register", req.EmailCode); err != nil {
						writeError(w, http.StatusBadRequest, 40001, err.Error())
						return
					}
				}
			}
			res, err := deps.Identity.Register(r.Context(), req, r.RemoteAddr)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, res)
		})

		auth.With(authRateLimit).Post("/login", func(w http.ResponseWriter, r *http.Request) {
			var req identity.LoginRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
				return
			}
			res, err := deps.Identity.Login(r.Context(), req, r.RemoteAddr)
			if err != nil {
				code := 40101
				if errors.Is(err, identity.ErrTOTPRequired) {
					code = 40102
				}
				writeError(w, http.StatusUnauthorized, code, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})

		auth.With(deps.Identity.RequireAuth).Post("/refresh", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			res, err := deps.Identity.RefreshToken(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusUnauthorized, 40101, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})

		auth.With(deps.Identity.RequireAdmin).Get("/me", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			user, err := deps.Identity.GetUserByID(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusUnauthorized, 40101, "user not found")
				return
			}
			writeJSON(w, http.StatusOK, user)
		})
	})

	// --- Authenticated Member Center (/api/v1/me/*) ---
	api.Route("/me", func(me chi.Router) {
		me.Use(deps.Identity.RequireAuth)

		me.Get("/", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			user, err := deps.Identity.GetUserByID(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusNotFound, 40401, "user not found")
				return
			}
			grp := deps.Commerce.ResolveUserGroup(r.Context(), user)
			writeJSON(w, http.StatusOK, map[string]any{
				"id":            user.ID,
				"username":      user.Username,
				"email":         user.Email,
				"nickname":      user.Nickname,
				"role":          user.Role,
				"group_id":      user.GroupID,
				"group":         grp,
				"vip_level":     user.VIPLevel,
				"vip_expire_at": user.VIPExpireAt,
				"points":        user.Points,
				"invite_code":   user.InviteCode,
			})
		})

		me.Get("/point-logs", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			items, err := deps.Commerce.ListPointLogs(r.Context(), claims.UserID, 50)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		me.Post("/upgrade-group", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			var body struct {
				GroupID int64  `json:"group_id"`
				Cycle   string `json:"cycle"` // day | week | month | year
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.GroupID <= 0 {
				writeError(w, http.StatusBadRequest, 40001, "group_id is required")
				return
			}
			cycle := strings.TrimSpace(body.Cycle)
			if cycle == "" {
				cycle = "month"
			}
			res, err := deps.Commerce.UpgradeGroupWithPointsCycle(r.Context(), claims.UserID, body.GroupID, cycle)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})

		me.Post("/unlock-points/{videoID}", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			vid, ok := parseIDParam(r, "videoID")
			if !ok {
				writeError(w, http.StatusBadRequest, 40001, "invalid video id")
				return
			}
			bal, err := deps.Commerce.UnlockVideoWithPoints(r.Context(), claims.UserID, vid)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"unlocked": true, "video_id": vid, "balance": bal})
		})

		me.Post("/redeem", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			var req struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json")
				return
			}
			res, err := deps.Commerce.RedeemCard(r.Context(), claims.UserID, req.Code)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})

		me.Get("/histories", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			items, err := deps.Community.ListHistories(r.Context(), claims.UserID, 30)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		me.Put("/histories", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			var in community.UpsertHistoryInput
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json")
				return
			}
			if err := deps.Community.UpsertHistory(r.Context(), claims.UserID, in); err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"saved": true})
		})

		me.Get("/favorites", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			items, err := deps.Community.ListFavorites(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		})

		me.Post("/favorites/{videoID}", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			vid, ok := parseIDParam(r, "videoID")
			if !ok {
				writeError(w, http.StatusBadRequest, 40001, "invalid video id")
				return
			}
			if err := deps.Community.AddFavorite(r.Context(), claims.UserID, vid); err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"favorited": true})
		})

		me.Delete("/favorites/{videoID}", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			vid, ok := parseIDParam(r, "videoID")
			if !ok {
				writeError(w, http.StatusBadRequest, 40001, "invalid video id")
				return
			}
			_ = deps.Community.RemoveFavorite(r.Context(), claims.UserID, vid)
			writeJSON(w, http.StatusOK, map[string]any{"favorited": false})
		})

		// V1.1: Daily Check-in, Referral Growth Summary & Online Orders / TVOD
		me.Get("/growth", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			summary, err := deps.Commerce.GetGrowthSummary(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, summary)
		})
		me.Post("/checkin", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			res, err := deps.Commerce.DailyCheckin(r.Context(), claims.UserID)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, res)
		})
		me.Get("/orders", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			items, err := deps.Commerce.ListOrders(r.Context(), claims.UserID, 30)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		})
		me.Post("/orders", func(w http.ResponseWriter, r *http.Request) {
			claims := identity.ClaimsFromContext(r.Context())
			var in commerce.CreateOrderInput
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, 40001, "invalid json")
				return
			}
			order, err := deps.Commerce.CreateOrder(r.Context(), claims.UserID, in)
			if err != nil {
				writeError(w, http.StatusBadRequest, 40001, err.Error())
				return
			}
			writeJSON(w, http.StatusCreated, order)
		})
	})
}
