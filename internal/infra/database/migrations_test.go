package database

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestSQLiteMigrationsApplyCleanly(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "migrations", "sqlite")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read migrations dir: %v", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	if len(files) < 6 {
		t.Fatalf("expected at least 6 sqlite migration files, got %d", len(files))
	}

	// 1. Validate all raw SQL migration files (000001..000006) execute cleanly in order
	rawDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open raw sqlite: %v", err)
	}
	sqlDB, err := rawDB.DB()
	if err != nil {
		t.Fatalf("raw db: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := sqlDB.Exec(string(raw)); err != nil {
			t.Fatalf("exec migration %s failed: %v", f, err)
		}
	}
	if err := EnsureDefaultMemberGroups(rawDB); err != nil {
		t.Fatalf("EnsureDefaultMemberGroups on raw SQL schema failed: %v", err)
	}

	// 2. Validate GORM AutoMigrate + EnsureDefaultMemberGroups + SeedDefaults on fresh DB
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open gorm sqlite: %v", err)
	}
	if err := AutoMigrate(gormDB); err != nil {
		t.Fatalf("AutoMigrate failed: %v", err)
	}
	if err := EnsureDefaultMemberGroups(gormDB); err != nil {
		t.Fatalf("EnsureDefaultMemberGroups failed: %v", err)
	}
	if err := SeedDefaults(gormDB, true); err != nil {
		t.Fatalf("SeedDefaults failed: %v", err)
	}
}
