package community

import (
	"context"
	"strings"
	"testing"

	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestAppConfigAndIOSMobileConfig(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := database.AutoMigrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := NewService(db)
	def := svc.GetAppConfig(context.Background(), "光影点播")
	if def.AppName != "光影点播" || def.LatestVersion == "" {
		t.Fatalf("unexpected default app config: %+v", def)
	}

	err = svc.SaveAppConfig(context.Background(), AppClientConfig{
		AppName:            "LumaVOD",
		LatestVersion:      "2.2.0",
		MinVersion:         "2.0.0",
		ForceUpdate:        false,
		AndroidDownloadURL: "https://lumavod.com/media/app/lumavod.apk",
		ReleaseNotes:       "原生 ExoPlayer + 实时弹幕",
		BackupDomains:      []string{"lumavod.com/", "https://lumavod.com", "https://backup.lumavod.com/"},
		Announcement:       "欢迎下载原生版",
	})
	if err != nil {
		t.Fatalf("save app config: %v", err)
	}

	got := svc.GetAppConfig(context.Background(), "fallback")
	if got.AppName != "LumaVOD" || len(got.BackupDomains) != 2 || got.BackupDomains[0] != "https://lumavod.com" {
		t.Fatalf("unexpected saved app config: %+v", got)
	}

	mc := RenderIOSMobileConfig("LumaVOD 影院", "https://lumavod.com")
	if !strings.Contains(mc, "com.apple.webClip.managed") || !strings.Contains(mc, "https://lumavod.com/") || !strings.Contains(mc, "LumaVOD 影院") {
		t.Fatalf("invalid mobileconfig output: %s", mc)
	}
}
