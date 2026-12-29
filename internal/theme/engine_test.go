package theme

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeEngineDualThemesAndHotSwitch(t *testing.T) {
	themesDir := filepath.Join("..", "..", "themes")
	eng, err := NewEngine(themesDir, "default")
	if err != nil {
		t.Fatalf("init default theme: %v", err)
	}

	avail := eng.ListAvailable()
	found := map[string]bool{}
	for _, m := range avail {
		found[m.ID] = true
	}
	if !found["default"] || !found["aurora-light"] {
		t.Fatalf("expected both default and aurora-light themes, got %+v", avail)
	}
	if !eng.HasTemplate("pages/home.html") {
		t.Fatalf("expected pages/home.html to exist")
	}
	if eng.HasTemplate("../secret.txt") {
		t.Fatalf("path traversal must return false")
	}

	eng.ApplySettings(map[string]any{"site_title": "测试影院"})
	htmlDark, err := eng.RenderToString("pages/home.html", map[string]any{
		"site": map[string]any{"Categories": []any{}},
		"home": map[string]any{"Featured": []any{}, "Latest": []any{}, "Sections": []any{}},
	})
	if err != nil {
		t.Fatalf("render default home.html: %v", err)
	}
	if !strings.Contains(htmlDark, "测试影院") || !strings.Contains(htmlDark, `rel="manifest"`) {
		t.Fatalf("rendered default theme missing expected site title or PWA manifest")
	}

	// Zero-restart hot-switch to aurora-light
	if err := eng.SwitchTheme("aurora-light"); err != nil {
		t.Fatalf("switch to aurora-light: %v", err)
	}
	if eng.ActiveManifest().ID != "aurora-light" {
		t.Fatalf("expected active aurora-light, got %s", eng.ActiveManifest().ID)
	}
	htmlLight, err := eng.RenderToString("pages/home.html", map[string]any{
		"site": map[string]any{"Categories": []any{}},
		"home": map[string]any{"Featured": []any{}, "Latest": []any{}, "Sections": []any{}},
	})
	if err != nil {
		t.Fatalf("render aurora-light home.html: %v", err)
	}
	if !strings.Contains(htmlLight, "#2563EB") {
		t.Fatalf("expected aurora-light primary color #2563EB in rendered HTML")
	}
}
