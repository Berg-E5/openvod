-- OpenVOD CMS v1.3.0 Deep Feature Design Schema (MySQL 8.0)

ALTER TABLE videos ADD COLUMN up_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN down_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN letter VARCHAR(4) NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN points_play INT NOT NULL DEFAULT 0;
CREATE INDEX idx_videos_hits_day ON videos(hits_day);
CREATE INDEX idx_videos_hits_week ON videos(hits_week);
CREATE INDEX idx_videos_letter ON videos(letter);

ALTER TABLE users ADD COLUMN group_id BIGINT NOT NULL DEFAULT 2;
CREATE INDEX idx_users_group ON users(group_id);

CREATE TABLE IF NOT EXISTS member_groups (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    code VARCHAR(32) NOT NULL,
    name VARCHAR(64) NOT NULL,
    level INT NOT NULL DEFAULT 0,
    upgrade_points INT NOT NULL DEFAULT 0,
    valid_days INT NOT NULL DEFAULT 30,
    can_watch_vip TINYINT(1) NOT NULL DEFAULT 0,
    can_download TINYINT(1) NOT NULL DEFAULT 1,
    ad_free TINYINT(1) NOT NULL DEFAULT 0,
    trysee_sec INT NOT NULL DEFAULT 60,
    discount_pct INT NOT NULL DEFAULT 100,
    is_enabled TINYINT(1) NOT NULL DEFAULT 1,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_mg_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS point_logs (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    change_amount INT NOT NULL,
    balance_after INT NOT NULL,
    action VARCHAR(32) NOT NULL,
    ref_id VARCHAR(64) NOT NULL DEFAULT '',
    remark VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_pl_user_created (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS actors (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    english_name VARCHAR(128) NOT NULL DEFAULT '',
    letter VARCHAR(4) NOT NULL DEFAULT '',
    gender VARCHAR(16) NOT NULL DEFAULT '',
    region VARCHAR(64) NOT NULL DEFAULT '',
    profession VARCHAR(64) NOT NULL DEFAULT '演员',
    avatar_url VARCHAR(512) NOT NULL DEFAULT '',
    birthday VARCHAR(32) NOT NULL DEFAULT '',
    biography TEXT NOT NULL,
    tmdb_person_id BIGINT NOT NULL DEFAULT 0,
    hits BIGINT NOT NULL DEFAULT 0,
    favorites_count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_actors_name (name),
    KEY idx_actors_filter (region, profession, letter)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
