package httpapi

import (
	"encoding/json"
	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/infra/cache"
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
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/modules/scraper"
	"github.com/Berg-E5/openvod/internal/modules/search"
	"github.com/Berg-E5/openvod/internal/modules/seo"
	"github.com/Berg-E5/openvod/internal/modules/watchparty"
	"github.com/Berg-E5/openvod/internal/plugin"
	"github.com/Berg-E5/openvod/internal/theme"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"gorm.io/gorm"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type auditFunc func(r *http.Request, action, target, detail string)

type Dependencies struct {
	Config          *config.Config
	DB              *gorm.DB
	Cache           cache.Store
	Storage         storage.Driver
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

func servePluginRoute(w http.ResponseWriter, r *http.Request, deps Dependencies, pluginID, subPath string, isPublic bool) {
	if deps.Plugins == nil {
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
	baseURL := requestBaseURL(r)
	siteName := "OpenVOD"
	if deps.Config != nil && strings.TrimSpace(deps.Config.App.Name) != "" {
		siteName = strings.TrimSpace(deps.Config.App.Name)
	}
	if deps.Community != nil {
		sc := deps.Community.GetSiteConfig(r.Context(), siteName)
		if sc.SiteName != "" {
			siteName = sc.SiteName
		}
		if sc.SiteURL != "" {
			baseURL = sc.SiteURL
		}
	}
	resp, err := deps.Plugins.InvokeRoute(r.Context(), pluginID, isPublic, plugin.RouteRequest{
		Method:   r.Method,
		Path:     "/" + strings.TrimPrefix(subPath, "/"),
		BaseURL:  baseURL,
		SiteName: siteName,
		Query:    qMap,
		Body:     bodyMap,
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
				"version": "2.2.0",
				"env":     deps.Config.App.Env,
				"ssr":     deps.Config.App.EnableSSR,
				"db":      deps.Config.Database.Driver,
				"cache":   cacheMode,
				"search":  searchMode,
				"storage": deps.Config.Storage.Driver,
				"status":  "healthy",
			})
		})

		mountAuthAndMemberRoutes(api, deps, authRateLimit)
		mountPublicRoutes(api, deps, ugcRateLimit)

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

			mountAdminCatalogRoutes(adm, deps, audit)
			mountAdminMediaRoutes(adm, deps, audit)
			mountAdminEcosystemRoutes(adm, deps, audit)
			mountAdminEditorialAndOpsRoutes(adm, deps, audit)
		})
	})

	mountSystemAndSSRRoutes(r, deps)
	return r
}
