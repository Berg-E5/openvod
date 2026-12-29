package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/embedfs"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/mailer"
	"github.com/Berg-E5/openvod/internal/infra/metrics"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/healthcheck"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/media"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/modules/scraper"
	"github.com/Berg-E5/openvod/internal/modules/search"
	"github.com/Berg-E5/openvod/internal/modules/seo"
	"github.com/Berg-E5/openvod/internal/modules/watchparty"
	"github.com/Berg-E5/openvod/internal/plugin"
	"github.com/Berg-E5/openvod/internal/theme"
	"gorm.io/gorm"
)

type Dependencies struct {
	Config          *config.Config
	DB              *gorm.DB
	Cache           cache.Store
	Search          search.Engine
	Signer          *security.URLSigner
	Identity        *identity.Service
	Catalog         *catalog.Service
	Hits            *catalog.HitsBuffer
	Playback        *playback.Service
	Collector       *collector.Service
	CollectorRunner *collector.Runner
	M3U8Proxy       *collector.M3U8Proxy
	Media           *media.Service
	Community       *community.Service
	Commerce        *commerce.Service
	Scraper         *scraper.TMDBService
	SEO             *seo.Service
	Health          *healthcheck.Service
	WatchParty      *watchparty.Hub
	Theme           *theme.Engine
	Plugins         *plugin.Manager
	Mailer          *mailer.Service
	Metrics         *metrics.Registry
}

func requestBaseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "localhost:8080"
	}
	return scheme + "://" + host
}

func servePluginRoute(w http.ResponseWriter, r *http.Request, pm *plugin.Manager, pluginID, subPath string, isPublic bool) {
	if pm == nil {
		writeError(w, http.StatusNotFound, 40401, "plugin engine disabled")
		return
	}
	qMap := make(map[string]string, len(r.URL.Query()))
	for k, vals := range r.URL.Query() {
		if len(vals) > 0 {
			qMap[k] = vals[0]
		}
	}
	var bodyMap map[string]any
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
		_ = json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&bodyMap)
	}
	resp, err := pm.InvokeRoute(r.Context(), pluginID, isPublic, plugin.RouteRequest{
		Method: r.Method,
		Path:   "/" + strings.TrimPrefix(subPath, "/"),
		Query:  qMap,
		Body:   bodyMap,
	})
	if err != nil {
		writeError(w, http.StatusNotFound, 40401, err.Error())
		return
	}
	w.Header().Set("Content-Type", resp.ContentType)
	w.WriteHeader(resp.Status)
	if str, ok := resp.Body.(string); ok && !strings.Contains(resp.ContentType, "json") {
		_, _ = w.Write([]byte(str))
		return
	}
	_ = json.NewEncoder(w).Encode(resp.Body)
}

type envelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{
		Code:    0,
		Message: "ok",
		Data:    data,
	})
}

func writeError(w http.ResponseWriter, status int, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{
		Code:    code,
		Message: msg,
	})
}

func parseIDParam(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	return id, err == nil && id > 0
}

func NewRouter(deps Dependencies) http.Handler {
	if deps.Metrics == nil {
		deps.Metrics = metrics.NewRegistry()
	}
	if deps.Mailer == nil && deps.DB != nil {
		deps.Mailer = mailer.NewService(deps.DB)
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(deps.Metrics.Middleware)
	r.Use(security.SecurityHeaders)

	// Gzip compression for HTML/JSON/CSS/JS while bypassing streaming SSE & WebSocket endpoints
	gzipMW := middleware.Compress(5)
	r.Use(func(next http.Handler) http.Handler {
		compressed := gzipMW(next)
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			p := req.URL.Path
			if strings.HasSuffix(p, "/events") || strings.HasSuffix(p, "/ws") || strings.Contains(strings.ToLower(req.Header.Get("Upgrade")), "websocket") {
				next.ServeHTTP(w, req)
				return
			}
			compressed.ServeHTTP(w, req)
		})
	})

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   deps.Config.Security.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	apiRateLimit := security.RateLimitMiddleware(deps.Cache, "api", deps.Config.Security.RateLimitPerMinute, time.Minute)
	authRateLimit := security.RateLimitMiddleware(deps.Cache, "auth", deps.Config.Security.AuthLimitPerMinute, time.Minute)
	ugcRateLimit := security.RateLimitMiddleware(deps.Cache, "ugc", 30, time.Minute)

	audit := func(r *http.Request, action, target, detail string) {
		if c := identity.ClaimsFromContext(r.Context()); c != nil {
			deps.Identity.RecordAudit(r.Context(), c.UserID, c.Username, action, target, r.RemoteAddr, detail)
		}
	}

	// 1. Unified REST API (/api/v1)
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(apiRateLimit)

		api.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			cacheMode := "memory"
			if deps.Cache != nil {
				cacheMode = deps.Cache.Mode()
			}
			searchMode := "db"
			if deps.Search != nil {
				searchMode = deps.Search.Name()
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"app":     deps.Config.App.Name,
				"version": "1.7.0",
				"env":     deps.Config.App.Env,
				"ssr":     deps.Config.App.EnableSSR,
				"db":      deps.Config.Database.Driver,
				"cache":   cacheMode,
				"search":  searchMode,
				"storage": deps.Config.Storage.Driver,
				"status":  "healthy",
			})
		})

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

		// --- Public ViewModel, Signed ABR HLS, M3U8 Proxy, Danmaku & Comments ---
		api.Route("/public", func(pub chi.Router) {
			pub.Get("/bootstrap", func(w http.ResponseWriter, r *http.Request) {
				if cached, ok := cache.GetVersioned(r.Context(), deps.Cache, "api:bootstrap"); ok {
					deps.Metrics.IncCacheHit()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("X-OpenVOD-Cache", "HIT")
					_, _ = w.Write([]byte(cached))
					return
				}
				deps.Metrics.IncCacheMiss()
				view, err := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				links, _ := deps.Community.ListFriendLinks(r.Context(), true)
				raw, _ := json.Marshal(envelope{
					Code: 0, Message: "ok",
					Data: map[string]any{
						"site_name":  view.SiteName,
						"categories": view.Categories,
						"theme":      view.Theme,
						"ads":        deps.Commerce.ActiveAdMap(r.Context()),
						"links":      links,
						"popup":      deps.Community.GetSitePopup(r.Context()),
					},
				})
				cache.SetVersioned(r.Context(), deps.Cache, "api:bootstrap", string(raw), 60*time.Second)
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("X-OpenVOD-Cache", "MISS")
				_, _ = w.Write(raw)
			})

			pub.Get("/home", func(w http.ResponseWriter, r *http.Request) {
				if cached, ok := cache.GetVersioned(r.Context(), deps.Cache, "api:home"); ok {
					deps.Metrics.IncCacheHit()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("X-OpenVOD-Cache", "HIT")
					_, _ = w.Write([]byte(cached))
					return
				}
				deps.Metrics.IncCacheMiss()
				view, err := deps.Catalog.Home(r.Context())
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				raw, _ := json.Marshal(envelope{Code: 0, Message: "ok", Data: view})
				cache.SetVersioned(r.Context(), deps.Cache, "api:home", string(raw), 45*time.Second)
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("X-OpenVOD-Cache", "MISS")
				_, _ = w.Write(raw)
			})

			pub.Get("/videos", func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				year, _ := strconv.Atoi(q.Get("year"))
				page, _ := strconv.Atoi(q.Get("page"))
				pageSize, _ := strconv.Atoi(q.Get("page_size"))

				res, err := deps.Catalog.ListVideos(r.Context(), catalog.VideoQuery{
					CategorySlug: q.Get("category"),
					Genre:        q.Get("genre"),
					Region:       q.Get("region"),
					Year:         year,
					Letter:       q.Get("letter"),
					Keyword:      q.Get("q"),
					Sort:         q.Get("sort"),
					Page:         page,
					PageSize:     pageSize,
				})
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, res)
			})

			pub.Get("/videos/{slug}", func(w http.ResponseWriter, r *http.Request) {
				slug := chi.URLParam(r, "slug")
				detail, err := deps.Catalog.GetVideoDetail(r.Context(), slug)
				if err != nil {
					writeError(w, http.StatusNotFound, 40401, "video not found")
					return
				}
				if deps.Hits != nil {
					deps.Hits.Record(detail.Video.ID)
				}
				writeJSON(w, http.StatusOK, detail)
			})

			pub.Get("/play/{episodeID}", func(w http.ResponseWriter, r *http.Request) {
				epID, ok := parseIDParam(r, "episodeID")
				if !ok {
					writeError(w, http.StatusBadRequest, 40001, "invalid episode id")
					return
				}
				var viewer *domain.User
				if c := deps.Identity.OptionalClaims(r); c != nil {
					viewer, _ = deps.Identity.GetUserByID(r.Context(), c.UserID)
				}
				manifest, err := deps.Playback.ResolvePlaybackForUser(r.Context(), epID, viewer)
				if err != nil {
					if errors.Is(err, playback.ErrVIPRequired) {
						writeError(w, http.StatusForbidden, 40302, err.Error())
						return
					}
					if errors.Is(err, playback.ErrTVODRequired) {
						writeError(w, http.StatusPaymentRequired, 40303, err.Error())
						return
					}
					writeError(w, http.StatusNotFound, 40401, "episode not found")
					return
				}
				if deps.Hits != nil {
					deps.Hits.Record(manifest.VideoID)
				}
				writeJSON(w, http.StatusOK, manifest)
			})

			// Dynamic HMAC-signed Master Playlist & Multi-Variant ABR Playlist
			pub.Get("/hls/playlist/{assetID}", func(w http.ResponseWriter, r *http.Request) {
				assetID, ok := parseIDParam(r, "assetID")
				if !ok {
					http.Error(w, "invalid asset id", http.StatusBadRequest)
					return
				}
				exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
				sig := r.URL.Query().Get("sig")
				if deps.Signer != nil && !deps.Signer.Verify(r.URL.Path, exp, sig) {
					http.Error(w, "forbidden: invalid or expired playlist signature", http.StatusForbidden)
					return
				}
				playlist, err := deps.Media.RenderSignedPlaylist(r.Context(), assetID)
				if err != nil {
					http.Error(w, err.Error(), http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write([]byte(playlist))
			})

			pub.Get("/hls/variant/{assetID}/{variant}", func(w http.ResponseWriter, r *http.Request) {
				assetID, ok := parseIDParam(r, "assetID")
				if !ok {
					http.Error(w, "invalid asset id", http.StatusBadRequest)
					return
				}
				variant := chi.URLParam(r, "variant")
				exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
				sig := r.URL.Query().Get("sig")
				if deps.Signer != nil && !deps.Signer.Verify(r.URL.Path, exp, sig) {
					http.Error(w, "forbidden: invalid or expired variant signature", http.StatusForbidden)
					return
				}
				playlist, err := deps.Media.RenderSignedVariant(r.Context(), assetID, variant)
				if err != nil {
					http.Error(w, err.Error(), http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write([]byte(playlist))
			})

			pub.Get("/hls/key/{keyID}", func(w http.ResponseWriter, r *http.Request) {
				keyID := chi.URLParam(r, "keyID")
				exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
				sig := r.URL.Query().Get("sig")
				rawKey, err := deps.Media.ServeHLSKey(r.Context(), keyID, r.URL.Path, exp, sig)
				if err != nil {
					http.Error(w, "forbidden: "+err.Error(), http.StatusForbidden)
					return
				}
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Cache-Control", "no-store")
				_, _ = w.Write(rawKey)
			})

			// SSRF-Safe M3U8 Ad-Filter Proxy
			pub.Get("/proxy/m3u8", func(w http.ResponseWriter, r *http.Request) {
				target := strings.TrimSpace(r.URL.Query().Get("url"))
				exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
				sig := r.URL.Query().Get("sig")
				if target == "" || (deps.Signer != nil && !deps.Signer.Verify(r.URL.Path, exp, sig)) {
					http.Error(w, "forbidden: invalid m3u8 proxy signature", http.StatusForbidden)
					return
				}
				cleaned, err := deps.M3U8Proxy.FetchAndClean(r.Context(), target)
				if err != nil {
					http.Error(w, "upstream m3u8 error: "+err.Error(), http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
				w.Header().Set("Cache-Control", "public, max-age=60")
				_, _ = w.Write([]byte(cleaned))
			})

			// Danmaku (rate-limited UGC)
			pub.Get("/danmaku", func(w http.ResponseWriter, r *http.Request) {
				epID, _ := strconv.ParseInt(r.URL.Query().Get("episode_id"), 10, 64)
				if epID <= 0 {
					writeError(w, http.StatusBadRequest, 40001, "episode_id is required")
					return
				}
				items, err := deps.Community.ListDanmaku(r.Context(), epID)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.With(ugcRateLimit).Post("/danmaku", func(w http.ResponseWriter, r *http.Request) {
				var in community.PostDanmakuInput
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, 40001, "invalid json")
					return
				}
				var uid *int64
				if c := deps.Identity.OptionalClaims(r); c != nil {
					uid = &c.UserID
				}
				rec, err := deps.Community.PostDanmaku(r.Context(), uid, r.RemoteAddr, in)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, rec)
			})

			// Comments (rate-limited UGC)
			pub.Get("/comments", func(w http.ResponseWriter, r *http.Request) {
				var vidPtr *int64
				if raw := r.URL.Query().Get("video_id"); raw != "" {
					if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v > 0 {
						vidPtr = &v
					}
				}
				items, err := deps.Community.ListComments(r.Context(), vidPtr, false)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.With(ugcRateLimit).Post("/comments", func(w http.ResponseWriter, r *http.Request) {
				var in community.PostCommentInput
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, 40001, "invalid json")
					return
				}
				var uid *int64
				if c := deps.Identity.OptionalClaims(r); c != nil {
					uid = &c.UserID
					if in.AuthorName == "" {
						in.AuthorName = c.Username
					}
				}
				rec, err := deps.Community.PostComment(r.Context(), uid, r.RemoteAddr, in)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, rec)
			})

			// V1.1: Weekly Schedule, Topics, Hot Searches, Watch Party & Payment Webhooks
			pub.Get("/schedule", func(w http.ResponseWriter, r *http.Request) {
				days, err := deps.Catalog.GetWeeklySchedule(r.Context())
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				wd := int(time.Now().Weekday())
				if wd == 0 {
					wd = 7
				}
				writeJSON(w, http.StatusOK, map[string]any{"today_weekday": wd, "days": days})
			})

			pub.Get("/topics", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Catalog.ListTopics(r.Context(), false)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.Get("/topics/{slug}", func(w http.ResponseWriter, r *http.Request) {
				detail, err := deps.Catalog.GetTopicDetail(r.Context(), chi.URLParam(r, "slug"))
				if err != nil {
					writeError(w, http.StatusNotFound, 40401, "topic not found")
					return
				}
				writeJSON(w, http.StatusOK, detail)
			})

			pub.Get("/hot-searches", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Catalog.ListHotSearches(r.Context(), 12)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})

			if deps.WatchParty != nil {
				pub.Post("/watchparty/rooms", func(w http.ResponseWriter, r *http.Request) {
					var req struct {
						EpisodeID int64  `json:"episode_id"`
						HostName  string `json:"host_name"`
					}
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.EpisodeID <= 0 {
						writeError(w, http.StatusBadRequest, 40001, "episode_id is required")
						return
					}
					var ep domain.VideoEpisode
					if err := deps.DB.First(&ep, req.EpisodeID).Error; err != nil {
						writeError(w, http.StatusNotFound, 40401, "episode not found")
						return
					}
					var vid domain.Video
					_ = deps.DB.First(&vid, ep.VideoID).Error
					host := strings.TrimSpace(req.HostName)
					if host == "" {
						if c := deps.Identity.OptionalClaims(r); c != nil {
							host = c.Username
						}
					}
					room := deps.WatchParty.CreateRoom(ep.ID, vid.Title, ep.Title, host)
					writeJSON(w, http.StatusCreated, map[string]any{
						"room": room,
						"url":  "/party/" + room.Code,
					})
				})
				pub.Get("/watchparty/{code}", func(w http.ResponseWriter, r *http.Request) {
					room, ok := deps.WatchParty.GetRoom(chi.URLParam(r, "code"))
					if !ok {
						writeError(w, http.StatusNotFound, 40401, "room not found")
						return
					}
					writeJSON(w, http.StatusOK, room)
				})
				pub.Get("/watchparty/{code}/ws", func(w http.ResponseWriter, r *http.Request) {
					nick := r.URL.Query().Get("nick")
					deps.WatchParty.ServeWS(w, r, chi.URLParam(r, "code"), nick)
				})
			}

			// Epay MD5 async callback
			epayHandler := func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				params := make(map[string]string)
				for k, v := range r.Form {
					if len(v) > 0 {
						params[k] = v[0]
					}
				}
				secret := deps.Commerce.EpaySecret(r.Context())
				if !commerce.VerifyEpaySignature(params, secret) {
					http.Error(w, "invalid signature", http.StatusForbidden)
					return
				}
				if params["trade_status"] == "TRADE_SUCCESS" {
					_, _ = deps.Commerce.CompleteOrder(r.Context(), params["out_trade_no"], params["trade_no"])
				}
				_, _ = w.Write([]byte("success"))
			}
			pub.Get("/pay/notify/epay", epayHandler)
			pub.Post("/pay/notify/epay", epayHandler)

			// Stripe HMAC-SHA256 Webhook
			pub.Post("/pay/notify/stripe", func(w http.ResponseWriter, r *http.Request) {
				raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
				if err != nil {
					http.Error(w, "read error", http.StatusBadRequest)
					return
				}
				secret := deps.Commerce.StripeWebhookSecret(r.Context())
				if !commerce.VerifyStripeSignature(raw, r.Header.Get("Stripe-Signature"), secret) {
					http.Error(w, "invalid stripe signature", http.StatusForbidden)
					return
				}
				var ev struct {
					Type string `json:"type"`
					Data struct {
						Object struct {
							ID                string            `json:"id"`
							ClientReferenceID string            `json:"client_reference_id"`
							Metadata          map[string]string `json:"metadata"`
						} `json:"object"`
					} `json:"data"`
				}
				if err := json.Unmarshal(raw, &ev); err == nil && ev.Type == "checkout.session.completed" {
					orderNo := ev.Data.Object.ClientReferenceID
					if orderNo == "" {
						orderNo = ev.Data.Object.Metadata["order_no"]
					}
					if orderNo != "" {
						_, _ = deps.Commerce.CompleteOrder(r.Context(), orderNo, ev.Data.Object.ID)
					}
				}
				writeJSON(w, http.StatusOK, map[string]any{"received": true})
			})

			// V1.2: MacCMS Parity Public APIs (Articles/News, Actors Hub, Reports, Guestbook, Friend Links, Popup, Locoy Push)
			pub.Get("/articles", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Community.ListArticles(r.Context(), r.URL.Query().Get("category"), false, 30)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.Get("/articles/{slug}", func(w http.ResponseWriter, r *http.Request) {
				detail, err := deps.Community.GetArticleBySlug(r.Context(), chi.URLParam(r, "slug"))
				if err != nil {
					writeError(w, http.StatusNotFound, 40401, "article not found")
					return
				}
				writeJSON(w, http.StatusOK, detail)
			})

			pub.Get("/actors", func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				items, err := deps.Catalog.QueryActorCards(r.Context(), catalog.ActorQuery{
					Keyword:    q.Get("q"),
					Region:     q.Get("region"),
					Profession: q.Get("profession"),
					Letter:     q.Get("letter"),
					Limit:      80,
				})
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.Get("/actors/{name}", func(w http.ResponseWriter, r *http.Request) {
				name, _ := url.PathUnescape(chi.URLParam(r, "name"))
				detail, err := deps.Catalog.GetRichActorDetail(r.Context(), name)
				if err != nil {
					writeError(w, http.StatusNotFound, 40401, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, detail)
			})
			pub.With(ugcRateLimit).Post("/actors/{name}/favorite", func(w http.ResponseWriter, r *http.Request) {
				name, _ := url.PathUnescape(chi.URLParam(r, "name"))
				cnt, err := deps.Catalog.FavoriteActor(r.Context(), name)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"favorites_count": cnt})
			})

			// V1.3: Multi-Period Rankings, Up/Down Votes, Search Autocomplete & Member Tiers
			pub.Get("/rankings", func(w http.ResponseWriter, r *http.Request) {
				period := r.URL.Query().Get("period")
				cacheKey := "api:rankings:" + period
				if cached, ok := cache.GetVersioned(r.Context(), deps.Cache, cacheKey); ok {
					deps.Metrics.IncCacheHit()
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.Header().Set("X-OpenVOD-Cache", "HIT")
					_, _ = w.Write([]byte(cached))
					return
				}
				deps.Metrics.IncCacheMiss()
				view, err := deps.Catalog.GetRankings(r.Context(), period, 20)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				raw, _ := json.Marshal(envelope{Code: 0, Message: "ok", Data: view})
				cache.SetVersioned(r.Context(), deps.Cache, cacheKey, string(raw), 45*time.Second)
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("X-OpenVOD-Cache", "MISS")
				_, _ = w.Write(raw)
			})
			pub.With(ugcRateLimit).Post("/videos/{id}/vote", func(w http.ResponseWriter, r *http.Request) {
				id, ok := parseIDParam(r, "id")
				if !ok {
					writeError(w, http.StatusBadRequest, 40001, "invalid video id")
					return
				}
				var body struct {
					Dir string `json:"dir"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				res, err := deps.Catalog.VoteVideo(r.Context(), id, body.Dir)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, res)
			})
			pub.Get("/search/suggest", func(w http.ResponseWriter, r *http.Request) {
				q := strings.TrimSpace(r.URL.Query().Get("q"))
				items, _ := deps.Catalog.SearchSuggest(r.Context(), q, 8)
				hot, _ := deps.Catalog.ListHotSearches(r.Context(), 8)
				writeJSON(w, http.StatusOK, map[string]any{"items": items, "hot": hot})
			})
			pub.Get("/member-groups", func(w http.ResponseWriter, r *http.Request) {
				items, _ := deps.Commerce.ListMemberGroups(r.Context())
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})

			pub.With(ugcRateLimit).Post("/reports", func(w http.ResponseWriter, r *http.Request) {
				var in community.SubmitReportInput
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, 40001, "invalid json")
					return
				}
				rec, err := deps.Community.SubmitReport(r.Context(), r.RemoteAddr, in)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, rec)
			})

			pub.Get("/gbook", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Community.ListGuestbook(r.Context(), r.URL.Query().Get("category"), 50)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.With(ugcRateLimit).Post("/gbook", func(w http.ResponseWriter, r *http.Request) {
				var in community.PostGuestbookInput
				if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
					writeError(w, http.StatusBadRequest, 40001, "invalid json")
					return
				}
				var uid *int64
				if c := deps.Identity.OptionalClaims(r); c != nil {
					uid = &c.UserID
					if in.AuthorName == "" {
						in.AuthorName = c.Username
					}
				}
				rec, err := deps.Community.PostGuestbook(r.Context(), uid, r.RemoteAddr, in)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusCreated, rec)
			})

			pub.Get("/links", func(w http.ResponseWriter, r *http.Request) {
				items, _ := deps.Community.ListFriendLinks(r.Context(), true)
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
			})
			pub.Get("/popup", func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusOK, deps.Community.GetSitePopup(r.Context()))
			})

			// Locoy (火车头) / Python Crawler Push Ingest Endpoint (secret-protected)
			pub.Post("/collect/push", func(w http.ResponseWriter, r *http.Request) {
				rules := deps.Collector.LoadGlobalRules(r.Context())
				providedSecret := strings.TrimSpace(r.Header.Get("X-Push-Secret"))
				if providedSecret == "" {
					providedSecret = strings.TrimSpace(r.URL.Query().Get("secret"))
				}
				if rules.PushSecret == "" || providedSecret != rules.PushSecret {
					writeError(w, http.StatusUnauthorized, 40101, "invalid or unconfigured push_secret")
					return
				}
				var payload struct {
					CategoryID   int64  `json:"category_id"`
					CategorySlug string `json:"category_slug"`
					collector.MacCMSItem
				}
				if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
					if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&payload); err != nil {
						writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
						return
					}
				} else {
					_ = r.ParseForm()
					payload.CategoryID, _ = strconv.ParseInt(r.FormValue("category_id"), 10, 64)
					payload.CategorySlug = r.FormValue("category_slug")
					payload.VodName = r.FormValue("vod_name")
					payload.VodSub = r.FormValue("vod_sub")
					payload.VodPic = r.FormValue("vod_pic")
					payload.VodContent = r.FormValue("vod_content")
					payload.VodYear = r.FormValue("vod_year")
					payload.VodArea = r.FormValue("vod_area")
					payload.VodLang = r.FormValue("vod_lang")
					payload.VodDirector = r.FormValue("vod_director")
					payload.VodActor = r.FormValue("vod_actor")
					payload.VodClass = r.FormValue("vod_class")
					payload.VodRemarks = r.FormValue("vod_remarks")
					payload.VodScore = r.FormValue("vod_score")
					payload.VodPlayFrom = r.FormValue("vod_play_from")
					payload.VodPlayURL = r.FormValue("vod_play_url")
					payload.VodDownFrom = r.FormValue("vod_down_from")
					payload.VodDownURL = r.FormValue("vod_down_url")
				}
				if strings.TrimSpace(payload.VodName) == "" {
					writeError(w, http.StatusBadRequest, 40001, "vod_name is required")
					return
				}
				catID := payload.CategoryID
				if catID <= 0 && payload.CategorySlug != "" {
					if c, err := deps.Catalog.GetCategoryBySlug(r.Context(), payload.CategorySlug); err == nil {
						catID = c.ID
					}
				}
				if catID <= 0 {
					var firstCat domain.Category
					_ = deps.DB.Order("id ASC").First(&firstCat).Error
					catID = firstCat.ID
				}
				created, skipped, err := deps.Collector.UpsertItemWithRules(r.Context(), catID, payload.MacCMSItem, rules)
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"created": created, "skipped": skipped, "category_id": catID})
			})
		})

		// --- Admin Management API (Protected by JWT + RBAC) ---
		api.Route("/admin", func(adm chi.Router) {
			adm.Use(deps.Identity.RequireAdmin)
			// Auto-invalidate hot public/SSR cache epoch on any admin write mutation
			adm.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					next.ServeHTTP(w, req)
					if req.Method == http.MethodPost || req.Method == http.MethodPut || req.Method == http.MethodPatch || req.Method == http.MethodDelete {
						cache.BumpEpoch(req.Context(), deps.Cache)
					}
				})
			})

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

			// Videos, Episodes & Subtitle Upload
			adm.Get("/videos", func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				catID, _ := strconv.ParseInt(q.Get("category_id"), 10, 64)
				page, _ := strconv.Atoi(q.Get("page"))
				pageSize, _ := strconv.Atoi(q.Get("page_size"))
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
					Keyword:    q.Get("q"),
					Page:       page,
					PageSize:   pageSize,
				})
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, res)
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
					Hours     int `json:"hours"`
					StartPage int `json:"start_page"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				logRec, err := deps.CollectorRunner.StartAsyncWithPage(r.Context(), id, body.Hours, body.StartPage, "manual")
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusAccepted, logRec)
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
				raw, err := database.ExportJSONBackup(r.Context(), deps.DB, "1.7.0")
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				audit(r, "ops.backup", "json", fmt.Sprintf("bytes=%d", len(raw)))
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="openvod-backup-%s.json"`, ts))
				_, _ = w.Write(raw)
			})
		})
	})

	// 1b. Prometheus Observability (/metrics) & PWA Support (/manifest.json, /sw.js, /pwa-icon.svg)
	r.Get("/metrics", func(w http.ResponseWriter, r *http.Request) {
		if want := strings.TrimSpace(os.Getenv("OPENVOD_METRICS_TOKEN")); want != "" {
			got := strings.TrimPrefix(strings.TrimSpace(r.Header.Get("Authorization")), "Bearer ")
			if got == "" {
				got = strings.TrimSpace(r.URL.Query().Get("token"))
			}
			if got != want {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(deps.Metrics.RenderPrometheus(r.Context(), deps.DB)))
	})

	r.Get("/pwa-icon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><rect width="512" height="512" rx="112" fill="#2563EB"/><path d="M196 154L368 256L196 358V154Z" fill="#FFFFFF"/></svg>`))
	})

	r.Get("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		name := deps.Config.App.Name
		if name == "" {
			name = "OpenVOD"
		}
		w.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":             name,
			"short_name":       name,
			"start_url":        "/",
			"display":          "standalone",
			"background_color": "#090a10",
			"theme_color":      "#2563EB",
			"icons": []map[string]any{
				{"src": "/pwa-icon.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any maskable"},
			},
		})
	})

	r.Get("/sw.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(`const CACHE_NAME='openvod-pwa-v1';
self.addEventListener('install',e=>{self.skipWaiting();});
self.addEventListener('activate',e=>{e.waitUntil(caches.keys().then(ks=>Promise.all(ks.filter(k=>k!==CACHE_NAME).map(k=>caches.delete(k)))));self.clients.claim();});
self.addEventListener('fetch',e=>{
  const u=new URL(e.request.url);
  if(e.request.method!=='GET'||u.pathname.startsWith('/api/')||u.pathname.startsWith('/media/')||u.pathname.endsWith('.ts')||u.pathname.endsWith('.m3u8')) return;
  if(u.pathname.startsWith('/theme-assets/')||u.pathname==='/pwa-icon.svg'){
    e.respondWith(caches.open(CACHE_NAME).then(c=>c.match(e.request).then(hit=>hit||fetch(e.request).then(res=>{if(res.ok)c.put(e.request,res.clone());return res;}))));
  }
});`))
	})

	// 1c. Industrial SEO Routes (robots.txt + sharded Sitemaps)
	if deps.SEO != nil {
		r.Get("/robots.txt", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte(deps.SEO.RobotsTxt(requestBaseURL(r), deps.Config.App.AdminPath)))
		})
		r.Get("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
			raw, err := deps.SEO.SitemapIndexXML(r.Context(), requestBaseURL(r))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			_, _ = w.Write(raw)
		})
		r.Get("/sitemap-pages.xml", func(w http.ResponseWriter, r *http.Request) {
			raw, err := deps.SEO.SitemapPagesXML(r.Context(), requestBaseURL(r))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			_, _ = w.Write(raw)
		})
		r.Get("/sitemap-videos-{page}.xml", func(w http.ResponseWriter, r *http.Request) {
			page, _ := strconv.Atoi(chi.URLParam(r, "page"))
			raw, err := deps.SEO.SitemapVideosXML(r.Context(), requestBaseURL(r), page)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/xml; charset=utf-8")
			_, _ = w.Write(raw)
		})
	}

	// 1c. Public Plugin Extension Routes (/ext/{pluginID}/* e.g. /ext/tvbox-source/vod)
	r.HandleFunc("/ext/{pluginID}/*", func(w http.ResponseWriter, r *http.Request) {
		pid := chi.URLParam(r, "pluginID")
		sub := chi.URLParam(r, "*")
		servePluginRoute(w, r, deps.Plugins, pid, sub, true)
	})

	// 2. Local media server with HMAC anti-hotlink protection on HLS .ts segments
	if deps.Config.Storage.Driver == "local" && deps.Config.Storage.LocalDir != "" {
		rawFS := http.StripPrefix("/media/", http.FileServer(http.Dir(deps.Config.Storage.LocalDir)))
		r.Handle("/media/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(strings.ToLower(r.URL.Path), ".ts") && deps.Signer != nil {
				exp, _ := strconv.ParseInt(r.URL.Query().Get("exp"), 10, 64)
				sig := r.URL.Query().Get("sig")
				if !deps.Signer.Verify(r.URL.Path, exp, sig) {
					http.Error(w, "forbidden: invalid or expired segment signature", http.StatusForbidden)
					return
				}
			}
			rawFS.ServeHTTP(w, r)
		}))
	}

	// 3. Embedded Vue 3 Admin Console mounted at dynamic admin path
	adminPath := "/" + strings.Trim(deps.Config.App.AdminPath, "/")
	if adminFS, err := embedfs.AdminFS(); err == nil {
		adminServer := http.StripPrefix(adminPath, http.FileServer(http.FS(adminFS)))
		r.Get(adminPath, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, adminPath+"/", http.StatusMovedPermanently)
		})
		r.Handle(adminPath+"/*", adminServer)
	}

	// 4. Built-in Go SSR Frontend (Mode A)
	if deps.Config.App.EnableSSR && deps.Theme != nil {
		checkMaintenance := func(w http.ResponseWriter, r *http.Request) bool {
			gov := deps.Community.GetGovernance(r.Context())
			if !gov.MaintenanceMode {
				return false
			}
			notice := gov.MaintenanceNotice
			if strings.TrimSpace(notice) == "" {
				notice = "系统正在例行维护升级，请稍后访问。"
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(w, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>站点维护中 - %s</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#08080c;color:#f4f4f6;font-family:system-ui,-apple-system,sans-serif}.box{max-width:460px;padding:36px;border-radius:18px;background:#12121a;border:1px solid #262634;text-align:center}h1{color:#E50914;margin:0 0 12px;font-size:22px}p{color:#a1a1aa;line-height:1.7;margin:0}</style></head><body><div class="box"><h1>%s · 维护公告</h1><p>%s</p></div></body></html>`,
				html.EscapeString(deps.Config.App.Name), html.EscapeString(deps.Config.App.Name), html.EscapeString(notice))
			return true
		}

		ssrGlobals := func(r *http.Request, extra map[string]any) map[string]any {
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			links, _ := deps.Community.ListFriendLinks(r.Context(), true)
			data := map[string]any{
				"site":         boot,
				"ads":          deps.Commerce.ActiveAdMap(r.Context()),
				"friend_links": links,
				"site_popup":   deps.Community.GetSitePopup(r.Context()),
			}
			for k, v := range extra {
				data[k] = v
			}
			return data
		}

		r.Handle("/theme-assets/*", http.StripPrefix("/theme-assets/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.FileServer(http.Dir(deps.Theme.StaticDir())).ServeHTTP(w, r)
		})))

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			if checkMaintenance(w, r) {
				return
			}
			if cached, ok := cache.GetVersioned(r.Context(), deps.Cache, "ssr:home"); ok {
				deps.Metrics.IncCacheHit()
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("X-OpenVOD-Cache", "HIT")
				_, _ = w.Write([]byte(cached))
				return
			}
			deps.Metrics.IncCacheMiss()
			home, err := deps.Catalog.Home(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			var pageMeta seo.PageMeta
			if deps.SEO != nil {
				tpl := deps.SEO.LoadTemplates(r.Context())
				pageMeta = seo.BuildPageMeta(tpl.HomeTitle, tpl.HomeKeywords, tpl.HomeDescription, "", map[string]string{
					"site_name": deps.Config.App.Name,
				})
			}
			rendered, err := deps.Theme.RenderToString("pages/home.html", ssrGlobals(r, map[string]any{
				"home":     home,
				"seo_meta": pageMeta,
			}))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			cache.SetVersioned(r.Context(), deps.Cache, "ssr:home", rendered, 45*time.Second)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-OpenVOD-Cache", "MISS")
			_, _ = w.Write([]byte(rendered))
		})

		r.Get("/rank", func(w http.ResponseWriter, r *http.Request) {
			if checkMaintenance(w, r) {
				return
			}
			period := r.URL.Query().Get("period")
			cacheKey := "ssr:rank:" + period
			if cached, ok := cache.GetVersioned(r.Context(), deps.Cache, cacheKey); ok {
				deps.Metrics.IncCacheHit()
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("X-OpenVOD-Cache", "HIT")
				_, _ = w.Write([]byte(cached))
				return
			}
			deps.Metrics.IncCacheMiss()
			rankings, _ := deps.Catalog.GetRankings(r.Context(), period, 20)
			rendered, err := deps.Theme.RenderToString("pages/rank.html", ssrGlobals(r, map[string]any{
				"rankings": rankings,
				"period":   rankings.Period,
			}))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			cache.SetVersioned(r.Context(), deps.Cache, cacheKey, rendered, 45*time.Second)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-OpenVOD-Cache", "MISS")
			_, _ = w.Write([]byte(rendered))
		})

		r.Get("/user", func(w http.ResponseWriter, r *http.Request) {
			deps.Theme.Render(w, "pages/user.html", ssrGlobals(r, nil))
		})

		r.Get("/news", func(w http.ResponseWriter, r *http.Request) {
			cat := strings.TrimSpace(r.URL.Query().Get("category"))
			articles, _ := deps.Community.ListArticles(r.Context(), cat, false, 30)
			deps.Theme.Render(w, "pages/news.html", ssrGlobals(r, map[string]any{
				"articles":         articles,
				"current_category": cat,
			}))
		})

		r.Get("/news/{slug}", func(w http.ResponseWriter, r *http.Request) {
			detail, err := deps.Community.GetArticleBySlug(r.Context(), chi.URLParam(r, "slug"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			var pageMeta seo.PageMeta
			if deps.SEO != nil {
				tpl := deps.SEO.LoadTemplates(r.Context())
				pageMeta = seo.BuildPageMeta(tpl.NewsTitle, detail.Article.Category+","+detail.Article.Title, detail.Article.Summary, detail.Article.CoverURL, map[string]string{
					"site_name": deps.Config.App.Name,
					"title":     detail.Article.Title,
				})
			}
			deps.Theme.Render(w, "pages/article.html", ssrGlobals(r, map[string]any{
				"article":       detail.Article,
				"related_video": detail.RelatedVideo,
				"json_ld":       seo.ArticleJSONLD(requestBaseURL(r), &detail.Article),
				"seo_meta":      pageMeta,
			}))
		})

		r.Get("/actors", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			actors, _ := deps.Catalog.QueryActorCards(r.Context(), catalog.ActorQuery{
				Keyword:    q.Get("q"),
				Region:     q.Get("region"),
				Profession: q.Get("profession"),
				Letter:     q.Get("letter"),
				Limit:      80,
			})
			deps.Theme.Render(w, "pages/actors.html", ssrGlobals(r, map[string]any{
				"actors":           actors,
				"actor_q":          strings.TrimSpace(q.Get("q")),
				"actor_region":     strings.TrimSpace(q.Get("region")),
				"actor_profession": strings.TrimSpace(q.Get("profession")),
				"actor_letter":     strings.ToUpper(strings.TrimSpace(q.Get("letter"))),
				"letters":          []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z"},
			}))
		})

		r.Get("/actor/{name}", func(w http.ResponseWriter, r *http.Request) {
			name, _ := url.PathUnescape(chi.URLParam(r, "name"))
			detail, err := deps.Catalog.GetRichActorDetail(r.Context(), name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			var pageMeta seo.PageMeta
			if deps.SEO != nil {
				tpl := deps.SEO.LoadTemplates(r.Context())
				img := ""
				desc := detail.Name + "作品全集"
				if detail.Profile != nil {
					img = detail.Profile.AvatarURL
					if detail.Profile.Biography != "" {
						desc = detail.Profile.Biography
					}
				}
				pageMeta = seo.BuildPageMeta(tpl.ActorTitle, detail.Name+",演员,导演", desc, img, map[string]string{
					"site_name": deps.Config.App.Name,
					"title":     detail.Name,
				})
			}
			deps.Theme.Render(w, "pages/actor_detail.html", ssrGlobals(r, map[string]any{
				"actor":    detail,
				"seo_meta": pageMeta,
			}))
		})

		r.Get("/gbook", func(w http.ResponseWriter, r *http.Request) {
			items, _ := deps.Community.ListGuestbook(r.Context(), "", 50)
			deps.Theme.Render(w, "pages/gbook.html", ssrGlobals(r, map[string]any{
				"entries": items,
			}))
		})

		r.Get("/category/{slug}", func(w http.ResponseWriter, r *http.Request) {
			if checkMaintenance(w, r) {
				return
			}
			slug := chi.URLParam(r, "slug")
			q := r.URL.Query()
			year, _ := strconv.Atoi(q.Get("year"))
			page, _ := strconv.Atoi(q.Get("page"))
			if page <= 0 {
				page = 1
			}
			currentCat, _ := deps.Catalog.GetCategoryBySlug(r.Context(), slug)
			if currentCat != nil && strings.TrimSpace(currentCat.JumpURL) != "" {
				http.Redirect(w, r, strings.TrimSpace(currentCat.JumpURL), http.StatusFound)
				return
			}
			list, err := deps.Catalog.ListVideos(r.Context(), catalog.VideoQuery{
				CategorySlug: slug,
				Genre:        q.Get("genre"),
				Region:       q.Get("region"),
				Year:         year,
				Letter:       q.Get("letter"),
				Sort:         q.Get("sort"),
				Page:         page,
				PageSize:     24,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			var childCats []domain.Category
			var parentCat *domain.Category
			if currentCat != nil {
				if currentCat.ParentID == 0 {
					parentCat = currentCat
					childCats, _ = deps.Catalog.ListChildCategories(r.Context(), currentCat.ID)
				} else {
					var p domain.Category
					if err := deps.DB.WithContext(r.Context()).First(&p, currentCat.ParentID).Error; err == nil {
						parentCat = &p
					}
					childCats, _ = deps.Catalog.ListChildCategories(r.Context(), currentCat.ParentID)
				}
			}

			var filterGenres, filterRegions, filterYears any
			if currentCat != nil && currentCat.FilterSchema != nil {
				filterGenres = currentCat.FilterSchema["genres"]
				filterRegions = currentCat.FilterSchema["regions"]
				filterYears = currentCat.FilterSchema["years"]
			}
			if filterGenres == nil && parentCat != nil && parentCat.FilterSchema != nil {
				filterGenres = parentCat.FilterSchema["genres"]
				filterRegions = parentCat.FilterSchema["regions"]
				filterYears = parentCat.FilterSchema["years"]
			}
			prevPage := 0
			if page > 1 {
				prevPage = page - 1
			}
			nextPage := 0
			if int64(page) < list.Pagination.TotalPages {
				nextPage = page + 1
			}
			var pageMeta seo.PageMeta
			if deps.SEO != nil {
				tpl := deps.SEO.LoadTemplates(r.Context())
				catName := slug
				titleTpl, kwTpl, descTpl := tpl.CategoryTitle, tpl.CategoryKeywords, tpl.CategoryDescription
				if currentCat != nil {
					catName = currentCat.Name
					if strings.TrimSpace(currentCat.SEOTitle) != "" {
						titleTpl = currentCat.SEOTitle
					}
					if strings.TrimSpace(currentCat.SEOKeywords) != "" {
						kwTpl = currentCat.SEOKeywords
					}
					if strings.TrimSpace(currentCat.SEODescription) != "" {
						descTpl = currentCat.SEODescription
					}
				}
				pageMeta = seo.BuildPageMeta(titleTpl, kwTpl, descTpl, "", map[string]string{
					"site_name": deps.Config.App.Name,
					"category":  catName,
				})
			}

			tplFile := "pages/category.html"
			if currentCat != nil && currentCat.TplList != "" && deps.Theme.HasTemplate(currentCat.TplList) {
				tplFile = currentCat.TplList
			}

			deps.Theme.Render(w, tplFile, ssrGlobals(r, map[string]any{
				"category_slug":    slug,
				"current_category": currentCat,
				"parent_category":  parentCat,
				"child_cats":       childCats,
				"filter_genres":    filterGenres,
				"filter_regions":   filterRegions,
				"filter_years":     filterYears,
				"query_genre":      q.Get("genre"),
				"query_region":     q.Get("region"),
				"query_year":       q.Get("year"),
				"query_letter":     strings.ToUpper(strings.TrimSpace(q.Get("letter"))),
				"query_sort":       q.Get("sort"),
				"letters":          []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z", "#"},
				"prev_page":        prevPage,
				"next_page":        nextPage,
				"result":           list,
				"seo_meta":         pageMeta,
			}))
		})

		r.Get("/search", func(w http.ResponseWriter, r *http.Request) {
			kw := strings.TrimSpace(r.URL.Query().Get("q"))
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page <= 0 {
				page = 1
			}
			list, _ := deps.Catalog.ListVideos(r.Context(), catalog.VideoQuery{
				Keyword:  kw,
				Page:     page,
				PageSize: 24,
			})
			hotSearches, _ := deps.Catalog.ListHotSearches(r.Context(), 10)
			deps.Theme.Render(w, "pages/category.html", ssrGlobals(r, map[string]any{
				"keyword":      kw,
				"hot_searches": hotSearches,
				"result":       list,
			}))
		})

		r.Get("/schedule", func(w http.ResponseWriter, r *http.Request) {
			days, _ := deps.Catalog.GetWeeklySchedule(r.Context())
			wd := int(time.Now().Weekday())
			if wd == 0 {
				wd = 7
			}
			deps.Theme.Render(w, "pages/schedule.html", ssrGlobals(r, map[string]any{
				"days":          days,
				"today_weekday": wd,
			}))
		})

		r.Get("/topics", func(w http.ResponseWriter, r *http.Request) {
			topics, _ := deps.Catalog.ListTopics(r.Context(), false)
			deps.Theme.Render(w, "pages/topics.html", ssrGlobals(r, map[string]any{
				"topics": topics,
			}))
		})

		r.Get("/topic/{slug}", func(w http.ResponseWriter, r *http.Request) {
			slug := chi.URLParam(r, "slug")
			td, err := deps.Catalog.GetTopicDetail(r.Context(), slug)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			deps.Theme.Render(w, "pages/topic_detail.html", ssrGlobals(r, map[string]any{
				"topic":  td.Topic,
				"videos": td.Videos,
			}))
		})

		r.Get("/party/{code}", func(w http.ResponseWriter, r *http.Request) {
			if deps.WatchParty == nil {
				http.NotFound(w, r)
				return
			}
			code := chi.URLParam(r, "code")
			room, ok := deps.WatchParty.GetRoom(code)
			if !ok {
				http.NotFound(w, r)
				return
			}
			manifest, _ := deps.Playback.ResolvePlayback(r.Context(), room.EpisodeID)
			deps.Theme.Render(w, "pages/party.html", ssrGlobals(r, map[string]any{
				"room":     room,
				"manifest": manifest,
			}))
		})

		r.Get("/video/{slug}", func(w http.ResponseWriter, r *http.Request) {
			if checkMaintenance(w, r) {
				return
			}
			slug := chi.URLParam(r, "slug")
			detail, err := deps.Catalog.GetVideoDetail(r.Context(), slug)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if deps.Hits != nil {
				deps.Hits.Record(detail.Video.ID)
			}
			var pageMeta seo.PageMeta
			if deps.SEO != nil {
				tpl := deps.SEO.LoadTemplates(r.Context())
				catName := ""
				if detail.Video.Category != nil {
					catName = detail.Video.Category.Name
				}
				pageMeta = seo.BuildPageMeta(tpl.DetailTitle, tpl.DetailKeywords, tpl.DetailDescription, detail.Video.PosterURL, map[string]string{
					"site_name": deps.Config.App.Name,
					"title":     detail.Video.Title,
					"remarks":   detail.Video.Remarks,
					"year":      strconv.Itoa(int(detail.Video.ReleaseYear)),
					"region":    detail.Video.Region,
					"category":  catName,
					"actors":    strings.Join(detail.Video.Actors, ","),
					"directors": strings.Join(detail.Video.Directors, ","),
					"synopsis":  detail.Video.Synopsis,
				})
			}
			tplFile := "pages/detail.html"
			if detail.Video.Category != nil && detail.Video.Category.TplDetail != "" && deps.Theme.HasTemplate(detail.Video.Category.TplDetail) {
				tplFile = detail.Video.Category.TplDetail
			}
			deps.Theme.Render(w, tplFile, ssrGlobals(r, map[string]any{
				"detail":   detail,
				"json_ld":  seo.VideoJSONLD(requestBaseURL(r), detail),
				"seo_meta": pageMeta,
			}))
		})

		r.Get("/play/{episodeID}", func(w http.ResponseWriter, r *http.Request) {
			if checkMaintenance(w, r) {
				return
			}
			epID, ok := parseIDParam(r, "episodeID")
			if !ok {
				http.NotFound(w, r)
				return
			}
			manifest, err := deps.Playback.ResolvePlayback(r.Context(), epID)
			vipBlocked := errors.Is(err, playback.ErrVIPRequired)
			tvodBlocked := errors.Is(err, playback.ErrTVODRequired)
			if err != nil && !vipBlocked && !tvodBlocked {
				http.NotFound(w, r)
				return
			}
			var detail *catalog.VideoDetailView
			var pageMeta seo.PageMeta
			if manifest != nil {
				if deps.Hits != nil {
					deps.Hits.Record(manifest.VideoID)
				}
				detail, _ = deps.Catalog.GetVideoDetail(r.Context(), manifest.VideoSlug)
				if deps.SEO != nil {
					tpl := deps.SEO.LoadTemplates(r.Context())
					img := ""
					if detail != nil {
						img = detail.Video.PosterURL
					}
					pageMeta = seo.BuildPageMeta(tpl.PlayTitle, tpl.PlayKeywords, tpl.PlayDescription, img, map[string]string{
						"site_name": deps.Config.App.Name,
						"title":     manifest.VideoTitle,
						"episode":   manifest.EpisodeTitle,
					})
				}
			}
			tplFile := "pages/play.html"
			if detail != nil && detail.Video.Category != nil && detail.Video.Category.TplPlay != "" && deps.Theme.HasTemplate(detail.Video.Category.TplPlay) {
				tplFile = detail.Video.Category.TplPlay
			}
			// Build alternate-line failover candidates matching the current episode number
			type failoverCandidate struct {
				EpisodeID  int64  `json:"episode_id"`
				SourceName string `json:"source_name"`
				SourceCode string `json:"source_code"`
				Title      string `json:"title"`
			}
			failovers := []failoverCandidate{}
			if manifest != nil && detail != nil {
				currentEpNo := 1
				for _, line := range detail.PlayLines {
					for _, ep := range line.Episodes {
						if ep.ID == manifest.EpisodeID {
							currentEpNo = ep.EpisodeNo
						}
					}
				}
				for _, line := range detail.PlayLines {
					if line.Source.Code == manifest.SourceCode || len(line.Episodes) == 0 {
						continue
					}
					var matched *domain.VideoEpisode
					for i := range line.Episodes {
						if line.Episodes[i].EpisodeNo == currentEpNo {
							matched = &line.Episodes[i]
							break
						}
					}
					if matched == nil && len(line.Episodes) == 1 {
						matched = &line.Episodes[0]
					}
					if matched != nil {
						failovers = append(failovers, failoverCandidate{
							EpisodeID:  matched.ID,
							SourceName: line.Source.Name,
							SourceCode: line.Source.Code,
							Title:      matched.Title,
						})
					}
				}
			}
			failoverJSON, _ := json.Marshal(failovers)
			deps.Theme.Render(w, tplFile, ssrGlobals(r, map[string]any{
				"manifest":          manifest,
				"vip_blocked":       vipBlocked,
				"tvod_blocked":      tvodBlocked,
				"episode_id":        epID,
				"detail":            detail,
				"seo_meta":          pageMeta,
				"failover_eps_json": string(failoverJSON),
			}))
		})
	}

	return r
}
