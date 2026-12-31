package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/embedfs"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/modules/seo"
	"github.com/go-chi/chi/v5"
	"html"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

func mountSystemAndSSRRoutes(r chi.Router, deps Dependencies) {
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

	r.Get("/poster-fallback.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 450"><defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#1e293b"/><stop offset="100%" stop-color="#0f172a"/></linearGradient></defs><rect width="300" height="450" fill="url(#g)"/><rect x="108" y="175" width="84" height="84" rx="20" fill="#2563EB" fill-opacity="0.22"/><path d="M138 196L174 217L138 238V196Z" fill="#60A5FA"/><text x="150" y="294" text-anchor="middle" fill="#94A3B8" font-family="system-ui,sans-serif" font-size="14" font-weight="600">OpenVOD</text></svg>`))
	})

	r.Get("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
		name := siteCfg.SiteName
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
		_, _ = w.Write([]byte(`const CACHE_NAME='openvod-pwa-v2';
self.addEventListener('install',e=>{self.skipWaiting();});
self.addEventListener('activate',e=>{e.waitUntil(caches.keys().then(ks=>Promise.all(ks.filter(k=>k!==CACHE_NAME).map(k=>caches.delete(k)))));self.clients.claim();});
self.addEventListener('fetch',e=>{
  const u=new URL(e.request.url);
  if(e.request.method!=='GET'||u.pathname.startsWith('/api/')||u.pathname.startsWith('/media/')||u.pathname.endsWith('.ts')||u.pathname.endsWith('.m3u8')) return;
  if(u.pathname==='/pwa-icon.svg'||u.pathname==='/poster-fallback.svg'){
    e.respondWith(caches.open(CACHE_NAME).then(c=>c.match(e.request).then(hit=>hit||fetch(e.request).then(res=>{if(res.ok)c.put(e.request,res.clone());return res;}))));
    return;
  }
  if(u.pathname.startsWith('/theme-assets/')&&u.searchParams.has('theme')){
    e.respondWith(fetch(e.request).then(res=>{if(res.ok){const cp=res.clone();caches.open(CACHE_NAME).then(c=>c.put(e.request,cp));}return res;}).catch(()=>caches.match(e.request)));
  }
});`))
	})

	// 1b-2. Official Mobile App Download Page (/app) & iOS WebClip Profile (/app/ios.mobileconfig)
	r.Get("/app/ios.mobileconfig", func(w http.ResponseWriter, r *http.Request) {
		siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
		appCfg := deps.Community.GetAppConfig(r.Context(), siteCfg.SiteName)
		base := requestBaseURL(r)
		if siteCfg.SiteURL != "" {
			base = siteCfg.SiteURL
		}
		xmlDoc := community.RenderIOSMobileConfig(appCfg.AppName, base)
		w.Header().Set("Content-Type", "application/x-apple-aspen-config; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="openvod-ios-app.mobileconfig"`)
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(xmlDoc))
	})

	r.Get("/app", func(w http.ResponseWriter, r *http.Request) {
		siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
		appCfg := deps.Community.GetAppConfig(r.Context(), siteCfg.SiteName)
		base := requestBaseURL(r)
		appName := html.EscapeString(appCfg.AppName)
		ver := html.EscapeString(appCfg.LatestVersion)
		notes := html.EscapeString(appCfg.ReleaseNotes)
		androidURL := html.EscapeString(appCfg.AndroidDownloadURL)
		iosURL := appCfg.IOSDownloadURL
		if iosURL == "" {
			iosURL = "/app/ios.mobileconfig"
		}
		iosURL = html.EscapeString(iosURL)
		qrTarget := url.QueryEscape(base + "/app")

		androidBtn := `<span class="btn disabled">Android APK 即将上线（请在后台配置下载地址）</span>`
		if appCfg.AndroidDownloadURL != "" {
			androidBtn = fmt.Sprintf(`<a class="btn primary" href="%s"><svg width="18" height="18" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M17.523 15.341a.75.75 0 1 1 0-1.5.75.75 0 0 1 0 1.5m-11.046 0a.75.75 0 1 1 0-1.5.75.75 0 0 1 0 1.5m11.405-6.02 1.997-3.46a.416.416 0 0 0-.152-.567.416.416 0 0 0-.568.152L17.136 8.95C15.616 8.257 13.86 7.87 12 7.87s-3.616.387-5.136 1.08L4.841 5.446a.416.416 0 0 0-.568-.152.416.416 0 0 0-.152.567l1.997 3.46C3.428 10.785 1.622 13.48 1.5 16.65h21c-.122-3.17-1.928-5.865-4.618-7.329"/></svg>下载 Android 原生版 (v%s APK)</a>`, androidURL, ver)
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>%s 官方原生 App 下载</title>
  <link rel="icon" type="image/svg+xml" href="/pwa-icon.svg" />
  <style>
    *{box-sizing:border-box}
    body{margin:0;min-height:100vh;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;background:radial-gradient(circle at 20%% 10%%,#1e1b4b 0%%,#090a10 55%%,#05060b 100%%);color:#f8fafc;display:flex;align-items:center;justify-content:center;padding:24px}
    .wrap{max-width:920px;width:100%%;background:rgba(17,19,32,.86);border:1px solid rgba(148,163,184,.18);border-radius:24px;padding:36px;backdrop-filter:blur(16px);box-shadow:0 24px 64px rgba(0,0,0,.55)}
    .top{display:flex;align-items:center;justify-content:space-between;margin-bottom:28px;flex-wrap:wrap;gap:12px}
    .brand{display:flex;align-items:center;gap:12px;font-size:20px;font-weight:800;color:#fff;text-decoration:none}
    .ver{font-size:12px;font-weight:700;padding:4px 10px;border-radius:999px;background:rgba(225,29,72,.18);color:#fda4af;border:1px solid rgba(225,29,72,.35)}
    .grid{display:grid;grid-template-columns:1.35fr .85fr;gap:32px;align-items:center}
    h1{margin:0 0 12px;font-size:32px;line-height:1.25}
    .sub{margin:0 0 22px;color:#cbd5e1;font-size:15px;line-height:1.65}
    .feats{display:grid;grid-template-columns:1fr 1fr;gap:10px;margin:0 0 26px;padding:0;list-style:none}
    .feats li{background:rgba(30,41,59,.5);border:1px solid rgba(148,163,184,.14);border-radius:12px;padding:10px 12px;font-size:13px;color:#e2e8f0}
    .btns{display:flex;flex-wrap:wrap;gap:12px}
    .btn{display:inline-flex;align-items:center;justify-content:center;gap:8px;padding:13px 22px;border-radius:12px;font-size:15px;font-weight:700;text-decoration:none;transition:transform .15s,opacity .15s}
    .btn:hover{transform:translateY(-1px)}
    .btn.primary{background:linear-gradient(135deg,#e11d48,#f43f5e);color:#fff;box-shadow:0 10px 26px rgba(225,29,72,.35)}
    .btn.secondary{background:rgba(255,255,255,.08);color:#f8fafc;border:1px solid rgba(148,163,184,.28)}
    .btn.disabled{background:rgba(100,116,139,.25);color:#94a3b8;cursor:not-allowed}
    .qr-box{text-align:center;background:rgba(15,23,42,.75);border:1px solid rgba(148,163,184,.18);border-radius:18px;padding:24px}
    .qr-box img{width:184px;height:184px;border-radius:12px;background:#fff;padding:10px;display:block;margin:0 auto 12px}
    .qr-box p{margin:0;font-size:13px;color:#94a3b8}
    .ios-guide{margin-top:24px;padding:16px 18px;border-radius:14px;background:rgba(37,99,235,.1);border:1px solid rgba(59,130,246,.28);font-size:13px;color:#cbd5e1;line-height:1.7}
    .ios-guide strong{color:#93c5fd}
    .back{color:#94a3b8;text-decoration:none;font-size:13px}
    .back:hover{color:#fff}
    @media(max-width:760px){.grid{grid-template-columns:1fr}.wrap{padding:24px}h1{font-size:25px}.feats{grid-template-columns:1fr}}
  </style>
</head>
<body>
  <main class="wrap">
    <div class="top">
      <a class="brand" href="/">
        <img src="/pwa-icon.svg" width="32" height="32" alt="" />
        <span>%s</span>
        <span class="ver">v%s</span>
      </a>
      <a class="back" href="/">← 返回网页影院</a>
    </div>
    <div class="grid">
      <div>
        <h1>原生影院 App，极速丝滑观影</h1>
        <p class="sub">%s</p>
        <ul class="feats">
          <li>原生 ExoPlayer / AVPlayer 硬件解码</li>
          <li>滑屏手势调进度、音量与长按 2 倍速</li>
          <li>实时弹幕、多线路 10 秒超时无感切源</li>
          <li>自动同步续播进度、收藏与防失联域名</li>
        </ul>
        <div class="btns">
          %s
          <a class="btn secondary" href="%s">
            <svg width="17" height="17" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M18.71 19.5c-.83 1.24-1.71 2.45-3.05 2.47-1.34.03-1.77-.79-3.29-.79-1.53 0-2 .77-3.27.82-1.31.05-2.3-1.32-3.14-2.53C4.25 17 2.94 12.45 4.7 9.39c.87-1.52 2.43-2.48 4.12-2.51 1.28-.02 2.5.87 3.29.87.78 0 2.26-1.07 3.81-.91.65.03 2.47.26 3.64 1.98-.09.06-2.17 1.28-2.15 3.81.03 3.02 2.65 4.03 2.68 4.04-.03.07-.42 1.44-1.38 2.83M15.96 6.33c.67-.81 1.12-1.94.99-3.08-.96.04-2.13.64-2.82 1.45-.61.71-1.15 1.86-1 2.97 1.07.08 2.16-.54 2.83-1.34"/></svg>
            iOS 免签极速版安装
          </a>
        </div>
      </div>
      <div class="qr-box">
        <img src="https://api.qrserver.com/v1/create-qr-code/?size=200x200&margin=4&data=%s" alt="手机扫码下载 App" />
        <p>手机微信 / 浏览器扫码直达下载页</p>
      </div>
    </div>
    <div class="ios-guide">
      <strong>iPhone / iPad 安装说明（免费永不掉签）：</strong>使用 Safari 点击「iOS 免签极速版安装」下载描述文件 → 打开手机 <b>设置 → 通用 → VPN 与设备管理</b> → 点击已下载的描述文件完成安装，桌面即出现全屏原生体验图标。
    </div>
  </main>
</body>
</html>`, appName, appName, ver, notes, androidBtn, iosURL, qrTarget)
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
			siteCfg := deps.Community.GetSiteConfig(r.Context(), deps.Config.App.Name)
			boot, _ := deps.Catalog.Bootstrap(r.Context(), siteCfg.SiteName)
			links, _ := deps.Community.ListFriendLinks(r.Context(), true)
			data := map[string]any{
				"site":         boot,
				"site_config":  siteCfg,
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
			if r.URL.Query().Get("theme") != "" {
				w.Header().Set("Cache-Control", "public, max-age=300, must-revalidate")
			} else {
				w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			}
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

}
