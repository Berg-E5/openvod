package commerce

import (
	"context"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestMemberGroupPointUpgradeAndVideoUnlock(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.User{}, &domain.MemberGroup{}, &domain.PointLog{}, &domain.Category{}, &domain.Video{}, &domain.UserPurchase{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	svc := NewService(db)
	ctx := context.Background()

	silver := domain.MemberGroup{Code: "vip_silver", Name: "白银 VIP", Level: 2, UpgradePoints: 300, ValidDays: 30, CanWatchVIP: true, AdFree: true, DiscountPct: 90, IsEnabled: true}
	db.Create(&silver)

	u := domain.User{Username: "point_hero", Email: "hero@test.local", PasswordHash: "x", Role: "member", Points: 450, Status: 1}
	db.Create(&u)

	cat := domain.Category{Name: "电影", Slug: "m", IsVisible: true}
	db.Create(&cat)
	vid := domain.Video{CategoryID: cat.ID, Slug: "pts-vid", Title: "积分大片", PointsPlay: 80, Status: 1}
	db.Create(&vid)

	// 1. Self-upgrade to Silver VIP with 300 points
	upg, err := svc.UpgradeGroupWithPoints(ctx, u.ID, silver.ID)
	if err != nil {
		t.Fatalf("UpgradeGroupWithPoints: %v", err)
	}
	if upg.Balance != 150 || upg.PointsSpent != 300 {
		t.Fatalf("unexpected upgrade balance: %+v", upg)
	}

	// 2. Unlock paid video with 80 points
	bal, err := svc.UnlockVideoWithPoints(ctx, u.ID, vid.ID)
	if err != nil || bal != 70 {
		t.Fatalf("UnlockVideoWithPoints: bal=%d err=%v", bal, err)
	}
	if !svc.HasPurchasedVideo(ctx, u.ID, vid.ID) {
		t.Fatal("expected purchased ownership after point unlock")
	}

	// 3. Verify 2 point ledger records exist
	logs, err := svc.ListPointLogs(ctx, u.ID, 10)
	if err != nil || len(logs) != 2 {
		t.Fatalf("expected 2 point logs, got %d err=%v", len(logs), err)
	}
}
