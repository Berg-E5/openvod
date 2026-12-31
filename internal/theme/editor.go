package theme

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/flosch/pongo2/v6"
)

type ThemeFileEntry struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

var allowedThemeEditExts = map[string]bool{
	".html": true,
	".css":  true,
	".js":   true,
	".json": true,
	".svg":  true,
}

func (e *Engine) resolveThemeFile(themeID, relPath string) (string, string, error) {
	tid := strings.TrimSpace(themeID)
	if tid == "" || strings.Contains(tid, "..") || strings.ContainsAny(tid, `/\`) {
		return "", "", errors.New("无效的主题 ID")
	}
	rootDir, err := filepath.Abs(filepath.Join(e.themesDir, tid))
	if err != nil {
		return "", "", err
	}
	if _, err := os.Stat(filepath.Join(rootDir, "theme.json")); err != nil {
		return "", "", fmt.Errorf("主题 %q 不存在", tid)
	}
	if relPath == "" {
		return rootDir, "", nil
	}
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimPrefix(strings.TrimSpace(relPath), "/")))
	if cleaned == "." || strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) {
		return "", "", errors.New("非法文件路径")
	}
	ext := strings.ToLower(filepath.Ext(cleaned))
	if !allowedThemeEditExts[ext] {
		return "", "", errors.New("仅允许在线编辑 .html / .css / .js / .json / .svg 模板文件")
	}
	absTarget, err := filepath.Abs(filepath.Join(rootDir, cleaned))
	if err != nil {
		return "", "", err
	}
	relCheck, err := filepath.Rel(rootDir, absTarget)
	if err != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
		return "", "", errors.New("路径越界拒绝访问")
	}
	return rootDir, absTarget, nil
}

// ListThemeFiles lists editable template/asset files inside themes/<themeID>.
func (e *Engine) ListThemeFiles(themeID string) ([]ThemeFileEntry, error) {
	rootDir, _, err := e.resolveThemeFile(themeID, "")
	if err != nil {
		return nil, err
	}
	var out []ThemeFileEntry
	err = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return walkErr
		}
		if !allowedThemeEditExts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		rel, err := filepath.Rel(rootDir, path)
		if err != nil {
			return nil
		}
		info, _ := d.Info()
		var sz int64
		var mt string
		if info != nil {
			sz = info.Size()
			mt = info.ModTime().Format("2006-01-02 15:04:05")
		}
		out = append(out, ThemeFileEntry{
			Path:    filepath.ToSlash(rel),
			Size:    sz,
			ModTime: mt,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (e *Engine) ReadThemeFile(themeID, relPath string) (string, error) {
	_, absPath, err := e.resolveThemeFile(themeID, relPath)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return "", fmt.Errorf("读取文件失败: %w", err)
	}
	return string(raw), nil
}

// WriteThemeFile writes UTF-8 template/CSS content and immediately hot-reloads the Pongo2 cache if active.
func (e *Engine) WriteThemeFile(themeID, relPath, content string) error {
	if len(content) > 2<<20 {
		return errors.New("单文件大小不能超过 2MB")
	}
	_, absPath, err := e.resolveThemeFile(themeID, relPath)
	if err != nil {
		return err
	}
	if err := os.WriteFile(absPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("保存文件失败: %w", err)
	}
	if e.ActiveManifest().ID == strings.TrimSpace(themeID) {
		_ = e.ReloadActive()
	}
	return nil
}

// ReloadActive refreshes the active Pongo2 template set in-place while preserving active theme settings.
func (e *Engine) ReloadActive() error {
	e.mu.RLock()
	activeID := e.activeID
	savedSettings := make(map[string]any, len(e.settings))
	for k, v := range e.settings {
		savedSettings[k] = v
	}
	e.mu.RUnlock()

	dir := filepath.Join(e.themesDir, activeID)
	loader, err := pongo2.NewLocalFileSystemLoader(dir)
	if err != nil {
		return err
	}
	set := pongo2.NewSet(activeID, loader)
	e.mu.Lock()
	e.templateSet = set
	e.settings = savedSettings
	e.mu.Unlock()
	return nil
}
