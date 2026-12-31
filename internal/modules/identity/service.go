package identity

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Berg-E5/openvod/internal/config"
	"github.com/Berg-E5/openvod/internal/domain"
	"github.com/Berg-E5/openvod/internal/infra/database"
	"github.com/Berg-E5/openvod/internal/infra/security"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

type ctxKey string

const claimsCtxKey ctxKey = "openvod_jwt_claims"

var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrAccountDisabled    = errors.New("账号已被禁用")
	ErrAlreadyInstalled   = errors.New("系统已完成初始化，禁止重复安装")
	ErrTOTPRequired       = errors.New("该账号已开启 2FA 双因素认证，请输入 6 位动态验证码")
	ErrInvalidTOTPCode    = errors.New("2FA 动态验证码无效或已过期")
)

type Service struct {
	db         *gorm.DB
	jwt        *security.JWTManager
	cfg        *config.Config
	configPath string
	onRegister func(ctx context.Context, inviteCode string, newUserID int64)
}

func NewService(db *gorm.DB, jwt *security.JWTManager, cfg *config.Config, configPath string) *Service {
	return &Service{
		db:         db,
		jwt:        jwt,
		cfg:        cfg,
		configPath: configPath,
	}
}

func (s *Service) SetOnRegister(fn func(ctx context.Context, inviteCode string, newUserID int64)) {
	s.onRegister = fn
}

type LoginRequest struct {
	Identifier string `json:"identifier"` // username or email
	Password   string `json:"password"`
	TOTPCode   string `json:"totp_code"`
}

type LoginResponse struct {
	AccessToken string      `json:"access_token"`
	ExpiresAt   int64       `json:"expires_at"`
	User        domain.User `json:"user"`
}

func (s *Service) Login(ctx context.Context, req LoginRequest, remoteIP string) (*LoginResponse, error) {
	ident := strings.TrimSpace(req.Identifier)
	if ident == "" || req.Password == "" {
		return nil, ErrInvalidCredentials
	}
	lowIdent := strings.ToLower(ident)

	var user domain.User
	if err := s.db.WithContext(ctx).
		Where("LOWER(username) = ? OR LOWER(email) = ?", lowIdent, lowIdent).
		First(&user).Error; err != nil {
		return nil, ErrInvalidCredentials
	}
	if user.Status != 1 {
		return nil, ErrAccountDisabled
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		return nil, ErrInvalidCredentials
	}
	if user.TOTPEnabled && user.TOTPSecret != "" {
		if strings.TrimSpace(req.TOTPCode) == "" {
			return nil, ErrTOTPRequired
		}
		if !security.ValidateTOTPCode(user.TOTPSecret, req.TOTPCode, time.Now()) {
			return nil, ErrInvalidTOTPCode
		}
	}

	token, exp, err := s.jwt.Sign(user.ID, user.Username, user.Role)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	_ = s.db.WithContext(ctx).Model(&user).Updates(map[string]any{
		"last_login_at": now,
		"last_login_ip": remoteIP,
	}).Error

	if user.Role == "super_admin" || user.Role == "editor" {
		s.RecordAudit(ctx, user.ID, user.Username, "auth.login", "admin_panel", remoteIP, "admin login succeeded")
	}

	return &LoginResponse{
		AccessToken: token,
		ExpiresAt:   exp,
		User:        user,
	}, nil
}

// RefreshToken issues a fresh JWT for an authenticated user.
func (s *Service) RefreshToken(ctx context.Context, userID int64) (*LoginResponse, error) {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user.Status != 1 {
		return nil, ErrAccountDisabled
	}
	token, exp, err := s.jwt.Sign(user.ID, user.Username, user.Role)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{AccessToken: token, ExpiresAt: exp, User: *user}, nil
}

// --- 2FA (TOTP RFC 6238) ---

type TOTPSetupResponse struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
	Enabled    bool   `json:"enabled"`
}

func (s *Service) SetupTOTP(ctx context.Context, userID int64) (*TOTPSetupResponse, error) {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	secret := user.TOTPSecret
	if secret == "" {
		secret, err = security.GenerateTOTPSecret()
		if err != nil {
			return nil, err
		}
		if err := s.db.WithContext(ctx).Model(user).Update("totp_secret", secret).Error; err != nil {
			return nil, err
		}
	}
	return &TOTPSetupResponse{
		Secret:     secret,
		OTPAuthURI: security.BuildTOTPURI(s.cfg.App.Name, user.Username, secret),
		Enabled:    user.TOTPEnabled,
	}, nil
}

func (s *Service) EnableTOTP(ctx context.Context, userID int64, code string) error {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.TOTPSecret == "" {
		return errors.New("请先生成 2FA 密钥")
	}
	if !security.ValidateTOTPCode(user.TOTPSecret, code, time.Now()) {
		return ErrInvalidTOTPCode
	}
	return s.db.WithContext(ctx).Model(user).Update("totp_enabled", true).Error
}

func (s *Service) DisableTOTP(ctx context.Context, userID int64, code string) error {
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.TOTPEnabled && !security.ValidateTOTPCode(user.TOTPSecret, code, time.Now()) {
		return ErrInvalidTOTPCode
	}
	return s.db.WithContext(ctx).Model(user).Updates(map[string]any{
		"totp_enabled": false,
		"totp_secret":  "",
	}).Error
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	if len(newPassword) < 8 {
		return errors.New("新密码长度至少需要 8 位")
	}
	user, err := s.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)); err != nil {
		return errors.New("原密码不正确")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Model(user).Update("password_hash", string(hash)).Error
}

// --- Admin Audit Logging ---

func (s *Service) RecordAudit(ctx context.Context, userID int64, username, action, target, ip, detail string) {
	_ = s.db.WithContext(ctx).Create(&domain.AuditLog{
		UserID:   userID,
		Username: username,
		Action:   action,
		Target:   target,
		IP:       ip,
		Detail:   detail,
	}).Error
}

func (s *Service) ListAuditLogs(ctx context.Context, limit int) ([]domain.AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var items []domain.AuditLog
	err := s.db.WithContext(ctx).Order("created_at DESC, id DESC").Limit(limit).Find(&items).Error
	return items, err
}

func (s *Service) GetUserByID(ctx context.Context, id int64) (*domain.User, error) {
	var user domain.User
	if err := s.db.WithContext(ctx).First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

type RegisterRequest struct {
	Username   string `json:"username"`
	Email      string `json:"email"`
	Nickname   string `json:"nickname"`
	Password   string `json:"password"`
	InviteCode string `json:"invite_code"`
	EmailCode  string `json:"email_code"`
}

func (s *Service) Register(ctx context.Context, req RegisterRequest, remoteIP string) (*LoginResponse, error) {
	username := strings.TrimSpace(req.Username)
	email := strings.ToLower(strings.TrimSpace(req.Email))
	uLen := len([]rune(username))
	if uLen < 2 || uLen > 32 {
		return nil, errors.New("用户名长度需在 2~32 个字符之间")
	}
	if len(req.Password) < 6 {
		return nil, errors.New("登录密码长度至少需要 6 位")
	}
	if email == "" {
		email = strings.ToLower(username) + "@member.openvod.local"
	} else if !strings.Contains(email, "@") {
		return nil, errors.New("请输入有效的邮箱地址，或留空由系统自动生成")
	}

	var existing domain.User
	if err := s.db.WithContext(ctx).Where("LOWER(username) = ?", strings.ToLower(username)).First(&existing).Error; err == nil {
		return nil, errors.New("该用户名已被占用，请更换一个用户名")
	}
	if err := s.db.WithContext(ctx).Where("LOWER(email) = ?", email).First(&existing).Error; err == nil {
		return nil, errors.New("该邮箱已被注册，请直接登录或使用找回密码")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	nick := strings.TrimSpace(req.Nickname)
	if nick == "" {
		nick = username
	}
	now := time.Now()
	user := domain.User{
		Username:     username,
		Email:        email,
		Nickname:     nick,
		PasswordHash: string(hash),
		Role:         "member",
		GroupID:      2,
		InviteCode:   "OV" + strings.ToUpper(randomHex(3)),
		Status:       1,
		LastLoginAt:  &now,
		LastLoginIP:  remoteIP,
	}
	if err := s.db.WithContext(ctx).Create(&user).Error; err != nil {
		return nil, fmt.Errorf("注册失败，请稍后重试: %w", err)
	}
	if s.onRegister != nil && strings.TrimSpace(req.InviteCode) != "" {
		s.onRegister(ctx, req.InviteCode, user.ID)
	}
	token, exp, err := s.jwt.Sign(user.ID, user.Username, user.Role)
	if err != nil {
		return nil, err
	}
	return &LoginResponse{
		AccessToken: token,
		ExpiresAt:   exp,
		User:        user,
	}, nil
}

func (s *Service) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			writeUnauthorized(w, "missing bearer token")
			return
		}
		claims, err := s.jwt.Verify(strings.TrimSpace(authHeader[7:]))
		if err != nil {
			writeUnauthorized(w, err.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsCtxKey, claims)))
	})
}

func (s *Service) OptionalClaims(r *http.Request) *security.JWTClaims {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return nil
	}
	claims, err := s.jwt.Verify(strings.TrimSpace(authHeader[7:]))
	if err != nil {
		return nil
	}
	return claims
}

func (s *Service) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			writeUnauthorized(w, "missing bearer token")
			return
		}
		token := strings.TrimSpace(authHeader[7:])
		claims, err := s.jwt.Verify(token)
		if err != nil {
			writeUnauthorized(w, err.Error())
			return
		}
		if claims.Role != "super_admin" && claims.Role != "editor" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"code":40301,"message":"admin role required"}`))
			return
		}
		ctx := context.WithValue(r.Context(), claimsCtxKey, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func ClaimsFromContext(ctx context.Context) *security.JWTClaims {
	if c, ok := ctx.Value(claimsCtxKey).(*security.JWTClaims); ok {
		return c
	}
	return nil
}

func writeUnauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = fmt.Fprintf(w, `{"code":40101,"message":%q}`, msg)
}

// --- Web Setup Wizard ---

type SetupStatus struct {
	Installed bool   `json:"installed"`
	SiteName  string `json:"site_name"`
	AdminPath string `json:"admin_path"`
	DBDriver  string `json:"db_driver"`
}

func (s *Service) SetupStatus(ctx context.Context) SetupStatus {
	var setting domain.SystemSetting
	installed := false
	if err := s.db.WithContext(ctx).
		Where("group_name = ? AND key_name = ?", "system", "installed").
		First(&setting).Error; err == nil {
		if v, ok := setting.ValueJSON["value"].(bool); ok && v {
			installed = true
		}
	}
	// If seeded admin already exists in dev mode, treat as ready unless explicitly uninstalled.
	if !installed {
		var adminCount int64
		_ = s.db.WithContext(ctx).Model(&domain.User{}).Where("role = ?", "super_admin").Count(&adminCount).Error
		if adminCount > 0 {
			installed = true
		}
	}

	return SetupStatus{
		Installed: installed,
		SiteName:  s.cfg.App.Name,
		AdminPath: s.cfg.App.AdminPath,
		DBDriver:  s.cfg.Database.Driver,
	}
}

type TestDBRequest struct {
	Driver string `json:"driver"`
	DSN    string `json:"dsn"`
}

func (s *Service) TestDB(req TestDBRequest) error {
	testDB, err := database.Open(config.DatabaseConfig{
		Driver:       req.Driver,
		DSN:          req.DSN,
		MaxOpenConns: 2,
		MaxIdleConns: 1,
	})
	if err != nil {
		return err
	}
	sqlDB, err := testDB.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	return sqlDB.Ping()
}

type InstallRequest struct {
	SiteName      string `json:"site_name"`
	AdminUsername string `json:"admin_username"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`
	AdminPath     string `json:"admin_path"`
	DBDriver      string `json:"db_driver"`
	DBDSN         string `json:"db_dsn"`
}

type InstallResponse struct {
	SiteName  string `json:"site_name"`
	AdminPath string `json:"admin_path"`
	Installed bool   `json:"installed"`
}

func (s *Service) Install(ctx context.Context, req InstallRequest) (*InstallResponse, error) {
	if s.SetupStatus(ctx).Installed {
		return nil, ErrAlreadyInstalled
	}
	if strings.TrimSpace(req.AdminUsername) == "" || len(req.AdminPassword) < 6 {
		return nil, errors.New("管理员用户名不能为空且密码至少 6 位")
	}
	if strings.TrimSpace(req.AdminEmail) == "" {
		req.AdminEmail = strings.ToLower(strings.TrimSpace(req.AdminUsername)) + "@openvod.local"
	} else {
		req.AdminEmail = strings.ToLower(strings.TrimSpace(req.AdminEmail))
	}
	if strings.TrimSpace(req.SiteName) == "" {
		req.SiteName = "OpenVOD"
	}
	if strings.TrimSpace(req.AdminPath) == "" {
		if strings.TrimSpace(s.cfg.App.AdminPath) != "" {
			req.AdminPath = s.cfg.App.AdminPath
		} else {
			req.AdminPath = "/panel-" + randomHex(4)
		}
	}
	if !strings.HasPrefix(req.AdminPath, "/") {
		req.AdminPath = "/" + req.AdminPath
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	admin := domain.User{
		Username:     strings.TrimSpace(req.AdminUsername),
		Email:        req.AdminEmail,
		Nickname:     "超级管理员",
		PasswordHash: string(hash),
		Role:         "super_admin",
		GroupID:      2,
		InviteCode:   "OV" + strings.ToUpper(randomHex(3)),
		Status:       1,
	}
	if err := s.db.WithContext(ctx).Create(&admin).Error; err != nil {
		return nil, fmt.Errorf("create super admin: %w", err)
	}

	s.cfg.App.Name = req.SiteName
	s.cfg.App.AdminPath = req.AdminPath
	if req.DBDriver != "" && req.DBDSN != "" {
		s.cfg.Database.Driver = req.DBDriver
		s.cfg.Database.DSN = req.DBDSN
	}

	_ = s.db.WithContext(ctx).Save(&domain.SystemSetting{
		GroupName: "system",
		KeyName:   "installed",
		ValueJSON: domain.JSONMap{"value": true, "installed_at": time.Now().Format(time.RFC3339)},
	}).Error

	if s.configPath != "" {
		if b, err := yaml.Marshal(s.cfg); err == nil {
			_ = os.WriteFile(s.configPath, b, 0o600)
		}
	}

	return &InstallResponse{
		SiteName:  s.cfg.App.Name,
		AdminPath: s.cfg.App.AdminPath,
		Installed: true,
	}, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
