package commerce

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/plugin"
	"gorm.io/gorm"
)

const cardAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

type Service struct {
	db      *gorm.DB
	plugins *plugin.Manager
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) SetPluginManager(pm *plugin.Manager) {
	s.plugins = pm
}

type GenerateCardsInput struct {
	CardType string `json:"card_type"` // vip_days | points
	Value    int    `json:"value"`
	Count    int    `json:"count"`
	Prefix   string `json:"prefix"`
}

func (s *Service) GenerateCards(ctx context.Context, in GenerateCardsInput) ([]domain.RedeemCard, error) {
	if in.CardType != "vip_days" && in.CardType != "points" {
		in.CardType = "vip_days"
	}
	if in.Value <= 0 {
		in.Value = 30
	}
	if in.Count <= 0 || in.Count > 500 {
		return nil, errors.New("单次生成卡密数量需在 1~500 之间")
	}
	prefix := strings.ToUpper(strings.TrimSpace(in.Prefix))
	if prefix == "" {
		prefix = "OVOD"
	}
	batchNo := fmt.Sprintf("B%s", time.Now().Format("20060102150405"))

	cards := make([]domain.RedeemCard, 0, in.Count)
	for i := 0; i < in.Count; i++ {
		code := fmt.Sprintf("%s-%s-%s-%s", prefix, randGroup(4), randGroup(4), randGroup(4))
		cards = append(cards, domain.RedeemCard{
			Code:     code,
			CardType: in.CardType,
			Value:    in.Value,
			BatchNo:  batchNo,
		})
	}
	if err := s.db.WithContext(ctx).Create(&cards).Error; err != nil {
		return nil, err
	}
	return cards, nil
}

func (s *Service) ListCards(ctx context.Context, limit int) ([]domain.RedeemCard, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var items []domain.RedeemCard
	err := s.db.WithContext(ctx).Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) DeleteCard(ctx context.Context, id int64) error {
	return s.db.WithContext(ctx).Delete(&domain.RedeemCard{}, id).Error
}

type RedeemResult struct {
	CardType    string     `json:"card_type"`
	Value       int        `json:"value"`
	VIPLevel    int16      `json:"vip_level"`
	VIPExpireAt *time.Time `json:"vip_expire_at,omitempty"`
	Points      int        `json:"points"`
}

// RedeemCard atomically consumes an unused card and credits VIP days or points to the member.
func (s *Service) RedeemCard(ctx context.Context, userID int64, rawCode string) (*RedeemResult, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" {
		return nil, errors.New("请输入有效的卡密")
	}

	var result RedeemResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var card domain.RedeemCard
		if err := tx.Where("code = ?", code).First(&card).Error; err != nil {
			return errors.New("卡密不存在")
		}
		if card.UsedBy != nil {
			return errors.New("该卡密已被使用")
		}

		var user domain.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}

		now := time.Now()
		res := tx.Model(&domain.RedeemCard{}).
			Where("id = ? AND used_by IS NULL", card.ID).
			Updates(map[string]any{"used_by": userID, "used_at": now})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("该卡密已被抢先兑换")
		}

		switch card.CardType {
		case "vip_days":
			baseTime := now
			if user.VIPExpireAt != nil && user.VIPExpireAt.After(now) {
				baseTime = *user.VIPExpireAt
			}
			newExpire := baseTime.Add(time.Duration(card.Value) * 24 * time.Hour)
			if err := tx.Model(&user).Updates(map[string]any{
				"vip_level":     1,
				"vip_expire_at": newExpire,
			}).Error; err != nil {
				return err
			}
			user.VIPLevel = 1
			user.VIPExpireAt = &newExpire
		case "points":
			newPoints := user.Points + card.Value
			if err := tx.Model(&user).Update("points", newPoints).Error; err != nil {
				return err
			}
			user.Points = newPoints
		}

		result = RedeemResult{
			CardType:    card.CardType,
			Value:       card.Value,
			VIPLevel:    user.VIPLevel,
			VIPExpireAt: user.VIPExpireAt,
			Points:      user.Points,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// --- Ad Slots ---

func (s *Service) ListAdSlots(ctx context.Context) ([]domain.AdSlot, error) {
	var items []domain.AdSlot
	err := s.db.WithContext(ctx).Order("slot_key ASC").Find(&items).Error
	return items, err
}

func (s *Service) ActiveAdMap(ctx context.Context) map[string]string {
	var items []domain.AdSlot
	_ = s.db.WithContext(ctx).Where("is_enabled = ?", true).Find(&items).Error
	out := make(map[string]string, len(items))
	for _, it := range items {
		out[it.SlotKey] = it.HTMLCode
	}
	return out
}

func (s *Service) UpsertAdSlot(ctx context.Context, slot domain.AdSlot) (*domain.AdSlot, error) {
	slot.SlotKey = strings.TrimSpace(slot.SlotKey)
	if slot.SlotKey == "" {
		return nil, errors.New("slot_key 不能为空")
	}
	if slot.Name == "" {
		slot.Name = slot.SlotKey
	}
	slot.UpdatedAt = time.Now()
	if err := s.db.WithContext(ctx).Save(&slot).Error; err != nil {
		return nil, err
	}
	return &slot, nil
}

func randGroup(n int) string {
	b := make([]byte, n)
	max := big.NewInt(int64(len(cardAlphabet)))
	for i := 0; i < n; i++ {
		num, _ := rand.Int(rand.Reader, max)
		b[i] = cardAlphabet[num.Int64()]
	}
	return string(b)
}
