package domain

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// StringSlice provides cross-dialect JSON array storage (PostgreSQL JSONB / MySQL JSON / SQLite TEXT).
type StringSlice []string

func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	b, err := json.Marshal(s)
	return string(b), err
}

func (s *StringSlice) Scan(value any) error {
	if value == nil {
		*s = StringSlice{}
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported StringSlice scan type %T", value)
	}
	if len(raw) == 0 {
		*s = StringSlice{}
		return nil
	}
	return json.Unmarshal(raw, s)
}

// JSONMap provides cross-dialect JSON object storage.
type JSONMap map[string]any

func (m JSONMap) Value() (driver.Value, error) {
	if m == nil {
		return "{}", nil
	}
	b, err := json.Marshal(m)
	return string(b), err
}

func (m *JSONMap) Scan(value any) error {
	if value == nil {
		*m = JSONMap{}
		return nil
	}
	var raw []byte
	switch v := value.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("unsupported JSONMap scan type %T", value)
	}
	if len(raw) == 0 {
		*m = JSONMap{}
		return nil
	}
	return json.Unmarshal(raw, m)
}

type Category struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	ParentID       int64     `gorm:"not null;default:0;index:idx_categories_parent_sort" json:"parent_id"`
	ModelType      string    `gorm:"column:model_type;size:32;not null;default:'video';index" json:"model_type"` // video | article | actor
	Name           string    `gorm:"size:64;not null" json:"name"`
	Slug           string    `gorm:"size:64;not null;uniqueIndex" json:"slug"`
	Icon           string    `gorm:"size:128;not null;default:''" json:"icon"`
	CoverURL       string    `gorm:"column:cover_url;size:512;not null;default:''" json:"cover_url"`
	JumpURL        string    `gorm:"column:jump_url;size:512;not null;default:''" json:"jump_url"`
	TplList        string    `gorm:"column:tpl_list;size:128;not null;default:''" json:"tpl_list"`
	TplDetail      string    `gorm:"column:tpl_detail;size:128;not null;default:''" json:"tpl_detail"`
	TplPlay        string    `gorm:"column:tpl_play;size:128;not null;default:''" json:"tpl_play"`
	SortOrder      int       `gorm:"not null;default:0;index:idx_categories_parent_sort" json:"sort_order"`
	IsVisible      bool      `gorm:"not null;default:true" json:"is_visible"`
	FilterSchema   JSONMap   `gorm:"type:text;not null" json:"filter_schema"`
	SEOTitle       string    `gorm:"column:seo_title;size:255;not null;default:''" json:"seo_title"`
	SEOKeywords    string    `gorm:"column:seo_keywords;size:255;not null;default:''" json:"seo_keywords"`
	SEODescription string    `gorm:"column:seo_description;type:text" json:"seo_description"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

const (
	VideoStatusDraft         int16 = 0
	VideoStatusPublished     int16 = 1
	VideoStatusOffline       int16 = 2
	VideoStatusPendingReview int16 = 3
)

type Video struct {
	ID              int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	CategoryID      int64          `gorm:"not null;index:idx_videos_filter" json:"category_id"`
	Category        *Category      `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	Slug            string         `gorm:"size:160;not null;uniqueIndex" json:"slug"`
	Title           string         `gorm:"size:255;not null;index" json:"title"`
	NormalizedTitle string         `gorm:"size:255;not null;index:idx_videos_dedup" json:"normalized_title"`
	SubTitle        string         `gorm:"size:255;not null;default:''" json:"sub_title"`
	Aliases         StringSlice    `gorm:"type:text;not null" json:"aliases"`
	PosterURL       string         `gorm:"column:poster_url;size:512;not null;default:''" json:"poster_url"`
	BackdropURL     string         `gorm:"column:backdrop_url;size:512;not null;default:''" json:"backdrop_url"`
	Synopsis        string         `gorm:"type:text" json:"synopsis"`
	ReleaseYear     int16          `gorm:"not null;default:0;index:idx_videos_dedup;index:idx_videos_filter" json:"release_year"`
	Region          string         `gorm:"size:64;not null;default:'';index:idx_videos_filter" json:"region"`
	Language        string         `gorm:"size:64;not null;default:''" json:"language"`
	Directors       StringSlice    `gorm:"type:text;not null" json:"directors"`
	Actors          StringSlice    `gorm:"type:text;not null" json:"actors"`
	Genres          StringSlice    `gorm:"type:text;not null" json:"genres"`
	Remarks         string         `gorm:"size:128;not null;default:''" json:"remarks"`
	IsCompleted     bool           `gorm:"not null;default:false" json:"is_completed"`
	Rating          float64        `gorm:"type:decimal(3,1);not null;default:0" json:"rating"`
	RatingCount     int            `gorm:"not null;default:0" json:"rating_count"`
	HitsTotal       int64          `gorm:"not null;default:0;index" json:"hits_total"`
	HitsDay         int64          `gorm:"not null;default:0;index" json:"hits_day"`
	HitsWeek        int64          `gorm:"not null;default:0;index" json:"hits_week"`
	HitsMonth       int64          `gorm:"not null;default:0;index" json:"hits_month"`
	UpCount         int64          `gorm:"column:up_count;not null;default:0" json:"up_count"`
	DownCount       int64          `gorm:"column:down_count;not null;default:0" json:"down_count"`
	Letter          string         `gorm:"column:letter;size:4;not null;default:'';index" json:"letter"`
	PointsPlay      int            `gorm:"column:points_play;not null;default:0" json:"points_play"`
	TMDBID          string         `gorm:"column:tmdb_id;size:32;not null;default:'';index" json:"tmdb_id"`
	DoubanID        string         `gorm:"column:douban_id;size:32;not null;default:'';index" json:"douban_id"`
	IMDBID          string         `gorm:"column:imdb_id;size:32;not null;default:''" json:"imdb_id"`
	LockedFields    StringSlice    `gorm:"column:locked_fields;type:text;not null" json:"locked_fields"`
	SEOTitle        string         `gorm:"column:seo_title;size:255;not null;default:''" json:"seo_title"`
	SEOKeywords     string         `gorm:"column:seo_keywords;size:255;not null;default:''" json:"seo_keywords"`
	SEODescription  string         `gorm:"column:seo_description;type:text" json:"seo_description"`
	Status          int16          `gorm:"not null;default:1;index:idx_videos_filter" json:"status"`
	IsFeatured      bool           `gorm:"not null;default:false" json:"is_featured"`
	ScheduleWeekday int16          `gorm:"column:schedule_weekday;not null;default:0;index" json:"schedule_weekday"` // 0=none 1=Mon..7=Sun
	TVODPriceCents  int            `gorm:"column:tvod_price_cents;not null;default:0" json:"tvod_price_cents"`
	PublishedAt     time.Time      `json:"published_at"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (v *Video) IsFieldLocked(field string) bool {
	for _, f := range v.LockedFields {
		if f == field {
			return true
		}
	}
	return false
}

const (
	SourceTypeHostedHLS    = "hosted_hls"
	SourceTypeExternalM3U8 = "external_m3u8"
	SourceTypeParserJSON   = "parser_json"
	SourceTypeParserIframe = "parser_iframe"
)

type PlaySource struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Code         string    `gorm:"size:64;not null;uniqueIndex" json:"code"`
	Name         string    `gorm:"size:64;not null" json:"name"`
	SourceType   string    `gorm:"size:32;not null" json:"source_type"`
	ParserConfig JSONMap   `gorm:"type:text;not null" json:"parser_config"`
	SortOrder    int       `gorm:"not null;default:0" json:"sort_order"`
	IsEnabled    bool      `gorm:"not null;default:true" json:"is_enabled"`
	Remarks      string    `gorm:"size:255;not null;default:''" json:"remarks"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type MediaAsset struct {
	ID                         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Title                      string    `gorm:"size:255;not null" json:"title"`
	FileHash                   string    `gorm:"size:64;not null;uniqueIndex" json:"file_hash"`
	StorageDriver              string    `gorm:"size:32;not null;default:'local'" json:"storage_driver"`
	Bucket                     string    `gorm:"size:128;not null;default:''" json:"bucket"`
	SourceKey                  string    `gorm:"size:512;not null;default:''" json:"source_key"`
	MasterM3U8Key              string    `gorm:"column:master_m3u8_key;size:512;not null;default:''" json:"master_m3u8_key"`
	PosterKey                  string    `gorm:"column:poster_key;size:512;not null;default:''" json:"poster_key"`
	SpriteVTTKey               string    `gorm:"column:sprite_vtt_key;size:512;not null;default:''" json:"sprite_vtt_key"`
	SpriteImgKey               string    `gorm:"column:sprite_img_key;size:512;not null;default:''" json:"sprite_img_key"`
	Renditions                 JSONMap   `gorm:"column:renditions;type:text;not null" json:"renditions"`
	HLSKeyID                   string    `gorm:"column:hls_key_id;size:64;not null;default:''" json:"hls_key_id"`
	HLSKeyCipher               string    `gorm:"column:hls_key_cipher;size:255;not null;default:''" json:"-"`
	VideoCodec                 string    `gorm:"size:32;not null;default:''" json:"video_codec"`
	AudioCodec                 string    `gorm:"size:32;not null;default:''" json:"audio_codec"`
	Width                      int       `gorm:"not null;default:0" json:"width"`
	Height                     int       `gorm:"not null;default:0" json:"height"`
	DurationSec                int       `gorm:"not null;default:0" json:"duration_sec"`
	FileSize                   int64     `gorm:"not null;default:0" json:"file_size"`
	TranscodeStatus            int16     `gorm:"not null;default:0;index" json:"transcode_status"`
	DeleteSourceAfterTranscode bool      `gorm:"not null;default:false" json:"delete_source_after_transcode"`
	UploadedBy                 *int64    `json:"uploaded_by,omitempty"`
	CreatedAt                  time.Time `json:"created_at"`
	UpdatedAt                  time.Time `json:"updated_at"`
}

type VideoEpisode struct {
	ID            int64       `gorm:"primaryKey;autoIncrement" json:"id"`
	VideoID       int64       `gorm:"not null;uniqueIndex:uk_ep_video_source_no;index:idx_ep_lookup" json:"video_id"`
	SourceID      int64       `gorm:"not null;uniqueIndex:uk_ep_video_source_no;index:idx_ep_lookup" json:"source_id"`
	Source        *PlaySource `gorm:"foreignKey:SourceID" json:"source,omitempty"`
	AssetID       *int64      `json:"asset_id,omitempty"`
	Asset         *MediaAsset `gorm:"foreignKey:AssetID" json:"asset,omitempty"`
	EpisodeNo     int         `gorm:"not null;default:1;uniqueIndex:uk_ep_video_source_no" json:"episode_no"`
	Title         string      `gorm:"size:128;not null" json:"title"`
	PlayURL       string      `gorm:"column:play_url;type:text;not null" json:"play_url"`
	Subtitles     JSONMap     `gorm:"column:subtitles;type:text;not null" json:"subtitles"`
	DurationSec   int         `gorm:"column:duration_sec;not null;default:0" json:"duration_sec"`
	IntroEndSec   int         `gorm:"column:intro_end_sec;not null;default:0" json:"intro_end_sec"`
	OutroStartSec int         `gorm:"column:outro_start_sec;not null;default:0" json:"outro_start_sec"`
	IsVIP         bool        `gorm:"column:is_vip;not null;default:false" json:"is_vip"`
	PreviewSec    int         `gorm:"not null;default:0" json:"preview_sec"`
	SortOrder     int         `gorm:"not null;default:0;index:idx_ep_lookup" json:"sort_order"`
	RawHash       string      `gorm:"size:64;not null;default:''" json:"raw_hash"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

type TranscodeJob struct {
	ID             int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	AssetID        int64      `gorm:"not null;index" json:"asset_id"`
	Preset         string     `gorm:"size:64;not null;default:'auto_remux'" json:"preset"`
	EncryptHLS     bool       `gorm:"column:encrypt_hls;not null;default:false" json:"encrypt_hls"`
	GenerateSprite bool       `gorm:"column:generate_sprite;not null;default:true" json:"generate_sprite"`
	Status         string     `gorm:"column:status;size:32;not null;default:'pending';index" json:"status"`
	ProgressPct    int16      `gorm:"column:progress_pct;not null;default:0" json:"progress_pct"`
	WorkerID       string     `gorm:"column:worker_id;size:128;not null;default:''" json:"worker_id"`
	HWAccel        string     `gorm:"column:hw_accel;size:32;not null;default:'none'" json:"hw_accel"`
	Attempts       int16      `gorm:"not null;default:0" json:"attempts"`
	MaxAttempts    int16      `gorm:"not null;default:3" json:"max_attempts"`
	ErrorMessage   string     `gorm:"type:text" json:"error_message"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type CollectSource struct {
	ID           int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Name         string     `gorm:"size:128;not null" json:"name"`
	APIURL       string     `gorm:"column:api_url;size:512;not null" json:"api_url"`
	Protocol     string     `gorm:"column:protocol;size:32;not null;default:'maccms_json'" json:"protocol"`
	PluginID     string     `gorm:"column:plugin_id;size:64;not null;default:''" json:"plugin_id"`
	AuthHeaders  JSONMap    `gorm:"column:auth_headers;type:text;not null" json:"auth_headers"`
	ProxyURL     string     `gorm:"column:proxy_url;size:255;not null;default:''" json:"proxy_url"`
	RateLimitQPS int        `gorm:"column:rate_limit_qps;not null;default:5" json:"rate_limit_qps"`
	SyncPolicy   JSONMap    `gorm:"type:text;not null" json:"sync_policy"`
	CronExpr     string     `gorm:"size:64;not null;default:''" json:"cron_expr"`
	IsEnabled    bool       `gorm:"not null;default:true" json:"is_enabled"`
	LastSyncedAt *time.Time `json:"last_synced_at,omitempty"`
	LastCursor   string     `gorm:"size:128;not null;default:''" json:"last_cursor"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type CollectMapping struct {
	ID              int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	CollectSourceID int64  `gorm:"not null;uniqueIndex:uk_collect_map" json:"collect_source_id"`
	RemoteTypeID    string `gorm:"size:64;not null;uniqueIndex:uk_collect_map" json:"remote_type_id"`
	RemoteTypeName  string `gorm:"size:128;not null;default:''" json:"remote_type_name"`
	LocalCategoryID int64  `gorm:"not null" json:"local_category_id"`
}

type CollectLog struct {
	ID              int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	CollectSourceID int64      `gorm:"not null;index" json:"collect_source_id"`
	TriggerType     string     `gorm:"size:32;not null;default:'manual'" json:"trigger_type"`
	HoursWindow     int        `gorm:"not null;default:24" json:"hours_window"`
	Status          string     `gorm:"size:32;not null;default:'running'" json:"status"`
	CurrentPage     int        `gorm:"not null;default:0" json:"current_page"`
	TotalPages      int        `gorm:"not null;default:0" json:"total_pages"`
	CreatedCount    int        `gorm:"not null;default:0" json:"created_count"`
	UpdatedCount    int        `gorm:"not null;default:0" json:"updated_count"`
	SkippedCount    int        `gorm:"not null;default:0" json:"skipped_count"`
	FailedCount     int        `gorm:"not null;default:0" json:"failed_count"`
	ErrorSummary    string     `gorm:"type:text" json:"error_summary"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}

type User struct {
	ID           int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Username     string     `gorm:"size:64;not null;uniqueIndex" json:"username"`
	Email        string     `gorm:"size:128;not null;uniqueIndex" json:"email"`
	Nickname     string     `gorm:"size:64;not null;default:''" json:"nickname"`
	AvatarURL    string     `gorm:"column:avatar_url;size:512;not null;default:''" json:"avatar_url"`
	PasswordHash string     `gorm:"column:password_hash;size:255;not null" json:"-"`
	Role         string     `gorm:"column:role;size:32;not null;default:'member'" json:"role"`
	GroupID      int64      `gorm:"column:group_id;not null;default:2;index" json:"group_id"`
	VIPLevel     int16      `gorm:"column:vip_level;not null;default:0" json:"vip_level"`
	VIPExpireAt  *time.Time `gorm:"column:vip_expire_at" json:"vip_expire_at,omitempty"`
	Points       int        `gorm:"column:points;not null;default:0" json:"points"`
	TOTPSecret   string     `gorm:"column:totp_secret;size:255;not null;default:''" json:"-"`
	TOTPEnabled  bool       `gorm:"column:totp_enabled;not null;default:false" json:"totp_enabled"`
	InviteCode   string     `gorm:"column:invite_code;size:32;not null;default:'';index" json:"invite_code"`
	InvitedBy    *int64     `gorm:"column:invited_by" json:"invited_by,omitempty"`
	Status       int16      `gorm:"column:status;not null;default:1" json:"status"`
	LastLoginAt  *time.Time `gorm:"column:last_login_at" json:"last_login_at,omitempty"`
	LastLoginIP  string     `gorm:"column:last_login_ip;size:64;not null;default:''" json:"last_login_ip"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type ThemeRecord struct {
	ID             string    `gorm:"size:64;primaryKey" json:"id"`
	Name           string    `gorm:"size:128;not null" json:"name"`
	Version        string    `gorm:"size:32;not null;default:'1.0.0'" json:"version"`
	Engine         string    `gorm:"size:32;not null;default:'pongo2'" json:"engine"`
	Author         string    `gorm:"size:64;not null;default:''" json:"author"`
	Manifest       JSONMap   `gorm:"type:text;not null" json:"manifest"`
	SettingsValues JSONMap   `gorm:"type:text;not null" json:"settings_values"`
	IsActive       bool      `gorm:"not null;default:false" json:"is_active"`
	InstalledAt    time.Time `json:"installed_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (ThemeRecord) TableName() string { return "themes" }

type PluginRecord struct {
	ID           string    `gorm:"size:64;primaryKey" json:"id"`
	Name         string    `gorm:"size:128;not null" json:"name"`
	Version      string    `gorm:"size:32;not null;default:'1.0.0'" json:"version"`
	Runtime      string    `gorm:"size:32;not null;default:'goja_js'" json:"runtime"`
	Manifest     JSONMap   `gorm:"type:text;not null" json:"manifest"`
	ConfigValues JSONMap   `gorm:"type:text;not null" json:"config_values"`
	IsEnabled    bool      `gorm:"not null;default:false" json:"is_enabled"`
	InstalledAt  time.Time `json:"installed_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (PluginRecord) TableName() string { return "plugins" }

type PluginKV struct {
	PluginID  string    `gorm:"size:64;primaryKey" json:"plugin_id"`
	K         string    `gorm:"column:k;size:128;primaryKey" json:"k"`
	V         JSONMap   `gorm:"column:v;type:text;not null" json:"v"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PluginKV) TableName() string { return "plugin_kv" }

type Tag struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name       string    `gorm:"size:64;not null" json:"name"`
	Slug       string    `gorm:"size:64;not null;uniqueIndex" json:"slug"`
	TagType    string    `gorm:"size:32;not null;default:'genre'" json:"tag_type"`
	VideoCount int       `gorm:"not null;default:0" json:"video_count"`
	CreatedAt  time.Time `json:"created_at"`
}

type VideoTag struct {
	TagID   int64 `gorm:"primaryKey" json:"tag_id"`
	VideoID int64 `gorm:"primaryKey;index" json:"video_id"`
}

type UserHistory struct {
	ID          int64         `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      int64         `gorm:"not null;uniqueIndex:uk_uh_user_video;index:idx_uh_recent" json:"user_id"`
	VideoID     int64         `gorm:"not null;uniqueIndex:uk_uh_user_video" json:"video_id"`
	Video       *Video        `gorm:"foreignKey:VideoID" json:"video,omitempty"`
	EpisodeID   int64         `gorm:"not null" json:"episode_id"`
	Episode     *VideoEpisode `gorm:"foreignKey:EpisodeID" json:"episode,omitempty"`
	ProgressSec int           `gorm:"not null;default:0" json:"progress_sec"`
	DurationSec int           `gorm:"not null;default:0" json:"duration_sec"`
	UpdatedAt   time.Time     `gorm:"index:idx_uh_recent" json:"updated_at"`
}

type UserFavorite struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    int64     `gorm:"not null;uniqueIndex:uk_uf_user_video" json:"user_id"`
	VideoID   int64     `gorm:"not null;uniqueIndex:uk_uf_user_video" json:"video_id"`
	Video     *Video    `gorm:"foreignKey:VideoID" json:"video,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Danmaku struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	EpisodeID  int64     `gorm:"not null;index:idx_dm_ep" json:"episode_id"`
	UserID     *int64    `json:"user_id,omitempty"`
	TimeOffset float64   `gorm:"type:decimal(10,3);not null;default:0;index:idx_dm_ep" json:"time_offset"`
	Color      string    `gorm:"size:16;not null;default:'#FFFFFF'" json:"color"`
	Mode       int16     `gorm:"not null;default:0" json:"mode"`
	Content    string    `gorm:"size:255;not null" json:"content"`
	IPHash     string    `gorm:"column:ip_hash;size:64;not null;default:''" json:"-"`
	Status     int16     `gorm:"not null;default:1;index:idx_dm_ep" json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Danmaku) TableName() string { return "danmaku" }

type Comment struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	VideoID    *int64    `gorm:"index:idx_cmt_video" json:"video_id,omitempty"`
	UserID     *int64    `json:"user_id,omitempty"`
	ParentID   int64     `gorm:"not null;default:0" json:"parent_id"`
	AuthorName string    `gorm:"size:64;not null;default:''" json:"author_name"`
	Content    string    `gorm:"type:text;not null" json:"content"`
	Rating     int16     `gorm:"not null;default:0" json:"rating"`
	LikesCount int       `gorm:"not null;default:0" json:"likes_count"`
	IPHash     string    `gorm:"column:ip_hash;size:64;not null;default:''" json:"-"`
	Status     int16     `gorm:"not null;default:1;index:idx_cmt_video" json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

type SystemSetting struct {
	GroupName string    `gorm:"column:group_name;size:64;primaryKey" json:"group_name"`
	KeyName   string    `gorm:"column:key_name;size:64;primaryKey" json:"key_name"`
	ValueJSON JSONMap   `gorm:"column:value_json;type:text;not null" json:"value_json"`
	IsSecret  bool      `gorm:"column:is_secret;not null;default:false" json:"is_secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

// --- V1.0 GA Commercialization & Security Models ---

type RedeemCard struct {
	ID        int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	Code      string     `gorm:"column:code;size:64;not null;uniqueIndex" json:"code"`
	CardType  string     `gorm:"column:card_type;size:32;not null;default:'vip_days'" json:"card_type"` // vip_days | points
	Value     int        `gorm:"column:value;not null;default:30" json:"value"`
	BatchNo   string     `gorm:"column:batch_no;size:64;not null;default:'';index" json:"batch_no"`
	UsedBy    *int64     `gorm:"column:used_by" json:"used_by,omitempty"`
	UsedAt    *time.Time `gorm:"column:used_at" json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type AdSlot struct {
	SlotKey   string    `gorm:"column:slot_key;size:64;primaryKey" json:"slot_key"`
	Name      string    `gorm:"column:name;size:128;not null" json:"name"`
	HTMLCode  string    `gorm:"column:html_code;type:text;not null" json:"html_code"`
	IsEnabled bool      `gorm:"column:is_enabled;not null;default:false" json:"is_enabled"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AuditLog struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    int64     `gorm:"column:user_id;not null;default:0;index" json:"user_id"`
	Username  string    `gorm:"column:username;size:64;not null;default:''" json:"username"`
	Action    string    `gorm:"column:action;size:64;not null;index" json:"action"`
	Target    string    `gorm:"column:target;size:128;not null;default:''" json:"target"`
	IP        string    `gorm:"column:ip;size:64;not null;default:''" json:"ip"`
	Detail    string    `gorm:"column:detail;type:text;not null" json:"detail"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// --- V1.1 Feature Models (Topics, Hot Searches, Orders/TVOD, Checkins, Referrals, Health Checks) ---

type Topic struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Slug        string    `gorm:"column:slug;size:128;not null;uniqueIndex" json:"slug"`
	Title       string    `gorm:"column:title;size:160;not null" json:"title"`
	SubTitle    string    `gorm:"column:sub_title;size:255;not null;default:''" json:"sub_title"`
	CoverURL    string    `gorm:"column:cover_url;size:512;not null;default:''" json:"cover_url"`
	Description string    `gorm:"column:description;type:text;not null" json:"description"`
	SortOrder   int       `gorm:"column:sort_order;not null;default:0" json:"sort_order"`
	IsVisible   bool      `gorm:"column:is_visible;not null;default:true" json:"is_visible"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TopicVideo struct {
	TopicID   int64 `gorm:"column:topic_id;primaryKey" json:"topic_id"`
	VideoID   int64 `gorm:"column:video_id;primaryKey;index" json:"video_id"`
	SortOrder int   `gorm:"column:sort_order;not null;default:0" json:"sort_order"`
}

type SearchKeyword struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Keyword        string    `gorm:"column:keyword;size:128;not null;uniqueIndex" json:"keyword"`
	HitCount       int64     `gorm:"column:hit_count;not null;default:1;index" json:"hit_count"`
	LastResults    int64     `gorm:"column:last_results;not null;default:0" json:"last_results"`
	LastSearchedAt time.Time `gorm:"column:last_searched_at" json:"last_searched_at"`
}

type Order struct {
	ID          int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderNo     string     `gorm:"column:order_no;size:64;not null;uniqueIndex" json:"order_no"`
	UserID      int64      `gorm:"column:user_id;not null;index" json:"user_id"`
	ProductType string     `gorm:"column:product_type;size:32;not null" json:"product_type"` // vip_days | points | tvod_video
	ProductID   int64      `gorm:"column:product_id;not null;default:0" json:"product_id"`   // video_id for tvod_video
	ProductName string     `gorm:"column:product_name;size:160;not null" json:"product_name"`
	Value       int        `gorm:"column:value;not null;default:0" json:"value"` // vip days or points
	AmountCents int        `gorm:"column:amount_cents;not null;default:0" json:"amount_cents"`
	Currency    string     `gorm:"column:currency;size:16;not null;default:'CNY'" json:"currency"`
	Gateway     string     `gorm:"column:gateway;size:32;not null;default:'epay'" json:"gateway"` // epay | stripe | usdt | manual
	TradeNo     string     `gorm:"column:trade_no;size:128;not null;default:''" json:"trade_no"`
	PayURL      string     `gorm:"column:pay_url;size:512;not null;default:''" json:"pay_url"`
	Status      string     `gorm:"column:status;size:32;not null;default:'pending';index" json:"status"` // pending | paid | cancelled
	PaidAt      *time.Time `gorm:"column:paid_at" json:"paid_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type UserPurchase struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID    int64     `gorm:"column:user_id;not null;uniqueIndex:uk_up_user_video" json:"user_id"`
	VideoID   int64     `gorm:"column:video_id;not null;uniqueIndex:uk_up_user_video" json:"video_id"`
	OrderNo   string    `gorm:"column:order_no;size:64;not null;default:''" json:"order_no"`
	CreatedAt time.Time `json:"created_at"`
}

type UserCheckin struct {
	ID            int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID        int64     `gorm:"column:user_id;not null;uniqueIndex:uk_uc_user_day" json:"user_id"`
	CheckinDate   string    `gorm:"column:checkin_date;size:16;not null;uniqueIndex:uk_uc_user_day" json:"checkin_date"`
	StreakDays    int       `gorm:"column:streak_days;not null;default:1" json:"streak_days"`
	PointsAwarded int       `gorm:"column:points_awarded;not null;default:10" json:"points_awarded"`
	CreatedAt     time.Time `json:"created_at"`
}

type Referral struct {
	ID            int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	InviterID     int64     `gorm:"column:inviter_id;not null;index" json:"inviter_id"`
	InviteeID     int64     `gorm:"column:invitee_id;not null;uniqueIndex" json:"invitee_id"`
	InviteCode    string    `gorm:"column:invite_code;size:32;not null" json:"invite_code"`
	RewardVIPDays int       `gorm:"column:reward_vip_days;not null;default:3" json:"reward_vip_days"`
	RewardPoints  int       `gorm:"column:reward_points;not null;default:50" json:"reward_points"`
	CreatedAt     time.Time `json:"created_at"`
}

type LinkHealthCheck struct {
	ID         int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	SourceID   int64     `gorm:"column:source_id;not null;index" json:"source_id"`
	SourceCode string    `gorm:"column:source_code;size:64;not null;default:''" json:"source_code"`
	EpisodeID  int64     `gorm:"column:episode_id;not null;index" json:"episode_id"`
	PlayURL    string    `gorm:"column:play_url;type:text;not null" json:"play_url"`
	HTTPStatus int       `gorm:"column:http_status;not null;default:0" json:"http_status"`
	LatencyMS  int       `gorm:"column:latency_ms;not null;default:0" json:"latency_ms"`
	IsAlive    bool      `gorm:"column:is_alive;not null;default:false;index" json:"is_alive"`
	ErrorMsg   string    `gorm:"column:error_msg;type:text;not null" json:"error_msg"`
	CheckedAt  time.Time `gorm:"column:checked_at;index" json:"checked_at"`
}

// --- V1.2 MacCMS Parity & Webmaster Pro Models (Downloads, Articles/News, Reports, Guestbook, Friend Links) ---

type VideoDownload struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	VideoID     int64     `gorm:"column:video_id;not null;index" json:"video_id"`
	Provider    string    `gorm:"column:provider;size:64;not null;default:'quark'" json:"provider"` // quark | baidu | aliyun | magnet | direct
	Title       string    `gorm:"column:title;size:160;not null" json:"title"`
	DownloadURL string    `gorm:"column:download_url;type:text;not null" json:"download_url"`
	ExtractCode string    `gorm:"column:extract_code;size:32;not null;default:''" json:"extract_code"`
	FileSize    string    `gorm:"column:file_size;size:32;not null;default:''" json:"file_size"`
	SortOrder   int       `gorm:"column:sort_order;not null;default:0" json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
}

type Article struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Slug           string    `gorm:"column:slug;size:160;not null;uniqueIndex" json:"slug"`
	Title          string    `gorm:"column:title;size:255;not null" json:"title"`
	Category       string    `gorm:"column:category;size:64;not null;default:'影视资讯';index" json:"category"`
	CoverURL       string    `gorm:"column:cover_url;size:512;not null;default:''" json:"cover_url"`
	Summary        string    `gorm:"column:summary;type:text;not null" json:"summary"`
	ContentHTML    string    `gorm:"column:content_html;type:text;not null" json:"content_html"`
	Author         string    `gorm:"column:author;size:64;not null;default:'编辑部'" json:"author"`
	RelatedVideoID *int64    `gorm:"column:related_video_id;index" json:"related_video_id,omitempty"`
	Hits           int64     `gorm:"column:hits;not null;default:0" json:"hits"`
	Status         int16     `gorm:"column:status;not null;default:1;index" json:"status"` // 0:draft 1:published
	PublishedAt    time.Time `gorm:"column:published_at;index" json:"published_at"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type VideoReport struct {
	ID          int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	VideoID     int64      `gorm:"column:video_id;not null;index" json:"video_id"`
	EpisodeID   int64      `gorm:"column:episode_id;not null;default:0" json:"episode_id"`
	VideoTitle  string     `gorm:"column:video_title;size:255;not null;default:''" json:"video_title"`
	SourceCode  string     `gorm:"column:source_code;size:64;not null;default:''" json:"source_code"`
	Reason      string     `gorm:"column:reason;size:64;not null" json:"reason"` // cannot_play | wrong_episode | bad_quality | subtitle_error | other
	Detail      string     `gorm:"column:detail;type:text;not null" json:"detail"`
	ReporterIP  string     `gorm:"column:reporter_ip;size:64;not null;default:''" json:"reporter_ip"`
	Status      string     `gorm:"column:status;size:32;not null;default:'open';index" json:"status"` // open | resolved | ignored
	AdminNote   string     `gorm:"column:admin_note;type:text;not null" json:"admin_note"`
	ResolvedAt  *time.Time `gorm:"column:resolved_at" json:"resolved_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Guestbook struct {
	ID         int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID     *int64     `gorm:"column:user_id" json:"user_id,omitempty"`
	AuthorName string     `gorm:"column:author_name;size:64;not null;default:'匿名影迷'" json:"author_name"`
	Category   string     `gorm:"column:category;size:32;not null;default:'request'" json:"category"` // request(求片) | feedback(建议)
	Content    string     `gorm:"column:content;type:text;not null" json:"content"`
	AdminReply string     `gorm:"column:admin_reply;type:text;not null" json:"admin_reply"`
	Status     string     `gorm:"column:status;size:32;not null;default:'open';index" json:"status"` // open | fulfilled | replied
	IPHash     string     `gorm:"column:ip_hash;size:64;not null;default:''" json:"-"`
	RepliedAt  *time.Time `gorm:"column:replied_at" json:"replied_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type FriendLink struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name      string    `gorm:"column:name;size:128;not null" json:"name"`
	URL       string    `gorm:"column:url;size:512;not null" json:"url"`
	LogoURL   string    `gorm:"column:logo_url;size:512;not null;default:''" json:"logo_url"`
	SortOrder int       `gorm:"column:sort_order;not null;default:0" json:"sort_order"`
	IsEnabled bool      `gorm:"column:is_enabled;not null;default:true" json:"is_enabled"`
	CreatedAt time.Time `json:"created_at"`
}

// --- V1.3 Deep Feature Design Models (Member Groups, Point Ledger, Actor Profiles) ---

type MemberGroup struct {
	ID              int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Code            string    `gorm:"column:code;size:32;not null;uniqueIndex" json:"code"` // guest | member | vip_silver | vip_gold
	Name            string    `gorm:"column:name;size:64;not null" json:"name"`
	Level           int       `gorm:"column:level;not null;default:0" json:"level"`
	UpgradePoints   int       `gorm:"column:upgrade_points;not null;default:0" json:"upgrade_points"` // default monthly points
	PointsDay       int       `gorm:"column:points_day;not null;default:0" json:"points_day"`
	PointsWeek      int       `gorm:"column:points_week;not null;default:0" json:"points_week"`
	PointsMonth     int       `gorm:"column:points_month;not null;default:0" json:"points_month"`
	PointsYear      int       `gorm:"column:points_year;not null;default:0" json:"points_year"`
	ValidDays       int       `gorm:"column:valid_days;not null;default:30" json:"valid_days"`
	CanWatchVIP     bool      `gorm:"column:can_watch_vip;not null;default:false" json:"can_watch_vip"`
	CanDownload     bool      `gorm:"column:can_download;not null;default:true" json:"can_download"`
	AdFree          bool      `gorm:"column:ad_free;not null;default:false" json:"ad_free"`
	TryseeSec       int       `gorm:"column:trysee_sec;not null;default:60" json:"trysee_sec"`
	DiscountPct     int       `gorm:"column:discount_pct;not null;default:100" json:"discount_pct"` // 100=full price, 80=20% off TVOD
	CategoryPopedom JSONMap   `gorm:"column:category_popedom;type:text" json:"category_popedom"`
	IsEnabled       bool      `gorm:"column:is_enabled;not null;default:true" json:"is_enabled"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type PointLog struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       int64     `gorm:"column:user_id;not null;index" json:"user_id"`
	ChangeAmount int       `gorm:"column:change_amount;not null" json:"change_amount"`
	BalanceAfter int       `gorm:"column:balance_after;not null" json:"balance_after"`
	Action       string    `gorm:"column:action;size:32;not null;index" json:"action"` // checkin | referral | redeem | upgrade_group | unlock_video | order
	RefID        string    `gorm:"column:ref_id;size:64;not null;default:''" json:"ref_id"`
	Remark       string    `gorm:"column:remark;size:255;not null;default:''" json:"remark"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
}

type Actor struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name           string    `gorm:"column:name;size:128;not null;uniqueIndex" json:"name"`
	EnglishName    string    `gorm:"column:english_name;size:128;not null;default:''" json:"english_name"`
	Letter         string    `gorm:"column:letter;size:4;not null;default:'';index" json:"letter"`
	Gender         string    `gorm:"column:gender;size:16;not null;default:''" json:"gender"`
	Region         string    `gorm:"column:region;size:64;not null;default:'';index" json:"region"`
	Profession     string    `gorm:"column:profession;size:64;not null;default:'演员';index" json:"profession"`
	AvatarURL      string    `gorm:"column:avatar_url;size:512;not null;default:''" json:"avatar_url"`
	Birthday       string    `gorm:"column:birthday;size:32;not null;default:''" json:"birthday"`
	Biography      string    `gorm:"column:biography;type:text;not null" json:"biography"`
	TMDBPersonID   int64     `gorm:"column:tmdb_person_id;not null;default:0;index" json:"tmdb_person_id"`
	Hits           int64     `gorm:"column:hits;not null;default:0" json:"hits"`
	FavoritesCount int64     `gorm:"column:favorites_count;not null;default:0" json:"favorites_count"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
