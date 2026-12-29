-- OpenVOD CMS v1.3.0 Deep Feature Design Schema (SQLite 3)

ALTER TABLE videos ADD COLUMN up_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN down_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN letter TEXT NOT NULL DEFAULT '';
ALTER TABLE videos ADD COLUMN points_play INTEGER NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_videos_hits_day ON videos(hits_day DESC);
CREATE INDEX IF NOT EXISTS idx_videos_hits_week ON videos(hits_week DESC);
CREATE INDEX IF NOT EXISTS idx_videos_letter ON videos(letter);

ALTER TABLE users ADD COLUMN group_id INTEGER NOT NULL DEFAULT 2;
CREATE INDEX IF NOT EXISTS idx_users_group ON users(group_id);

CREATE TABLE IF NOT EXISTS member_groups (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    level INTEGER NOT NULL DEFAULT 0,
    upgrade_points INTEGER NOT NULL DEFAULT 0,
    valid_days INTEGER NOT NULL DEFAULT 30,
    can_watch_vip INTEGER NOT NULL DEFAULT 0,
    can_download INTEGER NOT NULL DEFAULT 1,
    ad_free INTEGER NOT NULL DEFAULT 0,
    trysee_sec INTEGER NOT NULL DEFAULT 60,
    discount_pct INTEGER NOT NULL DEFAULT 100,
    is_enabled INTEGER NOT NULL DEFAULT 1,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS point_logs (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    change_amount INTEGER NOT NULL,
    balance_after INTEGER NOT NULL,
    action TEXT NOT NULL,
    ref_id TEXT NOT NULL DEFAULT '',
    remark TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_pl_user_created ON point_logs(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS actors (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE,
    english_name TEXT NOT NULL DEFAULT '',
    letter TEXT NOT NULL DEFAULT '',
    gender TEXT NOT NULL DEFAULT '',
    region TEXT NOT NULL DEFAULT '',
    profession TEXT NOT NULL DEFAULT '演员',
    avatar_url TEXT NOT NULL DEFAULT '',
    birthday TEXT NOT NULL DEFAULT '',
    biography TEXT NOT NULL DEFAULT '',
    tmdb_person_id INTEGER NOT NULL DEFAULT 0,
    hits INTEGER NOT NULL DEFAULT 0,
    favorites_count INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_actors_filter ON actors(region, profession, letter);
