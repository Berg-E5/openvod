package httpapi

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/cache"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"github.com/Berg-E5/openvod/internal/modules/catalog"
	"github.com/Berg-E5/openvod/internal/modules/collector"
	"github.com/Berg-E5/openvod/internal/modules/commerce"
	"github.com/Berg-E5/openvod/internal/modules/community"
	"github.com/Berg-E5/openvod/internal/modules/identity"
	"github.com/Berg-E5/openvod/internal/modules/playback"
	"github.com/Berg-E5/openvod/internal/plugin"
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

	h := NewRouter(Dependencies{
		Config:    cfg,
		DB:        db,
		Cache:     mem,
		Signer:    signer,
		Identity:  idSvc,
		Catalog:   catSvc,
		Playback:  pbSvc,
		Collector: collSvc,
		Community: commSvc,
		Commerce:  cmrcSvc,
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
	if !bytes.Contains(body, []byte(`"1.8.0"`)) {
		t.Fatalf("expected version 1.8.0 in health body: %s", string(body))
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
	if err := json.Unmarshal(rrBak.Body.Bytes(), &parsed); err != nil || parsed["version"] != "1.8.0" {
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
