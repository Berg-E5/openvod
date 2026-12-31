package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/infra/storage"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/plugin"
	"github.com/Berg-E5/openvod/internal/theme"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupTestRouter(t *testing.T) (http.Handler, *identity.Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	_ = database.EnsureDefaultMemberGroups(db)
	_ = database.SeedDefaults(db, true)

	cfg := &config.Config{}
	cfg.App.Name = "OpenVOD Test"
	cfg.App.Env = "development"
	cfg.App.AdminPath = "/panel-openvod"
	cfg.Database.Driver = "sqlite"
	cfg.Security.JWTSecret = "test-jwt-secret-1234567890"
	cfg.Security.PlaySignSecret = "test-sign-secret-1234567890"
	cfg.Security.PlaySignTTLSec = 600
	cfg.Security.RateLimitPerMinute = 600
	cfg.Security.AuthLimitPerMinute = 60

	mem := cache.NewMemoryStore()
	jwtMgr := security.NewJWTManager(cfg.Security.JWTSecret, time.Hour)
	signer := security.NewURLSigner(cfg.Security.PlaySignSecret, 600)
	idSvc := identity.NewService(db, jwtMgr, cfg, "")
	catSvc := catalog.NewService(db)
	commSvc := community.NewService(db)
	cmrcSvc := commerce.NewService(db)
	collSvc := collector.NewService(db)
	pbSvc := playback.NewService(db, nil, signer, nil)
	pm := plugin.NewManager("", db, nil)

	tmpMedia := t.TempDir()
	store, err := storage.NewDriver(config.StorageConfig{Driver: "local", LocalDir: tmpMedia, PublicBaseURL: "/media"})
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	tmpThemes := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmpThemes, "default", "pages"), 0o755)
	_ = os.WriteFile(filepath.Join(tmpThemes, "default", "theme.json"), []byte(`{"id":"default","name":"Default","version":"2.0.0","engine":"pongo2","author":"test"}`), 0o644)
	_ = os.WriteFile(filepath.Join(tmpThemes, "default", "pages", "home.html"), []byte(`<h1>{{ site_config.SiteName }}</h1>`), 0o644)
	themeEng, err := theme.NewEngine(tmpThemes, "default")
	if err != nil {
		t.Fatalf("theme engine: %v", err)
	}

	h := NewRouter(Dependencies{
		Config:    cfg,
		DB:        db,
		Cache:     mem,
		Storage:   store,
		Signer:    signer,
		Identity:  idSvc,
		Catalog:   catSvc,
		Playback:  pbSvc,
		Collector: collSvc,
		Community: commSvc,
		Commerce:  cmrcSvc,
		Theme:     themeEng,
		Plugins:   pm,
	})
	return h, idSvc, db
}

func TestRouterGzipHotCacheRBACAndBackup(t *testing.T) {
	h, idSvc, _ := setupTestRouter(t)

	// 1. Health + Gzip compression verification
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("health status %d", rr.Code)
	}
	if rr.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", rr.Header().Get("Content-Encoding"))
	}
	gz, err := gzip.NewReader(rr.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	body, _ := io.ReadAll(gz)
	_ = gz.Close()
	if !bytes.Contains(body, []byte(`"2.2.0"`)) {
		t.Fatalf("expected version 2.2.0 in health body: %s", string(body))
	}

	// 2. Hot public cache MISS -> HIT -> admin write auto-invalidation -> MISS
	r1 := httptest.NewRecorder()
	h.ServeHTTP(r1, httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil))
	if r1.Header().Get("X-OpenVOD-Cache") != "MISS" {
		t.Fatalf("expected first /public/home MISS, got %q", r1.Header().Get("X-OpenVOD-Cache"))
	}
	r2 := httptest.NewRecorder()
	h.ServeHTTP(r2, httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil))
	if r2.Header().Get("X-OpenVOD-Cache") != "HIT" {
		t.Fatalf("expected second /public/home HIT, got %q", r2.Header().Get("X-OpenVOD-Cache"))
	}

	// Login as seeded super_admin
	superLogin, err := idSvc.Login(context.Background(), identity.LoginRequest{Identifier: "admin", Password: "openvod123"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("super_admin login: %v", err)
	}

	// Create editor account via super_admin RBAC API
	createEditorBody := `{"username":"editor1","password":"password123","role":"editor"}`
	reqEd := httptest.NewRequest(http.MethodPost, "/api/v1/admin/admins", bytes.NewBufferString(createEditorBody))
	reqEd.Header.Set("Authorization", "Bearer "+superLogin.AccessToken)
	reqEd.Header.Set("Content-Type", "application/json")
	rrEd := httptest.NewRecorder()
	h.ServeHTTP(rrEd, reqEd)
	if rrEd.Code != http.StatusCreated {
		t.Fatalf("create editor failed %d: %s", rrEd.Code, rrEd.Body.String())
	}

	// Verify admin POST automatically bumped cache epoch -> /public/home is MISS again
	r3 := httptest.NewRecorder()
	h.ServeHTTP(r3, httptest.NewRequest(http.MethodGet, "/api/v1/public/home", nil))
	if r3.Header().Get("X-OpenVOD-Cache") != "MISS" {
		t.Fatalf("expected MISS after admin mutation, got %q", r3.Header().Get("X-OpenVOD-Cache"))
	}

	// 3. RBAC enforcement: editor allowed on /admin/categories, forbidden (403) on /admin/admins & /admin/ops/backup
	edLogin, err := idSvc.Login(context.Background(), identity.LoginRequest{Identifier: "editor1", Password: "password123"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("editor login: %v", err)
	}
	reqCat := httptest.NewRequest(http.MethodGet, "/api/v1/admin/categories", nil)
	reqCat.Header.Set("Authorization", "Bearer "+edLogin.AccessToken)
	rrCat := httptest.NewRecorder()
	h.ServeHTTP(rrCat, reqCat)
	if rrCat.Code != http.StatusOK {
		t.Fatalf("editor should access categories, got %d", rrCat.Code)
	}

	reqForbid := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ops/backup?format=json", nil)
	reqForbid.Header.Set("Authorization", "Bearer "+edLogin.AccessToken)
	rrForbid := httptest.NewRecorder()
	h.ServeHTTP(rrForbid, reqForbid)
	if rrForbid.Code != http.StatusForbidden {
		t.Fatalf("editor should receive 403 on backup, got %d", rrForbid.Code)
	}

	// 4. Super-admin JSON backup download succeeds with valid JSON structure
	reqBak := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ops/backup?format=json", nil)
	reqBak.Header.Set("Authorization", "Bearer "+superLogin.AccessToken)
	rrBak := httptest.NewRecorder()
	h.ServeHTTP(rrBak, reqBak)
	if rrBak.Code != http.StatusOK {
		t.Fatalf("super_admin json backup failed %d: %s", rrBak.Code, rrBak.Body.String())
	}
	var parsed map[string]any
	if err := json.Unmarshal(rrBak.Body.Bytes(), &parsed); err != nil || parsed["version"] != "2.2.0" {
		t.Fatalf("invalid backup json: err=%v version=%v", err, parsed["version"])
	}

	// 4b. Editor forbidden on restore; super_admin JSON restore succeeds
	reqResForbid := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/restore", bytes.NewReader(rrBak.Body.Bytes()))
	reqResForbid.Header.Set("Authorization", "Bearer "+edLogin.AccessToken)
	reqResForbid.Header.Set("Content-Type", "application/json")
	rrResForbid := httptest.NewRecorder()
	h.ServeHTTP(rrResForbid, reqResForbid)
	if rrResForbid.Code != http.StatusForbidden {
		t.Fatalf("editor should receive 403 on restore, got %d", rrResForbid.Code)
	}

	reqRestore := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/restore", bytes.NewReader(rrBak.Body.Bytes()))
	reqRestore.Header.Set("Authorization", "Bearer "+superLogin.AccessToken)
	reqRestore.Header.Set("Content-Type", "application/json")
	rrRestore := httptest.NewRecorder()
	h.ServeHTTP(rrRestore, reqRestore)
	if rrRestore.Code != http.StatusOK {
		t.Fatalf("super_admin json restore failed %d: %s", rrRestore.Code, rrRestore.Body.String())
	}

	// 5. Prometheus /metrics + PWA /manifest.json, /sw.js & /poster-fallback.svg
	rrMet := httptest.NewRecorder()
	h.ServeHTTP(rrMet, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rrMet.Code != http.StatusOK || !bytes.Contains(rrMet.Body.Bytes(), []byte("openvod_http_requests_total")) || !bytes.Contains(rrMet.Body.Bytes(), []byte("openvod_cache_hits_total")) {
		t.Fatalf("invalid /metrics output (%d): %s", rrMet.Code, rrMet.Body.String())
	}
	rrMan := httptest.NewRecorder()
	h.ServeHTTP(rrMan, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rrMan.Code != http.StatusOK || !bytes.Contains(rrMan.Body.Bytes(), []byte(`"standalone"`)) {
		t.Fatalf("invalid /manifest.json (%d): %s", rrMan.Code, rrMan.Body.String())
	}
	rrSW := httptest.NewRecorder()
	h.ServeHTTP(rrSW, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if rrSW.Code != http.StatusOK || !bytes.Contains(rrSW.Body.Bytes(), []byte("openvod-pwa-v2")) {
		t.Fatalf("invalid /sw.js (%d)", rrSW.Code)
	}
	rrFallback := httptest.NewRecorder()
	h.ServeHTTP(rrFallback, httptest.NewRequest(http.MethodGet, "/poster-fallback.svg", nil))
	if rrFallback.Code != http.StatusOK || !bytes.Contains(rrFallback.Body.Bytes(), []byte("<svg")) {
		t.Fatalf("invalid /poster-fallback.svg (%d)", rrFallback.Code)
	}

	// Keep unused domain import check quiet if needed
	var _ domain.Category
}

func TestV2AdminFeaturesAndAuthFlow(t *testing.T) {
	h, idSvc, db := setupTestRouter(t)
	superLogin, err := idSvc.Login(context.Background(), identity.LoginRequest{Identifier: "ADMIN", Password: "openvod123"}, "127.0.0.1")
	if err != nil {
		t.Fatalf("case-insensitive admin login failed: %v", err)
	}
	authHdr := "Bearer " + superLogin.AccessToken

	// 1. Auth config + member case-insensitive register & login
	rrCfg := httptest.NewRecorder()
	h.ServeHTTP(rrCfg, httptest.NewRequest(http.MethodGet, "/api/v1/auth/config", nil))
	if rrCfg.Code != http.StatusOK || !bytes.Contains(rrCfg.Body.Bytes(), []byte(`"allow_register":true`)) {
		t.Fatalf("auth config failed %d: %s", rrCfg.Code, rrCfg.Body.String())
	}

	rrReg := httptest.NewRecorder()
	reqReg := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"AliceTest","email":"Alice@Example.COM","password":"password123"}`))
	reqReg.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rrReg, reqReg)
	if rrReg.Code != http.StatusCreated {
		t.Fatalf("register failed %d: %s", rrReg.Code, rrReg.Body.String())
	}
	// Duplicate username gives clean error
	rrDup := httptest.NewRecorder()
	reqDup := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"username":"alicetest","password":"password123"}`))
	reqDup.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rrDup, reqDup)
	if rrDup.Code != http.StatusBadRequest || !bytes.Contains(rrDup.Body.Bytes(), []byte("已被占用")) {
		t.Fatalf("expected friendly duplicate error, got %d: %s", rrDup.Code, rrDup.Body.String())
	}
	// Login by lowercased email
	rrLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"identifier":"alice@example.com","password":"password123"}`))
	reqLogin.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rrLogin, reqLogin)
	if rrLogin.Code != http.StatusOK {
		t.Fatalf("case-insensitive email login failed %d: %s", rrLogin.Code, rrLogin.Body.String())
	}

	// 2. Global Site Config
	reqSitePut := httptest.NewRequest(http.MethodPut, "/api/v1/admin/site/config", bytes.NewBufferString(`{"site_name":"LumaVOD 影院","icp_no":"沪ICP备000001号","footer_code":"<script>/*stat*/</script>"}`))
	reqSitePut.Header.Set("Authorization", authHdr)
	reqSitePut.Header.Set("Content-Type", "application/json")
	rrSitePut := httptest.NewRecorder()
	h.ServeHTTP(rrSitePut, reqSitePut)
	if rrSitePut.Code != http.StatusOK || !bytes.Contains(rrSitePut.Body.Bytes(), []byte("LumaVOD 影院")) {
		t.Fatalf("site config save failed %d: %s", rrSitePut.Code, rrSitePut.Body.String())
	}

	// 3. Image Upload
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, _ := mw.CreateFormFile("file", "poster.png")
	_, _ = fw.Write([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
	_ = mw.Close()
	reqImg := httptest.NewRequest(http.MethodPost, "/api/v1/admin/upload/image", &mpBuf)
	reqImg.Header.Set("Authorization", authHdr)
	reqImg.Header.Set("Content-Type", mw.FormDataContentType())
	rrImg := httptest.NewRecorder()
	h.ServeHTTP(rrImg, reqImg)
	if rrImg.Code != http.StatusCreated || !bytes.Contains(rrImg.Body.Bytes(), []byte("/media/images/")) {
		t.Fatalf("image upload failed %d: %s", rrImg.Code, rrImg.Body.String())
	}

	// 4. Data Replace dry-run + execute
	reqDRDry := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/data-replace", bytes.NewBufferString(`{"table":"videos","field":"poster_url","search":"peach.blender.org","replace":"cdn.lumavod.com","dry_run":true}`))
	reqDRDry.Header.Set("Authorization", authHdr)
	reqDRDry.Header.Set("Content-Type", "application/json")
	rrDRDry := httptest.NewRecorder()
	h.ServeHTTP(rrDRDry, reqDRDry)
	if rrDRDry.Code != http.StatusOK || !bytes.Contains(rrDRDry.Body.Bytes(), []byte(`"matched":1`)) {
		t.Fatalf("data replace dry-run failed %d: %s", rrDRDry.Code, rrDRDry.Body.String())
	}
	reqDRExec := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/data-replace", bytes.NewBufferString(`{"table":"videos","field":"poster_url","search":"peach.blender.org","replace":"cdn.lumavod.com","dry_run":false}`))
	reqDRExec.Header.Set("Authorization", authHdr)
	reqDRExec.Header.Set("Content-Type", "application/json")
	rrDRExec := httptest.NewRecorder()
	h.ServeHTTP(rrDRExec, reqDRExec)
	if rrDRExec.Code != http.StatusOK || !bytes.Contains(rrDRExec.Body.Bytes(), []byte(`"updated":1`)) {
		t.Fatalf("data replace exec failed %d: %s", rrDRExec.Code, rrDRExec.Body.String())
	}

	// 5. Video Recycle Bin: soft delete -> appears in recycle=1 -> restore -> back in normal list
	var vid domain.Video
	if err := db.First(&vid).Error; err != nil {
		t.Fatalf("seed video missing: %v", err)
	}
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/videos/1", nil)
	reqDel.Header.Set("Authorization", authHdr)
	rrDel := httptest.NewRecorder()
	h.ServeHTTP(rrDel, reqDel)
	if rrDel.Code != http.StatusOK {
		t.Fatalf("soft delete failed %d", rrDel.Code)
	}
	reqRec := httptest.NewRequest(http.MethodGet, "/api/v1/admin/videos?recycle=1", nil)
	reqRec.Header.Set("Authorization", authHdr)
	rrRec := httptest.NewRecorder()
	h.ServeHTTP(rrRec, reqRec)
	if rrRec.Code != http.StatusOK || !bytes.Contains(rrRec.Body.Bytes(), []byte(`"recycle_count":1`)) {
		t.Fatalf("recycle list failed %d: %s", rrRec.Code, rrRec.Body.String())
	}
	reqRes := httptest.NewRequest(http.MethodPost, "/api/v1/admin/videos/restore", bytes.NewBufferString(`{"ids":[1]}`))
	reqRes.Header.Set("Authorization", authHdr)
	reqRes.Header.Set("Content-Type", "application/json")
	rrRes := httptest.NewRecorder()
	h.ServeHTTP(rrRes, reqRes)
	if rrRes.Code != http.StatusOK || !bytes.Contains(rrRes.Body.Bytes(), []byte(`"restored":1`)) {
		t.Fatalf("restore failed %d: %s", rrRes.Code, rrRes.Body.String())
	}

	// 6. Online Theme Template File Editor + path-traversal rejection
	reqFiles := httptest.NewRequest(http.MethodGet, "/api/v1/admin/themes/default/files", nil)
	reqFiles.Header.Set("Authorization", authHdr)
	rrFiles := httptest.NewRecorder()
	h.ServeHTTP(rrFiles, reqFiles)
	if rrFiles.Code != http.StatusOK || !bytes.Contains(rrFiles.Body.Bytes(), []byte("pages/home.html")) {
		t.Fatalf("theme files failed %d: %s", rrFiles.Code, rrFiles.Body.String())
	}
	reqTrav := httptest.NewRequest(http.MethodGet, "/api/v1/admin/themes/default/file?path=../../go.mod", nil)
	reqTrav.Header.Set("Authorization", authHdr)
	rrTrav := httptest.NewRecorder()
	h.ServeHTTP(rrTrav, reqTrav)
	if rrTrav.Code != http.StatusBadRequest {
		t.Fatalf("expected path traversal blocked (400), got %d", rrTrav.Code)
	}
	reqSaveTpl := httptest.NewRequest(http.MethodPut, "/api/v1/admin/themes/default/file", bytes.NewBufferString(`{"path":"pages/home.html","content":"<h1>Updated V2</h1>"}`))
	reqSaveTpl.Header.Set("Authorization", authHdr)
	reqSaveTpl.Header.Set("Content-Type", "application/json")
	rrSaveTpl := httptest.NewRecorder()
	h.ServeHTTP(rrSaveTpl, reqSaveTpl)
	if rrSaveTpl.Code != http.StatusOK {
		t.Fatalf("theme save failed %d: %s", rrSaveTpl.Code, rrSaveTpl.Body.String())
	}

	// 7. V2.1 Dashboard Diagnostics & Smart Play-Source Optimizer HTTP routes
	reqDiag := httptest.NewRequest(http.MethodGet, "/api/v1/admin/dashboard/diagnostics", nil)
	reqDiag.Header.Set("Authorization", authHdr)
	rrDiag := httptest.NewRecorder()
	h.ServeHTTP(rrDiag, reqDiag)
	if rrDiag.Code != http.StatusOK || !bytes.Contains(rrDiag.Body.Bytes(), []byte(`"onboarding"`)) {
		t.Fatalf("dashboard diagnostics failed %d: %s", rrDiag.Code, rrDiag.Body.String())
	}

	reqOpt := httptest.NewRequest(http.MethodPost, "/api/v1/admin/play-sources/smart-optimize", bytes.NewBufferString(`{"auto_probe":false}`))
	reqOpt.Header.Set("Authorization", authHdr)
	reqOpt.Header.Set("Content-Type", "application/json")
	rrOpt := httptest.NewRecorder()
	h.ServeHTTP(rrOpt, reqOpt)
	if rrOpt.Code != http.StatusOK || !bytes.Contains(rrOpt.Body.Bytes(), []byte(`"items"`)) {
		t.Fatalf("smart optimize failed %d: %s", rrOpt.Code, rrOpt.Body.String())
	}

	// 8. V2.2 Mobile App Config API, /app download page & iOS mobileconfig profile
	reqAppPut := httptest.NewRequest(http.MethodPut, "/api/v1/admin/app/config", bytes.NewBufferString(`{"app_name":"LumaVOD","latest_version":"2.2.0","android_download_url":"https://lumavod.com/media/app/lumavod.apk","backup_domains":["https://lumavod.com"]}`))
	reqAppPut.Header.Set("Authorization", authHdr)
	reqAppPut.Header.Set("Content-Type", "application/json")
	rrAppPut := httptest.NewRecorder()
	h.ServeHTTP(rrAppPut, reqAppPut)
	if rrAppPut.Code != http.StatusOK {
		t.Fatalf("app config save failed %d: %s", rrAppPut.Code, rrAppPut.Body.String())
	}
	rrAppPub := httptest.NewRecorder()
	h.ServeHTTP(rrAppPub, httptest.NewRequest(http.MethodGet, "/api/v1/public/app/config", nil))
	if rrAppPub.Code != http.StatusOK || !bytes.Contains(rrAppPub.Body.Bytes(), []byte(`"LumaVOD"`)) {
		t.Fatalf("public app config failed %d: %s", rrAppPub.Code, rrAppPub.Body.String())
	}
	rrAppPage := httptest.NewRecorder()
	h.ServeHTTP(rrAppPage, httptest.NewRequest(http.MethodGet, "/app", nil))
	if rrAppPage.Code != http.StatusOK || !bytes.Contains(rrAppPage.Body.Bytes(), []byte("lumavod.apk")) {
		t.Fatalf("/app page failed %d", rrAppPage.Code)
	}
	rrMC := httptest.NewRecorder()
	h.ServeHTTP(rrMC, httptest.NewRequest(http.MethodGet, "/app/ios.mobileconfig", nil))
	if rrMC.Code != http.StatusOK || !bytes.Contains(rrMC.Body.Bytes(), []byte("com.apple.webClip.managed")) {
		t.Fatalf("ios mobileconfig failed %d", rrMC.Code)
	}
}
