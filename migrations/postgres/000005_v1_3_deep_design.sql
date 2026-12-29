-- OpenVOD CMS v1.3.0 Deep Feature Design Schema (PostgreSQL 16)

ALTER TABLE videos ADD COLUMN IF NOT EXISTS up_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN IF NOT EXISTS down_count BIGINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN IF NOT EXISTS letter VARCHAR(4) NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN IF NOT EXISTS points_play INT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_videos_hits_day ON videos(hits_day DESC);
CREATE INDEX IF NOT EXISTS idx_videos_hits_week ON videos(hits_week DESC);
CREATE INDEX IF NOT EXISTS idx_videos_letter ON videos(letter);

ALTER TABLE users ADD COLUMN IF NOT EXISTS group_id BIGINT NOT NULL DEFAULT 2;
CREATE INDEX IF NOT EXISTS idx_users_group ON users(group_id);

CREATE TABLE IF NOT EXISTS member_groups (
    id BIGSERIAL PRIMARY KEY,
    code VARCHAR(32) NOT NULL UNIQUE,
    name VARCHAR(64) NOT NULL,
    level INT NOT NULL DEFAULT 0,
    upgrade_points INT NOT NULL DEFAULT 0,
    valid_days INT NOT NULL DEFAULT 30,
    can_watch_vip BOOLEAN NOT NULL DEFAULT FALSE,
    can_download BOOLEAN NOT NULL DEFAULT TRUE,
    ad_free BOOLEAN NOT NULL DEFAULT FALSE,
    trysee_sec INT NOT NULL DEFAULT 60,
    discount_pct INT NOT NULL DEFAULT 100,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS point_logs (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    change_amount INT NOT NULL,
    balance_after INT NOT NULL,
    action VARCHAR(32) NOT NULL,
    ref_id VARCHAR(64) NOT NULL DEFAULT '',
    remark VARCHAR(255) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_pl_user_created ON point_logs(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS actors (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(128) NOT NULL UNIQUE,
    english_name VARCHAR(128) NOT NULL DEFAULT '',
    letter VARCHAR(4) NOT NULL DEFAULT '',
    gender VARCHAR(16) NOT NULL DEFAULT '',
    region VARCHAR(64) NOT NULL DEFAULT '',
    profession VARCHAR(64) NOT NULL DEFAULT '演员',
    avatar_url VARCHAR(512) NOT NULL DEFAULT '',
    birthday VARCHAR(32) NOT NULL DEFAULT '',
    biography TEXT NOT NULL DEFAULT '',
    tmdb_person_id BIGINT NOT NULL DEFAULT 0,
    hits BIGINT NOT NULL DEFAULT 0,
    favorites_count BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_actors_filter ON actors(region, profession, letter);
