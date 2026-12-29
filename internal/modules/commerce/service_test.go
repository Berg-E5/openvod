package commerce

import (
	"context"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

func TestGenerateAndRedeemVIPCard(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_ = db.AutoMigrate(&domain.User{}, &domain.RedeemCard{}, &domain.AdSlot{})

	user := domain.User{Username: "vip_tester", Email: "vip@test.local", PasswordHash: "x", Role: "member", Status: 1}
	db.Create(&user)

	svc := NewService(db)
	cards, err := svc.GenerateCards(context.Background(), GenerateCardsInput{
		CardType: "vip_days",
		Value:    30,
		Count:    2,
		Prefix:   "VIP",
	})
	if err != nil || len(cards) != 2 {
		t.Fatalf("GenerateCards failed: len=%d err=%v", len(cards), err)
	}

	res, err := svc.RedeemCard(context.Background(), user.ID, cards[0].Code)
	if err != nil {
		t.Fatalf("RedeemCard failed: %v", err)
	}
	if res.VIPLevel != 1 || res.VIPExpireAt == nil || res.VIPExpireAt.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatalf("unexpected VIP result: %+v", res)
	}

	// Re-redeeming the same card must fail
	if _, err := svc.RedeemCard(context.Background(), user.ID, cards[0].Code); err == nil {
		t.Fatal("expected duplicate redeem to fail")
	}
}
