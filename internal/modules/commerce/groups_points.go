package commerce

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"gorm.io/gorm"
)

// --- Multi-Tier Member Groups (MacCMS mac_group Permission Matrix) ---

func (s *Service) ListMemberGroups(ctx context.Context) ([]domain.MemberGroup, error) {
	var items []domain.MemberGroup
	err := s.db.WithContext(ctx).Order("level ASC, id ASC").Find(&items).Error
	return items, err
}

func (s *Service) UpdateMemberGroup(ctx context.Context, id int64, patch *domain.MemberGroup) (*domain.MemberGroup, error) {
	var g domain.MemberGroup
	if err := s.db.WithContext(ctx).First(&g, id).Error; err != nil {
		return nil, err
	}
	if strings.TrimSpace(patch.Name) != "" {
		g.Name = strings.TrimSpace(patch.Name)
	}
	if patch.UpgradePoints >= 0 {
		g.UpgradePoints = patch.UpgradePoints
	}
	if patch.ValidDays >= 0 {
		g.ValidDays = patch.ValidDays
	}
	g.CanWatchVIP = patch.CanWatchVIP
	g.CanDownload = patch.CanDownload
	g.AdFree = patch.AdFree
	if patch.TryseeSec >= 0 {
		g.TryseeSec = patch.TryseeSec
	}
	if patch.DiscountPct >= 10 && patch.DiscountPct <= 100 {
		g.DiscountPct = patch.DiscountPct
	}
	g.IsEnabled = patch.IsEnabled
	g.UpdatedAt = time.Now()
	if err := s.db.WithContext(ctx).Save(&g).Error; err != nil {
		return nil, err
	}
	return &g, nil
}

// ResolveUserGroup returns the effective MemberGroup for a viewer (handles guest, VIP expiration, and admin bypass).
func (s *Service) ResolveUserGroup(ctx context.Context, user *domain.User) domain.MemberGroup {
	if user == nil {
		var guest domain.MemberGroup
		if err := s.db.WithContext(ctx).Where("code = ?", "guest").First(&guest).Error; err == nil {
			return guest
		}
		return domain.MemberGroup{Code: "guest", Name: "游客", TryseeSec: 60, DiscountPct: 100}
	}
	if user.Role == "super_admin" || user.Role == "editor" {
		return domain.MemberGroup{Code: "admin", Name: "管理员", Level: 99, CanWatchVIP: true, CanDownload: true, AdFree: true, DiscountPct: 100}
	}

	isVIPActive := user.VIPExpireAt != nil && user.VIPExpireAt.After(time.Now())
	if user.GroupID > 0 {
		var g domain.MemberGroup
		if err := s.db.WithContext(ctx).First(&g, user.GroupID).Error; err == nil {
			if !g.CanWatchVIP || isVIPActive {
				return g
			}
		}
	}
	if isVIPActive {
		var silver domain.MemberGroup
		if err := s.db.WithContext(ctx).Where("code = ?", "vip_silver").First(&silver).Error; err == nil {
			return silver
		}
		return domain.MemberGroup{Code: "vip_silver", Name: "VIP 会员", Level: 2, CanWatchVIP: true, CanDownload: true, AdFree: true, DiscountPct: 90}
	}
	var member domain.MemberGroup
	if err := s.db.WithContext(ctx).Where("code = ?", "member").First(&member).Error; err == nil {
		return member
	}
	return domain.MemberGroup{Code: "member", Name: "普通会员", Level: 1, CanDownload: true, TryseeSec: 120, DiscountPct: 100}
}

// --- Point Ledger & Self-Service Point Economy ---

func recordPointLog(tx *gorm.DB, userID int64, delta, balanceAfter int, action, refID, remark string) {
	_ = tx.Create(&domain.PointLog{
		UserID:       userID,
		ChangeAmount: delta,
		BalanceAfter: balanceAfter,
		Action:       action,
		RefID:        refID,
		Remark:       remark,
	}).Error
}

func (s *Service) ListPointLogs(ctx context.Context, userID int64, limit int) ([]domain.PointLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	tx := s.db.WithContext(ctx).Model(&domain.PointLog{})
	if userID > 0 {
		tx = tx.Where("user_id = ?", userID)
	}
	var items []domain.PointLog
	err := tx.Order("id DESC").Limit(limit).Find(&items).Error
	return items, err
}

type UpgradeGroupResult struct {
	GroupName   string    `json:"group_name"`
	PointsSpent int       `json:"points_spent"`
	Balance     int       `json:"balance"`
	VIPExpireAt time.Time `json:"vip_expire_at"`
}

// UpgradeGroupWithPoints lets members spend earned points (from check-ins & referrals) to self-upgrade to a VIP group.
func (s *Service) UpgradeGroupWithPoints(ctx context.Context, userID, groupID int64) (*UpgradeGroupResult, error) {
	var out UpgradeGroupResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var group domain.MemberGroup
		if err := tx.First(&group, groupID).Error; err != nil {
			return errors.New("目标会员组不存在")
		}
		if !group.IsEnabled || group.UpgradePoints <= 0 {
			return errors.New("该会员组不支持积分自助兑换")
		}
		var user domain.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		if user.Points < group.UpgradePoints {
			return fmt.Errorf("积分不足（当前 %d，需要 %d 积分）", user.Points, group.UpgradePoints)
		}

		now := time.Now()
		base := now
		if user.VIPExpireAt != nil && user.VIPExpireAt.After(now) {
			base = *user.VIPExpireAt
		}
		days := group.ValidDays
		if days <= 0 {
			days = 30
		}
		newExp := base.Add(time.Duration(days) * 24 * time.Hour)
		newBalance := user.Points - group.UpgradePoints

		if err := tx.Model(&user).Updates(map[string]any{
			"group_id":      group.ID,
			"vip_level":     int16(group.Level),
			"vip_expire_at": newExp,
			"points":        newBalance,
		}).Error; err != nil {
			return err
		}

		recordPointLog(tx, userID, -group.UpgradePoints, newBalance, "upgrade_group", group.Code, fmt.Sprintf("积分兑换 %s (%d天)", group.Name, days))
		out = UpgradeGroupResult{
			GroupName:   group.Name,
			PointsSpent: group.UpgradePoints,
			Balance:     newBalance,
			VIPExpireAt: newExp,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// UnlockVideoWithPoints deducts video.PointsPlay points and grants permanent TVOD ownership of that video.
func (s *Service) UnlockVideoWithPoints(ctx context.Context, userID, videoID int64) (int, error) {
	var newBalance int
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var video domain.Video
		if err := tx.First(&video, videoID).Error; err != nil {
			return errors.New("影片不存在")
		}
		if video.PointsPlay <= 0 {
			return errors.New("该影片无需积分点播解锁")
		}
		var exist domain.UserPurchase
		if err := tx.Where("user_id = ? AND video_id = ?", userID, videoID).First(&exist).Error; err == nil {
			return errors.New("您已解锁该影片，可直接观看")
		}
		var user domain.User
		if err := tx.First(&user, userID).Error; err != nil {
			return err
		}
		if user.Points < video.PointsPlay {
			return fmt.Errorf("积分不足（当前 %d，需要 %d 积分）", user.Points, video.PointsPlay)
		}
		newBalance = user.Points - video.PointsPlay
		if err := tx.Model(&user).Update("points", newBalance).Error; err != nil {
			return err
		}
		if err := tx.Create(&domain.UserPurchase{
			UserID:  userID,
			VideoID: videoID,
			OrderNo: fmt.Sprintf("PTS-%d-%d", userID, videoID),
		}).Error; err != nil {
			return err
		}
		recordPointLog(tx, userID, -video.PointsPlay, newBalance, "unlock_video", strconv.FormatInt(videoID, 10), "积分解锁影片: "+video.Title)
		return nil
	})
	return newBalance, err
}
