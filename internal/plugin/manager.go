package plugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"gorm.io/gorm"
)

var safePluginIDRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{2,64}$`)

type Manifest struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Runtime     string          `json:"runtime"` // goja_js
	Entry       string          `json:"entry"`
	Description string          `json:"description,omitempty"`
	Category    string          `json:"category,omitempty"`
	Author      string          `json:"author,omitempty"`
	Hooks       []string        `json:"hooks"`
	Permissions PermissionsSpec `json:"permissions"`
}

type PermissionsSpec struct {
	HTTPAllowlist   []string `json:"http_allowlist"`
	KVStorage       bool     `json:"kv_storage"`
	CatalogRead     bool     `json:"catalog_read"`
	PublicRoutes    bool     `json:"public_routes"`
	AdminRoutes     bool     `json:"admin_routes"`
	MigrationDriver bool     `json:"migration_driver"`
	MaxExecMS       int      `json:"max_exec_ms"`
}

type PluginState struct {
	Manifest     Manifest       `json:"manifest"`
	IsEnabled    bool           `json:"is_enabled"`
	ConfigValues map[string]any `json:"config_values"`
}

// HostBridges exposes optional permission-gated host capabilities to Goja plugins.
type HostBridges struct {
	ListCategories func(ctx context.Context) ([]map[string]any, error)
	ListVideos     func(ctx context.Context, opts map[string]any) (map[string]any, error)
	GetVideoDetail func(ctx context.Context, id int64) (map[string]any, error)
	ImportMacCMS   func(ctx context.Context, opts map[string]any) (map[string]any, error)
}

type RouteRequest struct {
	Method   string            `json:"method"`
	Path     string            `json:"path"`
	BaseURL  string            `json:"base_url"`
	SiteName string            `json:"site_name"`
	Query    map[string]string `json:"query"`
	Body     map[string]any    `json:"body"`
}

type RouteResponse struct {
	Status      int
	ContentType string
	Body        any
}

type registeredRoute struct {
	Public  bool
	Handler goja.Callable
}

type loadedPlugin struct {
	mu       sync.Mutex
	dir      string
	manifest Manifest
	config   map[string]any
	vm       *goja.Runtime
	handlers map[string][]goja.Callable
	routes   map[string]registeredRoute // "GET /vod" -> handler
}

type Manager struct {
	mu         sync.RWMutex
	pluginsDir string
	storeDir   string
	db         *gorm.DB
	bridges    HostBridges
	plugins    map[string]*loadedPlugin
	catalog    map[string]Manifest
	dirs       map[string]string
	httpClient *http.Client
	logger     *slog.Logger
}

func NewManager(pluginsDir string, db *gorm.DB, logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		pluginsDir: pluginsDir,
		storeDir:   "./store",
		db:         db,
		plugins:    make(map[string]*loadedPlugin),
		catalog:    make(map[string]Manifest),
		dirs:       make(map[string]string),
		httpClient: security.NewSSRFSafeHTTPClient(8 * time.Second),
		logger:     logger,
	}
}

func (m *Manager) SetStoreDir(dir string) {
	if dir != "" {
		m.storeDir = dir
	}
}

func (m *Manager) SetHostBridges(b HostBridges) {
	m.mu.Lock()
	m.bridges = b
	m.mu.Unlock()
}

func (m *Manager) LoadAll() error {
	entries, err := os.ReadDir(m.pluginsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(m.pluginsDir, e.Name())
		manifest, err := readManifest(dir)
		if err != nil {
			m.logger.Warn("skip invalid plugin dir", "dir", dir, "err", err)
			continue
		}

		m.mu.Lock()
		m.catalog[manifest.ID] = manifest
		m.dirs[manifest.ID] = dir
		m.mu.Unlock()

		enabled := true
		cfg := map[string]any{}
		if m.db != nil {
			var rec domain.PluginRecord
			if err := m.db.First(&rec, "id = ?", manifest.ID).Error; err == gorm.ErrRecordNotFound {
				rec = domain.PluginRecord{
					ID:           manifest.ID,
					Name:         manifest.Name,
					Version:      manifest.Version,
					Runtime:      manifest.Runtime,
					ConfigValues: domain.JSONMap{},
					IsEnabled:    true,
					InstalledAt:  time.Now(),
				}
				_ = m.db.Create(&rec).Error
			} else if err == nil {
				enabled = rec.IsEnabled
				if rec.ConfigValues != nil {
					cfg = rec.ConfigValues
				}
			}
		}

		if enabled {
			if err := m.LoadPlugin(dir, cfg); err != nil {
				m.logger.Warn("failed to load plugin", "id", manifest.ID, "err", err)
			}
		}
	}
	return nil
}

func readManifest(dir string) (Manifest, error) {
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("parse plugin.json: %w", err)
	}
	if manifest.Runtime == "" {
		manifest.Runtime = "goja_js"
	}
	if manifest.Runtime != "goja_js" {
		return Manifest{}, fmt.Errorf("unsupported plugin runtime %q", manifest.Runtime)
	}
	if manifest.Entry == "" {
		manifest.Entry = "main.js"
	}
	if manifest.Permissions.MaxExecMS <= 0 {
		manifest.Permissions.MaxExecMS = 2000
	}
	return manifest, nil
}

func (m *Manager) LoadPlugin(dir string, cfg map[string]any) error {
	manifest, err := readManifest(dir)
	if err != nil {
		return err
	}

	scriptBytes, err := os.ReadFile(filepath.Join(dir, manifest.Entry))
	if err != nil {
		return fmt.Errorf("read entry %s: %w", manifest.Entry, err)
	}

	if cfg == nil {
		cfg = map[string]any{}
	}

	lp := &loadedPlugin{
		dir:      dir,
		manifest: manifest,
		config:   cfg,
		vm:       goja.New(),
		handlers: make(map[string][]goja.Callable),
		routes:   make(map[string]registeredRoute),
	}

	m.injectSandboxAPI(lp)

	timer := time.AfterFunc(time.Duration(manifest.Permissions.MaxExecMS)*time.Millisecond, func() {
		lp.vm.Interrupt("plugin init timeout")
	})
	_, runErr := lp.vm.RunString(string(scriptBytes))
	timer.Stop()
	lp.vm.ClearInterrupt()
	if runErr != nil {
		return fmt.Errorf("init plugin %s: %w", manifest.ID, runErr)
	}

	m.mu.Lock()
	m.catalog[manifest.ID] = manifest
	m.dirs[manifest.ID] = dir
	m.plugins[manifest.ID] = lp
	m.mu.Unlock()
	m.logger.Info("loaded goja plugin", "id", manifest.ID, "version", manifest.Version)
	return nil
}

func (m *Manager) SetEnabled(ctx context.Context, pluginID string, enabled bool) error {
	m.mu.RLock()
	dir, exists := m.dirs[pluginID]
	m.mu.RUnlock()
	if !exists {
		return fmt.Errorf("plugin %q not found", pluginID)
	}

	cfg := map[string]any{}
	if m.db != nil {
		var rec domain.PluginRecord
		if err := m.db.WithContext(ctx).First(&rec, "id = ?", pluginID).Error; err == nil {
			if rec.ConfigValues != nil {
				cfg = rec.ConfigValues
			}
			_ = m.db.WithContext(ctx).Model(&rec).Update("is_enabled", enabled).Error
		}
	}

	if !enabled {
		m.mu.Lock()
		delete(m.plugins, pluginID)
		m.mu.Unlock()
		return nil
	}
	return m.LoadPlugin(dir, cfg)
}

func (m *Manager) UpdateConfig(ctx context.Context, pluginID string, cfg map[string]any) error {
	m.mu.RLock()
	dir, exists := m.dirs[pluginID]
	_, isActive := m.plugins[pluginID]
	m.mu.RUnlock()
	if !exists {
		return fmt.Errorf("plugin %q not found", pluginID)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	if m.db != nil {
		_ = m.db.WithContext(ctx).Model(&domain.PluginRecord{}).
			Where("id = ?", pluginID).
			Update("config_values", domain.JSONMap(cfg)).Error
	}
	if isActive {
		return m.LoadPlugin(dir, cfg)
	}
	return nil
}

func (m *Manager) UninstallPlugin(ctx context.Context, pluginID string) error {
	if !safePluginIDRe.MatchString(pluginID) {
		return errors.New("invalid plugin id")
	}
	m.mu.Lock()
	dir := m.dirs[pluginID]
	delete(m.plugins, pluginID)
	delete(m.catalog, pluginID)
	delete(m.dirs, pluginID)
	m.mu.Unlock()

	if m.db != nil {
		_ = m.db.WithContext(ctx).Where("plugin_id = ?", pluginID).Delete(&domain.PluginKV{}).Error
		_ = m.db.WithContext(ctx).Delete(&domain.PluginRecord{}, "id = ?", pluginID).Error
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	return nil
}

// InvokeRoute executes a plugin-registered HTTP route handler inside its isolated Goja VM.
func (m *Manager) InvokeRoute(_ context.Context, pluginID string, isPublicCall bool, req RouteRequest) (*RouteResponse, error) {
	m.mu.RLock()
	lp, ok := m.plugins[pluginID]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("plugin %q not loaded or disabled", pluginID)
	}

	routeKey := strings.ToUpper(req.Method) + " /" + strings.TrimPrefix(req.Path, "/")
	lp.mu.Lock()
	defer lp.mu.Unlock()

	reg, exists := lp.routes[routeKey]
	if !exists {
		return nil, fmt.Errorf("plugin %q route %q not found", pluginID, routeKey)
	}
	if isPublicCall && (!reg.Public || !lp.manifest.Permissions.PublicRoutes) {
		return nil, errors.New("route is admin-only")
	}
	if !isPublicCall && !lp.manifest.Permissions.AdminRoutes && !reg.Public {
		return nil, errors.New("plugin does not declare admin_routes permission")
	}

	timeout := time.Duration(lp.manifest.Permissions.MaxExecMS) * time.Millisecond
	if timeout < time.Second {
		timeout = 2 * time.Second
	}
	timer := time.AfterFunc(timeout, func() {
		lp.vm.Interrupt("plugin route timeout")
	})
	resVal, err := reg.Handler(goja.Undefined(), lp.vm.ToValue(map[string]any{
		"method":    req.Method,
		"path":      req.Path,
		"base_url":  req.BaseURL,
		"site_name": req.SiteName,
		"query":     req.Query,
		"body":      req.Body,
	}))
	timer.Stop()
	lp.vm.ClearInterrupt()
	if err != nil {
		return nil, fmt.Errorf("plugin route error: %w", err)
	}

	resp := &RouteResponse{Status: http.StatusOK, ContentType: "application/json; charset=utf-8"}
	if resVal == nil || goja.IsUndefined(resVal) || goja.IsNull(resVal) {
		resp.Body = map[string]any{"ok": true}
		return resp, nil
	}
	exported := resVal.Export()
	if rm, ok := exported.(map[string]any); ok {
		if st, ok := rm["_status"].(int64); ok && st >= 100 && st < 600 {
			resp.Status = int(st)
		}
		if ct, ok := rm["_content_type"].(string); ok && ct != "" {
			resp.ContentType = ct
		}
		if body, hasBody := rm["_body"]; hasBody {
			resp.Body = body
			return resp, nil
		}
	}
	resp.Body = exported
	return resp, nil
}

func (m *Manager) InstallFromZip(ctx context.Context, r io.ReaderAt, size int64) (*Manifest, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("invalid plugin zip: %w", err)
	}

	var manifestFile *zip.File
	var stripPrefix string
	for _, f := range zr.File {
		name := filepath.ToSlash(strings.TrimPrefix(f.Name, "./"))
		if name == "plugin.json" {
			manifestFile = f
			break
		}
		if strings.HasSuffix(name, "/plugin.json") && strings.Count(name, "/") == 1 {
			manifestFile = f
			stripPrefix = strings.TrimSuffix(name, "plugin.json")
			break
		}
	}
	if manifestFile == nil {
		return nil, errors.New("plugin zip missing plugin.json")
	}

	rc, err := manifestFile.Open()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(rc, 512<<10))
	rc.Close()
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("invalid plugin.json: %w", err)
	}
	if !safePluginIDRe.MatchString(manifest.ID) {
		return nil, fmt.Errorf("invalid plugin id %q", manifest.ID)
	}

	destDir := filepath.Join(m.pluginsDir, manifest.ID)
	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}

	for _, f := range zr.File {
		name := filepath.ToSlash(strings.TrimPrefix(f.Name, "./"))
		if stripPrefix != "" {
			if !strings.HasPrefix(name, stripPrefix) {
				continue
			}
			name = strings.TrimPrefix(name, stripPrefix)
		}
		name = strings.TrimPrefix(name, "/")
		if name == "" || strings.HasPrefix(name, "__MACOSX") {
			continue
		}
		cleanRel := filepath.Clean(filepath.FromSlash(name))
		if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
			return nil, fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		target := filepath.Join(destDir, cleanRel)
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(target), 0o755)
		src, err := f.Open()
		if err != nil {
			return nil, err
		}
		dst, err := os.Create(target)
		if err != nil {
			src.Close()
			return nil, err
		}
		_, err = io.Copy(dst, io.LimitReader(src, 5<<20))
		dst.Close()
		src.Close()
		if err != nil {
			return nil, err
		}
	}

	if err := m.LoadPlugin(destDir, map[string]any{}); err != nil {
		return nil, err
	}
	if m.db != nil {
		_ = m.db.WithContext(ctx).Save(&domain.PluginRecord{
			ID:           manifest.ID,
			Name:         manifest.Name,
			Version:      manifest.Version,
			Runtime:      "goja_js",
			ConfigValues: domain.JSONMap{},
			IsEnabled:    true,
			InstalledAt:  time.Now(),
		}).Error
	}
	return &manifest, nil
}

func (m *Manager) injectSandboxAPI(lp *loadedPlugin) {
	allowHosts := make(map[string]struct{}, len(lp.manifest.Permissions.HTTPAllowlist))
	for _, h := range lp.manifest.Permissions.HTTPAllowlist {
		allowHosts[strings.ToLower(strings.TrimSpace(h))] = struct{}{}
	}

	doHTTP := func(method, rawURL string, opts map[string]any) map[string]any {
		u, err := url.Parse(rawURL)
		if err != nil {
			return map[string]any{"status": 0, "error": "invalid url"}
		}
		if _, allowed := allowHosts[strings.ToLower(u.Hostname())]; !allowed {
			return map[string]any{"status": 0, "error": "host not in plugin http_allowlist: " + u.Hostname()}
		}
		var bodyReader io.Reader
		if opts != nil {
			if bodyStr, ok := opts["body"].(string); ok {
				bodyReader = bytes.NewBufferString(bodyStr)
			}
		}
		req, err := http.NewRequest(method, rawURL, bodyReader)
		if err != nil {
			return map[string]any{"status": 0, "error": err.Error()}
		}
		if opts != nil {
			if headers, ok := opts["headers"].(map[string]any); ok {
				for k, v := range headers {
					if sv, ok := v.(string); ok {
						req.Header.Set(k, sv)
					}
				}
			}
		}
		resp, err := m.httpClient.Do(req)
		if err != nil {
			return map[string]any{"status": 0, "error": err.Error()}
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return map[string]any{"status": resp.StatusCode, "body": string(b)}
	}

	kvObj := map[string]any{
		"get": func(key string) any {
			if !lp.manifest.Permissions.KVStorage || m.db == nil {
				return nil
			}
			var rec domain.PluginKV
			if err := m.db.Where("plugin_id = ? AND k = ?", lp.manifest.ID, key).First(&rec).Error; err != nil {
				return nil
			}
			return rec.V["val"]
		},
		"set": func(key string, val any) bool {
			if !lp.manifest.Permissions.KVStorage || m.db == nil || strings.TrimSpace(key) == "" {
				return false
			}
			rec := domain.PluginKV{
				PluginID:  lp.manifest.ID,
				K:         key,
				V:         domain.JSONMap{"val": val},
				UpdatedAt: time.Now(),
			}
			return m.db.Save(&rec).Error == nil
		},
		"del": func(key string) bool {
			if !lp.manifest.Permissions.KVStorage || m.db == nil {
				return false
			}
			return m.db.Where("plugin_id = ? AND k = ?", lp.manifest.ID, key).Delete(&domain.PluginKV{}).Error == nil
		},
	}

	catalogObj := map[string]any{
		"categories": func() any {
			if !lp.manifest.Permissions.CatalogRead || m.bridges.ListCategories == nil {
				return []any{}
			}
			res, err := m.bridges.ListCategories(context.Background())
			if err != nil {
				return []any{}
			}
			return res
		},
		"listVideos": func(opts map[string]any) any {
			if !lp.manifest.Permissions.CatalogRead || m.bridges.ListVideos == nil {
				return map[string]any{"items": []any{}, "total": 0}
			}
			res, err := m.bridges.ListVideos(context.Background(), opts)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return res
		},
		"getVideoDetail": func(id int64) any {
			if !lp.manifest.Permissions.CatalogRead || m.bridges.GetVideoDetail == nil {
				return nil
			}
			res, err := m.bridges.GetVideoDetail(context.Background(), id)
			if err != nil {
				return nil
			}
			return res
		},
	}

	migratorObj := map[string]any{
		"importMacCMSv10": func(opts map[string]any) any {
			if !lp.manifest.Permissions.MigrationDriver || m.bridges.ImportMacCMS == nil {
				return map[string]any{"error": "plugin lacks migration_driver permission"}
			}
			res, err := m.bridges.ImportMacCMS(context.Background(), opts)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return res
		},
	}

	registerRoute := func(method, path string, isPublic bool, cb goja.Value) {
		if fn, ok := goja.AssertFunction(cb); ok {
			key := strings.ToUpper(strings.TrimSpace(method)) + " /" + strings.TrimPrefix(strings.TrimSpace(path), "/")
			lp.routes[key] = registeredRoute{Public: isPublic, Handler: fn}
		}
	}

	openvodObj := map[string]any{
		"on": func(hookName string, cb goja.Value) {
			if fn, ok := goja.AssertFunction(cb); ok {
				lp.handlers[hookName] = append(lp.handlers[hookName], fn)
			}
		},
		"route": func(method, path string, cb goja.Value) {
			registerRoute(method, path, true, cb)
		},
		"adminRoute": func(method, path string, cb goja.Value) {
			registerRoute(method, path, false, cb)
		},
		"config": func() map[string]any { return lp.config },
		"kv":     kvObj,
		"catalog": catalogObj,
		"migrator": migratorObj,
		"log": map[string]any{
			"info": func(msg string) { m.logger.Info("[plugin] "+msg, "plugin_id", lp.manifest.ID) },
			"warn": func(msg string) { m.logger.Warn("[plugin] "+msg, "plugin_id", lp.manifest.ID) },
		},
		"http": map[string]any{
			"get":  func(rawURL string, opts map[string]any) map[string]any { return doHTTP(http.MethodGet, rawURL, opts) },
			"post": func(rawURL string, opts map[string]any) map[string]any { return doHTTP(http.MethodPost, rawURL, opts) },
		},
	}

	_ = lp.vm.Set("openvod", openvodObj)
}

func (m *Manager) RunHook(_ context.Context, hookName string, payload map[string]any) (map[string]any, error) {
	m.mu.RLock()
	snapshot := make([]*loadedPlugin, 0, len(m.plugins))
	for _, lp := range m.plugins {
		snapshot = append(snapshot, lp)
	}
	m.mu.RUnlock()

	current := payload
	for _, lp := range snapshot {
		lp.mu.Lock()
		callbacks := lp.handlers[hookName]
		for _, fn := range callbacks {
			timer := time.AfterFunc(time.Duration(lp.manifest.Permissions.MaxExecMS)*time.Millisecond, func() {
				lp.vm.Interrupt("hook execution timeout")
			})
			res, err := fn(goja.Undefined(), lp.vm.ToValue(current))
			timer.Stop()
			lp.vm.ClearInterrupt()

			if err != nil {
				m.logger.Warn("plugin hook error", "plugin_id", lp.manifest.ID, "hook", hookName, "err", err)
				continue
			}
			if res != nil && !goja.IsUndefined(res) && !goja.IsNull(res) {
				if outMap, ok := res.Export().(map[string]any); ok {
					current = outMap
				}
			}
		}
		lp.mu.Unlock()
	}
	return current, nil
}

func (m *Manager) ListManifests() []Manifest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Manifest, 0, len(m.plugins))
	for _, lp := range m.plugins {
		out = append(out, lp.manifest)
	}
	return out
}

func (m *Manager) ListStates() []PluginState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]PluginState, 0, len(m.catalog))
	for id, manifest := range m.catalog {
		lp, enabled := m.plugins[id]
		cfg := map[string]any{}
		if enabled && lp.config != nil {
			cfg = lp.config
		} else if m.db != nil {
			var rec domain.PluginRecord
			if err := m.db.First(&rec, "id = ?", id).Error; err == nil && rec.ConfigValues != nil {
				cfg = rec.ConfigValues
			}
		}
		out = append(out, PluginState{
			Manifest:     manifest,
			IsEnabled:    enabled,
			ConfigValues: cfg,
		})
	}
	return out
}
