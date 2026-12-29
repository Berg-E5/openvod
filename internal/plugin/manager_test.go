package plugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

func TestGojaSandboxHookKVTimeoutAndAllowlist(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_ = db.AutoMigrate(&domain.PluginRecord{}, &domain.PluginKV{})

	tmpDir := t.TempDir()

	// 1. Valid plugin exercising KV storage, allowlist blocking, and payload mutation
	p1Dir := filepath.Join(tmpDir, "kv-and-rewrite")
	_ = os.MkdirAll(p1Dir, 0o755)
	_ = os.WriteFile(filepath.Join(p1Dir, "plugin.json"), []byte(`{
		"id": "kv-and-rewrite",
		"name": "KV & Rewrite Test",
		"version": "1.0.0",
		"runtime": "goja_js",
		"entry": "main.js",
		"hooks": ["play.before_resolve"],
		"permissions": { "http_allowlist": ["allowed.example"], "kv_storage": true, "max_exec_ms": 500 }
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(p1Dir, "main.js"), []byte(`
		openvod.on("play.before_resolve", function(ctx) {
			var prev = openvod.kv.get("hits") || 0;
			openvod.kv.set("hits", prev + 1);
			var blocked = openvod.http.get("https://evil.internal/secret", {});
			ctx.blocked_err = blocked.error || "";
			ctx.kv_hits = openvod.kv.get("hits");
			ctx.play_url = ctx.play_url + "?via=plugin";
			return ctx;
		});
	`), 0o644)

	// 2. Infinite loop plugin to prove timeout isolation works
	p2Dir := filepath.Join(tmpDir, "infinite-loop")
	_ = os.MkdirAll(p2Dir, 0o755)
	_ = os.WriteFile(filepath.Join(p2Dir, "plugin.json"), []byte(`{
		"id": "infinite-loop",
		"name": "Infinite Loop Test",
		"version": "1.0.0",
		"runtime": "goja_js",
		"entry": "main.js",
		"hooks": ["play.before_resolve"],
		"permissions": { "max_exec_ms": 120 }
	}`), 0o644)
	_ = os.WriteFile(filepath.Join(p2Dir, "main.js"), []byte(`
		openvod.on("play.before_resolve", function(ctx) {
			while (true) {}
		});
	`), 0o644)

	mgr := NewManager(tmpDir, db, nil)
	if err := mgr.LoadAll(); err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}

	out, err := mgr.RunHook(context.Background(), "play.before_resolve", map[string]any{
		"play_url": "https://cdn.test/video.m3u8",
	})
	if err != nil {
		t.Fatalf("RunHook error: %v", err)
	}
	if out["play_url"] != "https://cdn.test/video.m3u8?via=plugin" {
		t.Fatalf("expected rewritten play_url, got %v", out["play_url"])
	}
	if out["blocked_err"] == "" {
		t.Fatal("expected http_allowlist to block evil.internal")
	}

	// Disable plugin hot and confirm hook stops mutating
	if err := mgr.SetEnabled(context.Background(), "kv-and-rewrite", false); err != nil {
		t.Fatalf("SetEnabled(false) failed: %v", err)
	}
	out2, _ := mgr.RunHook(context.Background(), "play.before_resolve", map[string]any{
		"play_url": "https://cdn.test/raw.m3u8",
	})
	if out2["play_url"] != "https://cdn.test/raw.m3u8" {
		t.Fatalf("disabled plugin should not mutate play_url, got %v", out2["play_url"])
	}
}
