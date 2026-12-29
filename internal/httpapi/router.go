package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	"github.com/Berg-E5/openvod/internal/infra/security"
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
	Theme           *theme.Engine
	Plugins         *plugin.Manager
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
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(security.SecurityHeaders)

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
				"version": "1.0.0-ga",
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
			auth.With(authRateLimit).Post("/register", func(w http.ResponseWriter, r *http.Request) {
				var req identity.RegisterRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					writeError(w, http.StatusBadRequest, 40001, "invalid json payload")
					return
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
				writeJSON(w, http.StatusOK, user)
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
		})

		// --- Public ViewModel, Signed ABR HLS, M3U8 Proxy, Danmaku & Comments ---
		api.Route("/public", func(pub chi.Router) {
			pub.Get("/bootstrap", func(w http.ResponseWriter, r *http.Request) {
				view, err := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{
					"site_name":  view.SiteName,
					"categories": view.Categories,
					"theme":      view.Theme,
					"ads":        deps.Commerce.ActiveAdMap(r.Context()),
				})
			})

			pub.Get("/home", func(w http.ResponseWriter, r *http.Request) {
				view, err := deps.Catalog.Home(r.Context())
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, view)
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
		})

		// --- Admin Management API (Protected by JWT + RBAC) ---
		api.Route("/admin", func(adm chi.Router) {
			adm.Use(deps.Identity.RequireAdmin)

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

			// Categories CRUD
			adm.Get("/categories", func(w http.ResponseWriter, r *http.Request) {
				cats, err := deps.Catalog.ListAllCategories(r.Context())
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": cats})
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
				audit(r, "video.update", strconv.FormatInt(id, 10), updated.Title)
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
				cats, err := deps.Collector.FetchRemoteCategories(r.Context(), src.APIURL)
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
					Hours int `json:"hours"`
				}
				_ = json.NewDecoder(r.Body).Decode(&body)
				logRec, err := deps.CollectorRunner.StartAsync(r.Context(), id, body.Hours, "manual")
				if err != nil {
					writeError(w, http.StatusBadRequest, 40001, err.Error())
					return
				}
				writeJSON(w, http.StatusAccepted, logRec)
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

			// V1.0 GA: Admin 2FA (TOTP) & Audit Logs
			adm.Get("/security/2fa/setup", func(w http.ResponseWriter, r *http.Request) {
				claims := identity.ClaimsFromContext(r.Context())
				res, err := deps.Identity.SetupTOTP(r.Context(), claims.UserID)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, res)
			})
			adm.Post("/security/2fa/enable", func(w http.ResponseWriter, r *http.Request) {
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
			adm.Post("/security/2fa/disable", func(w http.ResponseWriter, r *http.Request) {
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
			adm.Get("/audit-logs", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Identity.ListAuditLogs(r.Context(), 80)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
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

			// Goja Plugins Lifecycle
			adm.Get("/plugins", func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusOK, map[string]any{"items": deps.Plugins.ListStates()})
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

			// Comments Moderation
			adm.Get("/comments", func(w http.ResponseWriter, r *http.Request) {
				items, err := deps.Community.ListComments(r.Context(), nil, true)
				if err != nil {
					writeError(w, http.StatusInternalServerError, 50001, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items})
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
		})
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
		r.Handle("/theme-assets/*", http.StripPrefix("/theme-assets/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.FileServer(http.Dir(deps.Theme.StaticDir())).ServeHTTP(w, r)
		})))

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			home, err := deps.Catalog.Home(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			deps.Theme.Render(w, "pages/home.html", map[string]any{
				"site": boot,
				"home": home,
				"ads":  deps.Commerce.ActiveAdMap(r.Context()),
			})
		})

		r.Get("/user", func(w http.ResponseWriter, r *http.Request) {
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			deps.Theme.Render(w, "pages/user.html", map[string]any{
				"site": boot,
				"ads":  deps.Commerce.ActiveAdMap(r.Context()),
			})
		})

		r.Get("/category/{slug}", func(w http.ResponseWriter, r *http.Request) {
			slug := chi.URLParam(r, "slug")
			q := r.URL.Query()
			year, _ := strconv.Atoi(q.Get("year"))
			page, _ := strconv.Atoi(q.Get("page"))
			if page <= 0 {
				page = 1
			}
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			currentCat, _ := deps.Catalog.GetCategoryBySlug(r.Context(), slug)
			list, err := deps.Catalog.ListVideos(r.Context(), catalog.VideoQuery{
				CategorySlug: slug,
				Genre:        q.Get("genre"),
				Region:       q.Get("region"),
				Year:         year,
				Sort:         q.Get("sort"),
				Page:         page,
				PageSize:     24,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			var filterGenres, filterRegions, filterYears any
			if currentCat != nil && currentCat.FilterSchema != nil {
				filterGenres = currentCat.FilterSchema["genres"]
				filterRegions = currentCat.FilterSchema["regions"]
				filterYears = currentCat.FilterSchema["years"]
			}
			prevPage := 0
			if page > 1 {
				prevPage = page - 1
			}
			nextPage := 0
			if int64(page) < list.Pagination.TotalPages {
				nextPage = page + 1
			}

			deps.Theme.Render(w, "pages/category.html", map[string]any{
				"site":             boot,
				"ads":              deps.Commerce.ActiveAdMap(r.Context()),
				"category_slug":    slug,
				"current_category": currentCat,
				"filter_genres":    filterGenres,
				"filter_regions":   filterRegions,
				"filter_years":     filterYears,
				"query_genre":      q.Get("genre"),
				"query_region":     q.Get("region"),
				"query_year":       q.Get("year"),
				"query_sort":       q.Get("sort"),
				"prev_page":        prevPage,
				"next_page":        nextPage,
				"result":           list,
			})
		})

		r.Get("/search", func(w http.ResponseWriter, r *http.Request) {
			kw := strings.TrimSpace(r.URL.Query().Get("q"))
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page <= 0 {
				page = 1
			}
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			list, _ := deps.Catalog.ListVideos(r.Context(), catalog.VideoQuery{
				Keyword:  kw,
				Page:     page,
				PageSize: 24,
			})
			deps.Theme.Render(w, "pages/category.html", map[string]any{
				"site":    boot,
				"ads":     deps.Commerce.ActiveAdMap(r.Context()),
				"keyword": kw,
				"result":  list,
			})
		})

		r.Get("/video/{slug}", func(w http.ResponseWriter, r *http.Request) {
			slug := chi.URLParam(r, "slug")
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			detail, err := deps.Catalog.GetVideoDetail(r.Context(), slug)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if deps.Hits != nil {
				deps.Hits.Record(detail.Video.ID)
			}
			deps.Theme.Render(w, "pages/detail.html", map[string]any{
				"site":   boot,
				"ads":    deps.Commerce.ActiveAdMap(r.Context()),
				"detail": detail,
			})
		})

		r.Get("/play/{episodeID}", func(w http.ResponseWriter, r *http.Request) {
			epID, ok := parseIDParam(r, "episodeID")
			if !ok {
				http.NotFound(w, r)
				return
			}
			boot, _ := deps.Catalog.Bootstrap(r.Context(), deps.Config.App.Name)
			manifest, err := deps.Playback.ResolvePlayback(r.Context(), epID)
			vipBlocked := errors.Is(err, playback.ErrVIPRequired)
			if err != nil && !vipBlocked {
				http.NotFound(w, r)
				return
			}
			var detail *catalog.VideoDetailView
			if manifest != nil {
				if deps.Hits != nil {
					deps.Hits.Record(manifest.VideoID)
				}
				detail, _ = deps.Catalog.GetVideoDetail(r.Context(), manifest.VideoSlug)
			}
			deps.Theme.Render(w, "pages/play.html", map[string]any{
				"site":        boot,
				"ads":         deps.Commerce.ActiveAdMap(r.Context()),
				"manifest":    manifest,
				"vip_blocked": vipBlocked,
				"episode_id":  epID,
				"detail":      detail,
			})
		})
	}

	return r
}
