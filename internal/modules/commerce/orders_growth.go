package commerce

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- Online Payment Orders (Epay MD5 / Stripe HMAC / Manual) & TVOD ---

type CreateOrderInput struct {
	ProductType string `json:"product_type"` // vip_days | points | tvod_video
	ProductID   int64  `json:"product_id"`   // video_id when tvod_video
	Value       int    `json:"value"`        // VIP days or points
	Gateway     string `json:"gateway"`      // epay | stripe | usdt | manual
	ReturnURL   string `json:"return_url"`
}

func (s *Service) CreateOrder(ctx context.Context, userID int64, in CreateOrderInput) (*domain.Order, error) {
	if in.Gateway == "" {
		in.Gateway = "epay"
	}

	var productName string
	var amountCents int
	var value int

	switch in.ProductType {
	case "vip_days":
		value = in.Value
		if value <= 0 {
			value = 30
		}
		switch value {
		case 30:
			productName = "VIP 月卡 (30天)"
			amountCents = 1990
		case 90:
			productName = "VIP 季卡 (90天)"
			amountCents = 4990
		case 365:
			productName = "VIP 年卡 (365天)"
			amountCents = 14900
		default:
			productName = fmt.Sprintf("VIP 会员 (%d天)", value)
			amountCents = value * 100
		}
	case "points":
		value = in.Value
		if value < 10 {
			value = 100
		}
		productName = fmt.Sprintf("站内积分充值 (%d 积分)", value)
		amountCents = value * 10
	case "tvod_video":
		if in.ProductID <= 0 {
			return nil, errors.New("请选择需要点播购买的影片")
		}
		var video domain.Video
		if err := s.db.WithContext(ctx).First(&video, in.ProductID).Error; err != nil {
			return nil, errors.New("影片不存在")
		}
		if video.TVODPriceCents <= 0 {
			return nil, errors.New("该影片无需单独付费购买")
		}
		// Prevent duplicate purchase
		var existing domain.UserPurchase
		if err := s.db.WithContext(ctx).Where("user_id = ? AND video_id = ?", userID, video.ID).First(&existing).Error; err == nil {
			return nil, errors.New("您已购买过该影片，可直接观看")
		}
		productName = fmt.Sprintf("单部点播解锁: %s", video.Title)
		amountCents = video.TVODPriceCents
		// Apply MemberGroup TVOD discount (e.g., Gold VIP 75% = 25% off)
		var buyer domain.User
		if err := s.db.WithContext(ctx).First(&buyer, userID).Error; err == nil {
			grp := s.ResolveUserGroup(ctx, &buyer)
			if grp.DiscountPct > 0 && grp.DiscountPct < 100 {
				amountCents = amountCents * grp.DiscountPct / 100
				if amountCents < 1 {
					amountCents = 1
				}
			}
		}
		value = 1
	default:
		return nil, errors.New("不支持的商品类型 (vip_days / points / tvod_video)")
	}

	orderNo := fmt.Sprintf("OV%s%s", time.Now().Format("20060102150405"), randGroup(6))
	order := domain.Order{
		OrderNo:     orderNo,
		UserID:      userID,
		ProductType: in.ProductType,
		ProductID:   in.ProductID,
		ProductName: productName,
		Value:       value,
		AmountCents: amountCents,
		Currency:    "CNY",
		Gateway:     in.Gateway,
		Status:      "pending",
	}

	// If Epay settings are configured in system_settings, generate signed checkout URL
	if in.Gateway == "epay" {
		if payURL := s.buildEpayURL(ctx, &order, in.ReturnURL); payURL != "" {
			order.PayURL = payURL
		}
	}

	if err := s.db.WithContext(ctx).Create(&order).Error; err != nil {
		return nil, err
	}
	return &order, nil
}

func (s *Service) buildEpayURL(ctx context.Context, order *domain.Order, returnURL string) string {
	apiURL := s.getSettingString(ctx, "payment", "epay_api_url")
	pid := s.getSettingString(ctx, "payment", "epay_pid")
	key := s.getSettingString(ctx, "payment", "epay_key")
	notifyURL := s.getSettingString(ctx, "payment", "epay_notify_url")
	if apiURL == "" || pid == "" || key == "" {
		return ""
	}
	params := map[string]string{
		"pid":          pid,
		"type":         "alipay",
		"out_trade_no": order.OrderNo,
		"notify_url":   notifyURL,
		"return_url":   returnURL,
		"name":         order.ProductName,
		"money":        fmt.Sprintf("%.2f", float64(order.AmountCents)/100.0),
	}
	sign := SignEpayParams(params, key)
	q := url.Values{}
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	q.Set("sign", sign)
	q.Set("sign_type", "MD5")
	return strings.TrimRight(apiURL, "/") + "/submit.php?" + q.Encode()
}

func (s *Service) getSettingString(ctx context.Context, group, key string) string {
	var rec domain.SystemSetting
	if err := s.db.WithContext(ctx).Where("group_name = ? AND key_name = ?", group, key).First(&rec).Error; err == nil {
		if v, ok := rec.ValueJSON["value"].(string); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// SignEpayParams computes standard Epay MD5 signature over sorted non-empty parameters.
func SignEpayParams(params map[string]string, secretKey string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "sign" || k == "sign_type" || strings.TrimSpace(v) == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	raw := strings.Join(parts, "&") + secretKey
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func VerifyEpaySignature(params map[string]string, secretKey string) bool {
	if secretKey == "" {
		return false
	}
	got := strings.ToLower(strings.TrimSpace(params["sign"]))
	if got == "" {
		return false
	}
	expected := SignEpayParams(params, secretKey)
	return hmac.Equal([]byte(got), []byte(expected))
}

// VerifyStripeSignature validates a Stripe Webhook `Stripe-Signature: t=...,v1=...` header using HMAC-SHA256.
func VerifyStripeSignature(payload []byte, sigHeader, webhookSecret string) bool {
	if webhookSecret == "" || sigHeader == "" {
		return false
	}
	var ts, v1 string
	for _, part := range strings.Split(sigHeader, ",") {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		if kv[0] == "t" {
			ts = kv[1]
		} else if kv[0] == "v1" && v1 == "" {
			v1 = kv[1]
		}
	}
	if ts == "" || v1 == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(v1)), []byte(expected))
}

func (s *Service) EpaySecret(ctx context.Context) string {
	return s.getSettingString(ctx, "payment", "epay_key")
}

func (s *Service) StripeWebhookSecret(ctx context.Context) string {
	return s.getSettingString(ctx, "payment", "stripe_webhook_secret")
}

// CompleteOrder atomically settles a pending order, delivers VIP/points/TVOD entitlement, and triggers order.paid plugin hook.
func (s *Service) CompleteOrder(ctx context.Context, orderNo, tradeNo string) (*domain.Order, error) {
	var settled domain.Order
	newlyPaid := false

	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Where("order_no = ?", strings.TrimSpace(orderNo)).First(&order).Error; err != nil {
			return errors.New("订单不存在")
		}
		if order.Status == "paid" {
			settled = order
			return nil
		}

		now := time.Now()
		res := tx.Model(&domain.Order{}).
			Where("id = ? AND status = 'pending'", order.ID).
			Updates(map[string]any{
				"status":   "paid",
				"trade_no": tradeNo,
				"paid_at":  now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			settled = order
			return nil
		}

		var user domain.User
		if err := tx.First(&user, order.UserID).Error; err != nil {
			return err
		}

		switch order.ProductType {
		case "vip_days":
			base := now
			if user.VIPExpireAt != nil && user.VIPExpireAt.After(now) {
				base = *user.VIPExpireAt
			}
			newExp := base.Add(time.Duration(order.Value) * 24 * time.Hour)
			if err := tx.Model(&user).Updates(map[string]any{
				"vip_level":     1,
				"vip_expire_at": newExp,
			}).Error; err != nil {
				return err
			}
		case "points":
			newPts := user.Points + order.Value
			if err := tx.Model(&user).Update("points", newPts).Error; err != nil {
				return err
			}
			recordPointLog(tx, order.UserID, order.Value, newPts, "order", order.OrderNo, "在线充值积分")
		case "tvod_video":
			var exist domain.UserPurchase
			if err := tx.Where("user_id = ? AND video_id = ?", order.UserID, order.ProductID).First(&exist).Error; err == gorm.ErrRecordNotFound {
				if err := tx.Create(&domain.UserPurchase{
					UserID:  order.UserID,
					VideoID: order.ProductID,
					OrderNo: order.OrderNo,
				}).Error; err != nil {
					return err
				}
			}
		}

		order.Status = "paid"
		order.TradeNo = tradeNo
		order.PaidAt = &now
		settled = order
		newlyPaid = true
		return nil
	})
	if err != nil {
		return nil, err
	}

	if newlyPaid && s.plugins != nil {
		_, _ = s.plugins.RunHook(ctx, "order.paid", map[string]any{
			"order_no":     settled.OrderNo,
			"user_id":      settled.UserID,
			"product_type": settled.ProductType,
			"product_name": settled.ProductName,
			"amount_cents": settled.AmountCents,
			"gateway":      settled.Gateway,
		})
	}
	return &settled, nil
}

func (s *Service) ListOrders(ctx context.Context, userID int64, limit int) ([]domain.Order, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	tx := s.db.WithContext(ctx).Model(&domain.Order{})
	if userID > 0 {
		tx = tx.Where("user_id = ?", userID)
	}
	var items []domain.Order
	err := tx.Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) HasPurchasedVideo(ctx context.Context, userID, videoID int64) bool {
	var cnt int64
	_ = s.db.WithContext(ctx).Model(&domain.UserPurchase{}).
		Where("user_id = ? AND video_id = ?", userID, videoID).
		Count(&cnt).Error
	return cnt > 0
}

// --- Daily Check-in & Referral Growth Engine ---

type CheckinResult struct {
	CheckinDate   string `json:"checkin_date"`
	StreakDays    int    `json:"streak_days"`
	PointsAwarded int    `json:"points_awarded"`
	TotalPoints   int    `json:"total_points"`
}

func (s *Service) DailyCheckin(ctx context.Context, userID int64) (*CheckinResult, error) {
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	var out CheckinResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing domain.UserCheckin
		if err := tx.Where("user_id = ? AND checkin_date = ?", userID, today).First(&existing).Error; err == nil {
			return errors.New("今日已完成签到，请明天再来")
		}

		streak := 1
		var prev domain.UserCheckin
		if err := tx.Where("user_id = ? AND checkin_date = ?", userID, yesterday).First(&prev).Error; err == nil {
			streak = prev.StreakDays + 1
		}

		bonusStep := streak - 1
		if bonusStep > 6 {
			bonusStep = 6
		}
		awarded := 10 + bonusStep*5

		if err := tx.Create(&domain.UserCheckin{
			UserID:        userID,
			CheckinDate:   today,
			StreakDays:    streak,
			PointsAwarded: awarded,
		}).Error; err != nil {
			return err
		}

		var user domain.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		newPoints := user.Points + awarded
		if err := tx.Model(&user).Update("points", newPoints).Error; err != nil {
			return err
		}
		recordPointLog(tx, userID, awarded, newPoints, "checkin", today, fmt.Sprintf("每日签到（连续 %d 天）", streak))

		out = CheckinResult{
			CheckinDate:   today,
			StreakDays:    streak,
			PointsAwarded: awarded,
			TotalPoints:   newPoints,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ApplyReferral binds invitee -> inviter on registration and rewards inviter +3 VIP days & +50 points.
func (s *Service) ApplyReferral(ctx context.Context, rawCode string, inviteeID int64) (*domain.Referral, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" || inviteeID <= 0 {
		return nil, nil
	}

	var ref domain.Referral
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inviter domain.User
		if err := tx.Where("invite_code = ?", code).First(&inviter).Error; err != nil {
			return nil // silent ignore unknown invite codes during registration
		}
		if inviter.ID == inviteeID {
			return nil
		}

		var existing domain.Referral
		if err := tx.Where("invitee_id = ?", inviteeID).First(&existing).Error; err == nil {
			return nil
		}

		const rewardDays = 3
		const rewardPoints = 50
		ref = domain.Referral{
			InviterID:     inviter.ID,
			InviteeID:     inviteeID,
			InviteCode:    code,
			RewardVIPDays: rewardDays,
			RewardPoints:  rewardPoints,
		}
		if err := tx.Create(&ref).Error; err != nil {
			return err
		}

		_ = tx.Model(&domain.User{}).Where("id = ?", inviteeID).Update("invited_by", inviter.ID).Error

		now := time.Now()
		base := now
		if inviter.VIPExpireAt != nil && inviter.VIPExpireAt.After(now) {
			base = *inviter.VIPExpireAt
		}
		newExp := base.Add(time.Duration(rewardDays) * 24 * time.Hour)
		newPts := inviter.Points + rewardPoints
		if err := tx.Model(&inviter).Updates(map[string]any{
			"vip_level":     1,
			"vip_expire_at": newExp,
			"points":        newPts,
		}).Error; err != nil {
			return err
		}
		recordPointLog(tx, inviter.ID, rewardPoints, newPts, "referral", code, "邀请新好友注册奖励")
		return nil
	})
	if err != nil {
		return nil, err
	}
	if ref.ID == 0 {
		return nil, nil
	}
	return &ref, nil
}

type GrowthSummary struct {
	InviteCode     string                `json:"invite_code"`
	CheckedInToday bool                  `json:"checked_in_today"`
	CurrentStreak  int                   `json:"current_streak"`
	ReferralCount  int64                 `json:"referral_count"`
	Orders         []domain.Order        `json:"orders"`
	Purchases      []domain.UserPurchase `json:"purchases"`
}

func (s *Service) GetGrowthSummary(ctx context.Context, userID int64) (*GrowthSummary, error) {
	var user domain.User
	if err := s.db.WithContext(ctx).First(&user, userID).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(user.InviteCode) == "" {
		user.InviteCode = "OV" + randGroup(6)
		_ = s.db.WithContext(ctx).Model(&user).Update("invite_code", user.InviteCode).Error
	}

	today := time.Now().Format("2006-01-02")
	var latest domain.UserCheckin
	checkedToday := false
	streak := 0
	if err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("id DESC").First(&latest).Error; err == nil {
		streak = latest.StreakDays
		if latest.CheckinDate == today {
			checkedToday = true
		}
	}

	var refCnt int64
	_ = s.db.WithContext(ctx).Model(&domain.Referral{}).Where("inviter_id = ?", userID).Count(&refCnt).Error

	orders, _ := s.ListOrders(ctx, userID, 20)
	var purchases []domain.UserPurchase
	_ = s.db.WithContext(ctx).Where("user_id = ?", userID).Order("id DESC").Find(&purchases).Error

	return &GrowthSummary{
		InviteCode:     user.InviteCode,
		CheckedInToday: checkedToday,
		CurrentStreak:  streak,
		ReferralCount:  refCnt,
		Orders:         orders,
		Purchases:      purchases,
	}, nil
}
