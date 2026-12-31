package identity

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/Berg-E5/openvod/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// RequireSuperAdmin restricts sensitive routes (RBAC, backups, global secrets, 2FA/security) to super_admin only.
func (s *Service) RequireSuperAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := ClaimsFromContext(r.Context())
		if claims == nil || claims.Role != "super_admin" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":40304,"message":"此操作仅限超级管理员 (super_admin) 执行"}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) ListAdminAccounts(ctx context.Context) ([]domain.User, error) {
	var items []domain.User
	err := s.db.WithContext(ctx).
		Where("role IN ?", []string{"super_admin", "editor"}).
		Order("role DESC, id ASC").
		Find(&items).Error
	return items, err
}

type CreateAdminInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Nickname string `json:"nickname"`
	Password string `json:"password"`
	Role     string `json:"role"` // super_admin | editor
}

func (s *Service) CreateAdminAccount(ctx context.Context, in CreateAdminInput) (*domain.User, error) {
	uname := strings.TrimSpace(in.Username)
	if len(uname) < 3 || len(in.Password) < 8 {
		return nil, errors.New("管理员用户名至少 3 位且密码至少 8 位")
	}
	role := strings.TrimSpace(in.Role)
	if role != "super_admin" && role != "editor" {
		role = "editor"
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" {
		email = strings.ToLower(uname) + "@admin.openvod.local"
	}
	nick := strings.TrimSpace(in.Nickname)
	if nick == "" {
		nick = uname
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u := domain.User{
		Username:     uname,
		Email:        email,
		Nickname:     nick,
		PasswordHash: string(hash),
		Role:         role,
		GroupID:      2,
		InviteCode:   "OV" + strings.ToUpper(randomHex(3)),
		Status:       1,
	}
	if err := s.db.WithContext(ctx).Create(&u).Error; err != nil {
		return nil, errors.New("创建失败：用户名或邮箱已存在")
	}
	return &u, nil
}

func (s *Service) UpdateAdminRole(ctx context.Context, actorID, targetID int64, newRole string) (*domain.User, error) {
	role := strings.TrimSpace(newRole)
	if role != "super_admin" && role != "editor" && role != "member" {
		return nil, errors.New("无效的角色类型（仅支持 super_admin / editor / member）")
	}
	if actorID == targetID && role != "super_admin" {
		return nil, errors.New("不能降级当前正在操作的超级管理员账号")
	}
	var target domain.User
	if err := s.db.WithContext(ctx).First(&target, targetID).Error; err != nil {
		return nil, errors.New("目标账号不存在")
	}
	if target.Role == "super_admin" && role != "super_admin" {
		var superCnt int64
		_ = s.db.WithContext(ctx).Model(&domain.User{}).Where("role = ?", "super_admin").Count(&superCnt).Error
		if superCnt <= 1 {
			return nil, errors.New("系统必须至少保留一名超级管理员")
		}
	}
	if err := s.db.WithContext(ctx).Model(&target).Update("role", role).Error; err != nil {
		return nil, err
	}
	target.Role = role
	return &target, nil
}
