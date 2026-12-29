package database

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
)

func TestExportAndRestoreJSONBackup(t *testing.T) {
	ctx := context.Background()
	db1, err := Open(config.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "src.db")})
	if err != nil {
		t.Fatalf("connect src db: %v", err)
	}
	defer func() {
		if sqlDB, err := db1.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := AutoMigrate(db1); err != nil {
		t.Fatalf("migrate src db: %v", err)
	}
	cat := domain.Category{Name: "科幻片", Slug: "scifi", SortOrder: 1, IsVisible: true}
	if err := db1.Create(&cat).Error; err != nil {
		t.Fatalf("seed category: %v", err)
	}
	vid := domain.Video{CategoryID: cat.ID, Slug: "dune-2", Title: "沙丘2", ReleaseYear: 2024, Region: "美国", Status: 1}
	if err := db1.Create(&vid).Error; err != nil {
		t.Fatalf("seed video: %v", err)
	}

	raw, err := ExportJSONBackup(ctx, db1, "1.8.0")
	if err != nil {
		t.Fatalf("export backup: %v", err)
	}

	// Restore into a fresh empty SQLite DB
	db2, err := Open(config.DatabaseConfig{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "dst.db")})
	if err != nil {
		t.Fatalf("connect dst db: %v", err)
	}
	defer func() {
		if sqlDB, err := db2.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()
	if err := AutoMigrate(db2); err != nil {
		t.Fatalf("migrate dst db: %v", err)
	}

	rep, err := RestoreJSONBackup(ctx, db2, raw)
	if err != nil {
		t.Fatalf("restore backup: %v", err)
	}
	if rep.SourceVersion != "1.8.0" || rep.Restored["categories"] != 1 || rep.Restored["videos"] != 1 {
		t.Fatalf("unexpected restore report: %+v", rep)
	}

	var restoredVid domain.Video
	if err := db2.Where("slug = ?", "dune-2").First(&restoredVid).Error; err != nil {
		t.Fatalf("restored video missing: %v", err)
	}
	if restoredVid.Title != "沙丘2" {
		t.Fatalf("unexpected restored title: %s", restoredVid.Title)
	}

	// Idempotent second restore should also succeed
	if _, err := RestoreJSONBackup(ctx, db2, raw); err != nil {
		t.Fatalf("idempotent restore failed: %v", err)
	}
}
