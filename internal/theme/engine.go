package theme

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/flosch/pongo2/v6"
)

type SettingField struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Type    string `json:"type"` // string | color | number | textarea | boolean
	Default any    `json:"default"`
}

type Manifest struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	Engine         string         `json:"engine"` // pongo2
	Author         string         `json:"author"`
	SettingsSchema []SettingField `json:"settings_schema"`
}

type Engine struct {
	mu          sync.RWMutex
	themesDir   string
	activeID    string
	manifest    Manifest
	templateSet *pongo2.TemplateSet
	settings    map[string]any
}

func NewEngine(themesDir, activeThemeID string) (*Engine, error) {
	e := &Engine{
		themesDir: themesDir,
		settings:  map[string]any{},
	}
	if err := e.SwitchTheme(activeThemeID); err != nil {
		return nil, err
	}
	return e, nil
}

// SwitchTheme atomically swaps the active Pongo2 template set without restarting the server.
func (e *Engine) SwitchTheme(themeID string) error {
	if themeID == "" {
		themeID = "default"
	}
	dir := filepath.Join(e.themesDir, themeID)
	raw, err := os.ReadFile(filepath.Join(dir, "theme.json"))
	if err != nil {
		return fmt.Errorf("read theme.json for %q: %w", themeID, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return fmt.Errorf("parse theme.json for %q: %w", themeID, err)
	}

	loader, err := pongo2.NewLocalFileSystemLoader(dir)
	if err != nil {
		return fmt.Errorf("create template loader for %q: %w", themeID, err)
	}
	set := pongo2.NewSet(themeID, loader)

	defaults := map[string]any{}
	for _, field := range manifest.SettingsSchema {
		defaults[field.Key] = field.Default
	}

	e.mu.Lock()
	e.activeID = themeID
	e.manifest = manifest
	e.templateSet = set
	e.settings = defaults
	e.mu.Unlock()
	return nil
}

// ApplySettings merges user-configured settings over theme schema defaults in real time.
func (e *Engine) ApplySettings(values map[string]any) {
	if len(values) == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.settings == nil {
		e.settings = map[string]any{}
	}
	for k, v := range values {
		e.settings[k] = v
	}
}

func (e *Engine) Settings() map[string]any {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cp := make(map[string]any, len(e.settings))
	for k, v := range e.settings {
		cp[k] = v
	}
	return cp
}

func (e *Engine) ListAvailable() []Manifest {
	entries, err := os.ReadDir(e.themesDir)
	if err != nil {
		return nil
	}
	var out []Manifest
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(e.themesDir, entry.Name(), "theme.json"))
		if err != nil {
			continue
		}
		var m Manifest
		if err := json.Unmarshal(raw, &m); err == nil && m.ID != "" {
			out = append(out, m)
		}
	}
	return out
}

func (e *Engine) StaticDir() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return filepath.Join(e.themesDir, e.activeID, "static")
}

func (e *Engine) ActiveManifest() Manifest {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.manifest
}

// HasTemplate checks whether a relative template path (e.g. "pages/category_movie.html") exists inside the active theme directory.
func (e *Engine) HasTemplate(relPath string) bool {
	relPath = strings.TrimSpace(strings.TrimPrefix(filepath.ToSlash(relPath), "/"))
	if relPath == "" || strings.Contains(relPath, "..") {
		return false
	}
	e.mu.RLock()
	dir := filepath.Join(e.themesDir, e.activeID)
	e.mu.RUnlock()
	full := filepath.Join(dir, filepath.FromSlash(relPath))
	info, err := os.Stat(full)
	return err == nil && !info.IsDir()
}

func (e *Engine) RenderToString(templateFile string, data map[string]any) (string, error) {
	e.mu.RLock()
	set := e.templateSet
	themeSettings := make(map[string]any, len(e.settings))
	for k, v := range e.settings {
		themeSettings[k] = v
	}
	manifest := e.manifest
	e.mu.RUnlock()

	tpl, err := set.FromFile(templateFile)
	if err != nil {
		return "", fmt.Errorf("template load error (%s): %w", templateFile, err)
	}

	ctx := pongo2.Context{
		"theme":          manifest,
		"theme_settings": themeSettings,
	}
	for k, v := range data {
		ctx[k] = v
	}

	out, err := tpl.Execute(ctx)
	if err != nil {
		return "", fmt.Errorf("template render error (%s): %w", templateFile, err)
	}
	return out, nil
}

func (e *Engine) Render(w http.ResponseWriter, templateFile string, data map[string]any) {
	out, err := e.RenderToString(templateFile, data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(out))
}
