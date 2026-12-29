package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	App        AppConfig        `yaml:"app"`
	Database   DatabaseConfig   `yaml:"database"`
	Redis      RedisConfig      `yaml:"redis"`
	Search     SearchConfig     `yaml:"search"`
	Storage    StorageConfig    `yaml:"storage"`
	Security   SecurityConfig   `yaml:"security"`
	Transcoder TranscoderConfig `yaml:"transcoder"`
}

type AppConfig struct {
	Name        string `yaml:"name"`
	Env         string `yaml:"env"`
	ListenAddr  string `yaml:"listen_addr"`
	BaseURL     string `yaml:"base_url"`
	AdminPath   string `yaml:"admin_path"`
	EnableSSR   bool   `yaml:"enable_ssr"`
	ThemesDir   string `yaml:"themes_dir"`
	PluginsDir  string `yaml:"plugins_dir"`
	ActiveTheme string `yaml:"active_theme"`
}

type DatabaseConfig struct {
	Driver       string `yaml:"driver"` // postgres | mysql | sqlite
	DSN          string `yaml:"dsn"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

type RedisConfig struct {
	Enabled  bool   `yaml:"enabled"`
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

type SearchConfig struct {
	Driver       string `yaml:"driver"` // db | meilisearch
	MeiliHost    string `yaml:"meili_host"`
	MeiliAPIKey  string `yaml:"meili_api_key"`
	MeiliIndex   string `yaml:"meili_index"`
}

type StorageConfig struct {
	Driver        string   `yaml:"driver"` // local | s3
	LocalDir      string   `yaml:"local_dir"`
	PublicBaseURL string   `yaml:"public_base_url"`
	S3            S3Config `yaml:"s3"`
}

type S3Config struct {
	Endpoint       string `yaml:"endpoint"`
	Region         string `yaml:"region"`
	Bucket         string `yaml:"bucket"`
	AccessKey      string `yaml:"access_key"`
	SecretKey      string `yaml:"secret_key"`
	ForcePathStyle bool   `yaml:"force_path_style"`
}

type SecurityConfig struct {
	JWTSecret           string   `yaml:"jwt_secret"`
	PlaySignSecret      string   `yaml:"play_sign_secret"`
	PlaySignTTLSec      int64    `yaml:"play_sign_ttl_sec"`
	RateLimitPerMinute  int      `yaml:"rate_limit_per_minute"`
	AuthLimitPerMinute  int      `yaml:"auth_limit_per_minute"`
	CORSAllowedOrigins  []string `yaml:"cors_allowed_origins"`
}

type TranscoderConfig struct {
	FFmpegBin   string `yaml:"ffmpeg_bin"`
	FFprobeBin  string `yaml:"ffprobe_bin"`
	WorkDir     string `yaml:"work_dir"`
	HWAccel     string `yaml:"hw_accel"`
	Concurrency int    `yaml:"concurrency"`
}

func Default() *Config {
	return &Config{
		App: AppConfig{
			Name:        "OpenVOD",
			Env:         "development",
			ListenAddr:  ":8080",
			BaseURL:     "http://localhost:8080",
			AdminPath:   "/panel-openvod",
			EnableSSR:   true,
			ThemesDir:   "./themes",
			PluginsDir:  "./plugins",
			ActiveTheme: "default",
		},
		Database: DatabaseConfig{
			Driver:       "sqlite",
			DSN:          "./data/openvod.db",
			MaxOpenConns: 25,
			MaxIdleConns: 5,
		},
		Search: SearchConfig{
			Driver:     "db",
			MeiliHost:  "http://127.0.0.1:7700",
			MeiliIndex: "openvod_videos",
		},
		Storage: StorageConfig{
			Driver:        "local",
			LocalDir:      "./data/uploads",
			PublicBaseURL: "http://localhost:8080/media",
		},
		Security: SecurityConfig{
			JWTSecret:          "dev-insecure-jwt-secret-change-me",
			PlaySignSecret:     "dev-insecure-play-sign-secret-change-me",
			PlaySignTTLSec:     7200,
			RateLimitPerMinute: 300,
			AuthLimitPerMinute: 20,
			CORSAllowedOrigins: []string{"http://localhost:3000", "http://localhost:5173"},
		},
		Transcoder: TranscoderConfig{
			FFmpegBin:   "ffmpeg",
			FFprobeBin:  "ffprobe",
			WorkDir:     "./data/transcode_tmp",
			HWAccel:     "none",
			Concurrency: 2,
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("read config %s: %w", path, err)
			}
		} else if err := yaml.Unmarshal(raw, cfg); err != nil {
			return nil, fmt.Errorf("parse config %s: %w", path, err)
		}
	}

	if v := os.Getenv("OPENVOD_ENV"); v != "" {
		cfg.App.Env = v
	}
	if v := os.Getenv("OPENVOD_LISTEN_ADDR"); v != "" {
		cfg.App.ListenAddr = v
	}
	if v := os.Getenv("OPENVOD_BASE_URL"); v != "" {
		cfg.App.BaseURL = v
	}
	if v := os.Getenv("OPENVOD_ADMIN_PATH"); v != "" {
		cfg.App.AdminPath = v
	}
	if v := os.Getenv("OPENVOD_DB_DRIVER"); v != "" {
		cfg.Database.Driver = v
	}
	if v := os.Getenv("OPENVOD_DB_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("OPENVOD_REDIS_ADDR"); v != "" {
		cfg.Redis.Enabled = true
		cfg.Redis.Addr = v
	}
	if v := os.Getenv("OPENVOD_REDIS_PASSWORD"); v != "" {
		cfg.Redis.Password = v
	}
	if v := os.Getenv("OPENVOD_MEILI_HOST"); v != "" {
		cfg.Search.Driver = "meilisearch"
		cfg.Search.MeiliHost = v
	}
	if v := os.Getenv("OPENVOD_MEILI_API_KEY"); v != "" {
		cfg.Search.MeiliAPIKey = v
	}
	if v := os.Getenv("OPENVOD_JWT_SECRET"); v != "" {
		cfg.Security.JWTSecret = v
	}
	if v := os.Getenv("OPENVOD_PLAY_SIGN_SECRET"); v != "" {
		cfg.Security.PlaySignSecret = v
	}

	return cfg, nil
}
