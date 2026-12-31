package database

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
)

func TestSQLiteWALConcurrentReadWriteNoBusy(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "concurrent_test.db")
	db, err := Open(config.DatabaseConfig{
		Driver:       "sqlite",
		DSN:          dbPath,
		MaxOpenConns: 10,
		MaxIdleConns: 5,
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	defer sqlDB.Close()
	if err := AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := SeedDefaults(db, true); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var mode string
	_ = db.Raw("PRAGMA journal_mode;").Scan(&mode).Error
	if mode != "wal" {
		t.Fatalf("expected sqlite WAL mode, got %q", mode)
	}

	// Simulate heavy background collector writers + concurrent member registrations & reads
	const workers = 12
	const perWorker = 10
	var wg sync.WaitGroup
	errCh := make(chan error, workers*perWorker)

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(wid int) {
			defer wg.Done()
			for i := 0; i < perWorker; i++ {
				if wid%2 == 0 {
					u := domain.User{
						Username:     fmt.Sprintf("user_%d_%d", wid, i),
						Email:        fmt.Sprintf("user_%d_%d@test.local", wid, i),
						Nickname:     "test",
						PasswordHash: "x",
						Role:         "member",
						GroupID:      2,
						InviteCode:   fmt.Sprintf("OV%02d%02d", wid, i),
						Status:       1,
					}
					if err := db.Create(&u).Error; err != nil {
						errCh <- err
					}
				} else {
					var cnt int64
					if err := db.Model(&domain.Video{}).Count(&cnt).Error; err != nil {
						errCh <- err
					}
				}
			}
		}(w)
	}
	wg.Wait()
	close(errCh)

	for e := range errCh {
		t.Fatalf("concurrent sqlite operation failed (SQLITE_BUSY regression): %v", e)
	}
}
