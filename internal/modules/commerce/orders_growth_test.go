package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func openTestCommerceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domain.User{}, &domain.Category{}, &domain.Video{}, &domain.Order{}, &domain.UserPurchase{}, &domain.UserCheckin{}, &domain.Referral{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestPaymentSignatureVerification(t *testing.T) {
	params := map[string]string{
		"pid":          "1001",
		"out_trade_no": "OV202612290001",
		"money":        "19.90",
		"trade_status": "TRADE_SUCCESS",
	}
	params["sign"] = SignEpayParams(params, "secret-key-123")
	if !VerifyEpaySignature(params, "secret-key-123") {
		t.Fatal("expected valid epay signature")
	}
	if VerifyEpaySignature(params, "wrong-key") {
		t.Fatal("expected invalid epay signature with wrong key")
	}

	payload := []byte(`{"type":"checkout.session.completed"}`)
	ts := "1735400000"
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)
	header := "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyStripeSignature(payload, header, "whsec_test") {
		t.Fatal("expected valid stripe webhook signature")
	}
	if VerifyStripeSignature(payload, header, "whsec_wrong") {
		t.Fatal("expected invalid stripe signature")
	}
}

func TestOrdersTVODCheckinAndReferral(t *testing.T) {
	db := openTestCommerceDB(t)
	svc := NewService(db)
	ctx := context.Background()

	inviter := domain.User{Username: "alice", Email: "alice@test.local", PasswordHash: "x", Role: "member", InviteCode: "OVALICE1", Status: 1}
	invitee := domain.User{Username: "bob", Email: "bob@test.local", PasswordHash: "x", Role: "member", InviteCode: "OVBOB111", Status: 1}
	db.Create(&inviter)
	db.Create(&invitee)

	cat := domain.Category{Name: "电影", Slug: "movies", IsVisible: true}
	db.Create(&cat)
	vid := domain.Video{CategoryID: cat.ID, Slug: "dune-tvod", Title: "沙丘点播版", TVODPriceCents: 600, Status: 1}
	db.Create(&vid)

	// 1. Referral reward
	ref, err := svc.ApplyReferral(ctx, "OVALICE1", invitee.ID)
	if err != nil || ref == nil {
		t.Fatalf("ApplyReferral failed: %v", err)
	}
	var refreshedInviter domain.User
	db.First(&refreshedInviter, inviter.ID)
	if refreshedInviter.Points != 50 || refreshedInviter.VIPLevel != 1 {
		t.Fatalf("expected inviter +50 points & VIP, got points=%d vip=%d", refreshedInviter.Points, refreshedInviter.VIPLevel)
	}

	// 2. Daily Check-in
	chk, err := svc.DailyCheckin(ctx, invitee.ID)
	if err != nil {
		t.Fatalf("DailyCheckin failed: %v", err)
	}
	if chk.PointsAwarded != 10 || chk.StreakDays != 1 {
		t.Fatalf("unexpected checkin result: %+v", chk)
	}
	if _, err := svc.DailyCheckin(ctx, invitee.ID); err == nil {
		t.Fatal("expected duplicate same-day checkin error")
	}

	// 3. TVOD Order & atomic completion
	order, err := svc.CreateOrder(ctx, invitee.ID, CreateOrderInput{
		ProductType: "tvod_video",
		ProductID:   vid.ID,
		Gateway:     "epay",
	})
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	if order.AmountCents != 600 {
		t.Fatalf("expected 600 cents, got %d", order.AmountCents)
	}
	if svc.HasPurchasedVideo(ctx, invitee.ID, vid.ID) {
		t.Fatal("should not own TVOD before payment")
	}

	settled, err := svc.CompleteOrder(ctx, order.OrderNo, "TRADE-999")
	if err != nil || settled.Status != "paid" {
		t.Fatalf("CompleteOrder failed: %v", err)
	}
	if !svc.HasPurchasedVideo(ctx, invitee.ID, vid.ID) {
		t.Fatal("expected invitee to own TVOD video after CompleteOrder")
	}
}
