package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
)

type StoreApp struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Category    string   `json:"category"` // syndication | migration | seo | notification
	Author      string   `json:"author"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Official    bool     `json:"official"`
	Endpoint    string   `json:"endpoint,omitempty"`
	Installed   bool     `json:"installed"`
	IsEnabled   bool     `json:"is_enabled"`
}

type storeRegistry struct {
	Apps []StoreApp `json:"apps"`
}

// ListStoreApps reads the official Plugin Marketplace registry and enriches each app with local install status.
func (m *Manager) ListStoreApps() ([]StoreApp, error) {
	raw, err := os.ReadFile(filepath.Join(m.storeDir, "registry.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return []StoreApp{}, nil
		}
		return nil, err
	}
	var reg storeRegistry
	if err := json.Unmarshal(raw, &reg); err != nil {
		return nil, err
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	for i := range reg.Apps {
		id := reg.Apps[i].ID
		_, reg.Apps[i].Installed = m.catalog[id]
		_, reg.Apps[i].IsEnabled = m.plugins[id]
	}
	return reg.Apps, nil
}

// InstallFromStore copies an official marketplace plugin into plugins/<id>/, registers it in DB, and hot-loads its Goja VM.
func (m *Manager) InstallFromStore(ctx context.Context, pluginID string) (*Manifest, error) {
	if !safePluginIDRe.MatchString(pluginID) {
		return nil, fmt.Errorf("invalid plugin id %q", pluginID)
	}
	srcDir := filepath.Join(m.storeDir, "plugins", pluginID)
	manifest, err := readManifest(srcDir)
	if err != nil {
		return nil, fmt.Errorf("store plugin %q not found: %w", pluginID, err)
	}

	destDir := filepath.Join(m.pluginsDir, pluginID)
	if err := copyDir(srcDir, destDir); err != nil {
		return nil, fmt.Errorf("copy store plugin: %w", err)
	}

	if err := m.LoadPlugin(destDir, map[string]any{}); err != nil {
		return nil, err
	}
	if m.db != nil {
		_ = m.db.WithContext(ctx).Save(&domain.PluginRecord{
			ID:           manifest.ID,
			Name:         manifest.Name,
			Version:      manifest.Version,
			Runtime:      manifest.Runtime,
			ConfigValues: domain.JSONMap{},
			IsEnabled:    true,
			InstalledAt:  time.Now(),
		}).Error
	}
	return &manifest, nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copyDir(sp, dp); err != nil {
				return err
			}
			continue
		}
		in, err := os.Open(sp)
		if err != nil {
			return err
		}
		out, err := os.Create(dp)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}
