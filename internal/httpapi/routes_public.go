package httpapi

import (
	"encoding/json"
	"errors"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func mountPublicRoutes(api chi.Router, deps Dependencies, ugcRateLimit func(http.Handler) http.Handler) {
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
			siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
			view, err := deps.Catalog.Bootstrap(r.Context(), siteCfg.SiteName)
			if err != nil {
				writeError(w, http.StatusInternalServerError, 50001, err.Error())
				return
			}
			links, _ := deps.Community.ListFriendLinks(r.Context(), true)
			raw, _ := json.Marshal(envelope{
				Code: 0, Message: "ok",
				Data: map[string]any{
					"site_name":   siteCfg.SiteName,
					"site_config": siteCfg,
					"categories":  view.Categories,
					"theme":       view.Theme,
					"ads":         deps.Commerce.ActiveAdMap(r.Context()),
					"links":       links,
					"popup":       deps.Community.GetSitePopup(r.Context()),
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
		pub.Get("/app/config", func(w http.ResponseWriter, r *http.Request) {
			siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
			cfg := deps.Community.GetAppConfig(r.Context(), siteCfg.SiteName)
			if cfg.IOSDownloadURL == "" {
				cfg.IOSDownloadURL = requestBaseURL(r) + "/app/ios.mobileconfig"
			}
			writeJSON(w, http.StatusOK, cfg)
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
}
