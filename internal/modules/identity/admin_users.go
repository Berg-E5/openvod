package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/domain"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// --- MacCMS-Grade Admin User Management (user/index + user/info) ---

type AdminUserView struct {
	domain.User
	GroupName     string `json:"group_name"`
	ReferralCount int64  `json:"referral_count"`
}

type AdminUserListResult struct {
	Items      []AdminUserView `json:"items"`
	Page       int             `json:"page"`
	PageSize   int             `json:"page_size"`
	Total      int64           `json:"total"`
	TotalPages int64           `json:"total_pages"`
}

func (s *Service) AdminListUsers(ctx context.Context, keyword string, groupID int64, status *int16, page, pageSize int) (*AdminUserListResult, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	tx := s.db.WithContext(ctx).Model(&domain.User{})
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		tx = tx.Where("username LIKE ? OR email LIKE ? OR nickname LIKE ? OR invite_code LIKE ?", like, like, like, like)
	}
	if groupID > 0 {
		tx = tx.Where("group_id = ?", groupID)
	}
	if status != nil {
		tx = tx.Where("status = ?", *status)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, err
	}

	var users []domain.User
	if err := tx.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, err
	}

	var groups []domain.MemberGroup
	_ = s.db.WithContext(ctx).Find(&groups).Error
	grpNames := make(map[int64]string, len(groups))
	for _, g := range groups {
		grpNames[g.ID] = g.Name
	}

	out := make([]AdminUserView, 0, len(users))
	for _, u := range users {
		var refCnt int64
		_ = s.db.WithContext(ctx).Model(&domain.Referral{}).Where("inviter_id = ?", u.ID).Count(&refCnt).Error
		gName := grpNames[u.GroupID]
		if gName == "" {
			gName = "普通会员"
		}
		out = append(out, AdminUserView{
			User:          u,
			GroupName:     gName,
			ReferralCount: refCnt,
		})
	}
	totalPages := (total + int64(pageSize) - 1) / int64(pageSize)
	return &AdminUserListResult{
		Items:      out,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

type AdminUpdateUserInput struct {
	Nickname    string `json:"nickname"`
	Email       string `json:"email"`
	GroupID     int64  `json:"group_id"`
	Points      int    `json:"points"`
	VIPExpireAt string `json:"vip_expire_at"` // RFC3339 or YYYY-MM-DD HH:MM:SS or empty to clear
	Status      int16  `json:"status"`        // 1=active, 0=banned
	NewPassword string `json:"new_password"`
}

func (s *Service) AdminUpdateUser(ctx context.Context, id int64, in AdminUpdateUserInput) (*domain.User, error) {
	var updated domain.User
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u domain.User
		if err := tx.First(&u, id).Error; err != nil {
			return errors.New("会员不存在")
		}
		oldPoints := u.Points
		if strings.TrimSpace(in.Nickname) != "" {
			u.Nickname = strings.TrimSpace(in.Nickname)
		}
		if strings.TrimSpace(in.Email) != "" {
			u.Email = strings.TrimSpace(in.Email)
		}
		if in.GroupID > 0 {
			u.GroupID = in.GroupID
			var grp domain.MemberGroup
			if err := tx.First(&grp, in.GroupID).Error; err == nil {
				u.VIPLevel = int16(grp.Level)
			}
		}
		u.Points = in.Points
		if u.Role != "super_admin" {
			u.Status = in.Status
		}
		if rawExp := strings.TrimSpace(in.VIPExpireAt); rawExp != "" {
			if t, err := parseFlexibleTime(rawExp); err == nil {
				u.VIPExpireAt = &t
			}
		} else {
			u.VIPExpireAt = nil
		}
		if pwd := strings.TrimSpace(in.NewPassword); pwd != "" {
			if len(pwd) < 6 {
				return errors.New("重置密码长度不能少于 6 位")
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(pwd), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			u.PasswordHash = string(hash)
		}
		if err := tx.Save(&u).Error; err != nil {
			return err
		}
		if delta := u.Points - oldPoints; delta != 0 {
			_ = tx.Create(&domain.PointLog{
				UserID:       u.ID,
				ChangeAmount: delta,
				BalanceAfter: u.Points,
				Action:       "admin_adjust",
				RefID:        fmt.Sprintf("UID-%d", u.ID),
				Remark:       "管理员手动调整积分",
			}).Error
		}
		updated = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *Service) AdminSetUserStatus(ctx context.Context, id int64, status int16) error {
	var u domain.User
	if err := s.db.WithContext(ctx).First(&u, id).Error; err != nil {
		return err
	}
	if u.Role == "super_admin" {
		return errors.New("不能禁用超级管理员账号")
	}
	return s.db.WithContext(ctx).Model(&u).Update("status", status).Error
}

func (s *Service) AdminDeleteUser(ctx context.Context, id int64) error {
	var u domain.User
	if err := s.db.WithContext(ctx).First(&u, id).Error; err != nil {
		return err
	}
	if u.Role == "super_admin" {
		return errors.New("禁止删除超级管理员账号")
	}
	return s.db.WithContext(ctx).Delete(&domain.User{}, id).Error
}

func parseFlexibleTime(s string) (time.Time, error) {
	layouts := []string{time.RFC3339, "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02"}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("invalid time format")
}
