package theme

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestThemeEngineAllFiveOfficialThemes(t *testing.T) {
	themesDir := filepath.Join("..", "..", "themes")
	eng, err := NewEngine(themesDir, "default")
	if err != nil {
		t.Fatalf("init default theme: %v", err)
	}

	expectedIDs := []string{"default", "aurora-light", "netflix-stream", "anime-sakura", "classic-portal"}
	avail := eng.ListAvailable()
	found := map[string]bool{}
	for _, m := range avail {
		found[m.ID] = true
	}
	for _, id := range expectedIDs {
		if !found[id] {
			t.Fatalf("expected official theme %q in ListAvailable(), got %+v", id, avail)
		}
	}
	if !eng.HasTemplate("pages/home.html") {
		t.Fatalf("expected pages/home.html to exist")
	}
	if eng.HasTemplate("../secret.txt") {
		t.Fatalf("path traversal must return false")
	}

	sampleVideo := map[string]any{
		"ID":          1,
		"Slug":        "demo-film",
		"Title":       "星际测试",
		"SubTitle":    "Demo Film",
		"PosterURL":   "",
		"BackdropURL": "",
		"Synopsis":    "一部用于测试全部 5 套主题渲染完整性的示例影片。",
		"ReleaseYear": 2025,
		"Region":      "中国大陆",
		"Remarks":     "4K HDR",
		"Rating":      9.2,
		"HitsTotal":   1280,
	}
	sampleData := map[string]any{
		"site": map[string]any{
			"Categories": []map[string]any{
				{"ID": 1, "Name": "电影", "Slug": "movies"},
				{"ID": 2, "Name": "动漫", "Slug": "anime"},
			},
		},
		"home": map[string]any{
			"Featured": []any{sampleVideo, sampleVideo},
			"Latest":   []any{sampleVideo},
			"Hot":      []any{sampleVideo},
			"Sections": []map[string]any{
				{
					"Category": map[string]any{"ID": 1, "Name": "电影", "Slug": "movies"},
					"Videos":   []any{sampleVideo},
				},
			},
		},
	}

	markers := map[string]string{
		"default":        "hero-grid",
		"aurora-light":   "#2563EB",
		"netflix-stream": "sx-billboard",
		"anime-sakura":   "sk-hero-split",
		"classic-portal": "cp-portal-block",
	}

	for _, id := range expectedIDs {
		if err := eng.SwitchTheme(id); err != nil {
			t.Fatalf("SwitchTheme(%q): %v", id, err)
		}
		if eng.ActiveManifest().ID != id {
			t.Fatalf("expected active %q, got %q", id, eng.ActiveManifest().ID)
		}
		html, err := eng.RenderToString("pages/home.html", sampleData)
		if err != nil {
			t.Fatalf("render %q pages/home.html: %v", id, err)
		}
		if !strings.Contains(html, markers[id]) {
			t.Fatalf("theme %q output missing expected layout marker %q", id, markers[id])
		}
		if !strings.Contains(html, "9.2") || strings.Contains(html, "9.200000") {
			t.Fatalf("theme %q rating formatting check failed", id)
		}
		if !strings.Contains(html, `rel="manifest"`) || !strings.Contains(html, `class="mobile-tabbar"`) {
			t.Fatalf("theme %q missing PWA manifest or mobile-tabbar", id)
		}
	}
}
