-- OpenVOD CMS v1.1.0 Migration (SQLite 3)

ALTER TABLE videos ADD COLUMN schedule_weekday INTEGER NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN tvod_price_cents INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN invite_code TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN invited_by INTEGER;

CREATE TABLE IF NOT EXISTS topics (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    slug        TEXT NOT NULL UNIQUE,
    title       TEXT NOT NULL,
    sub_title   TEXT NOT NULL DEFAULT '',
    cover_url   TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    is_visible  INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS topic_videos (
    topic_id   INTEGER NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    video_id   INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (topic_id, video_id)
);

CREATE TABLE IF NOT EXISTS search_keywords (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    keyword          TEXT NOT NULL UNIQUE,
    hit_count        INTEGER NOT NULL DEFAULT 1,
    last_results     INTEGER NOT NULL DEFAULT 0,
    last_searched_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS orders (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    order_no     TEXT NOT NULL UNIQUE,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_type TEXT NOT NULL,
    product_id   INTEGER NOT NULL DEFAULT 0,
    product_name TEXT NOT NULL,
    value        INTEGER NOT NULL DEFAULT 0,
    amount_cents INTEGER NOT NULL DEFAULT 0,
    currency     TEXT NOT NULL DEFAULT 'CNY',
    gateway      TEXT NOT NULL DEFAULT 'epay',
    trade_no     TEXT NOT NULL DEFAULT '',
    pay_url      TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending',
    paid_at      DATETIME,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS user_purchases (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id   INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    order_no   TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, video_id)
);

CREATE TABLE IF NOT EXISTS user_checkins (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    checkin_date   TEXT NOT NULL,
    streak_days    INTEGER NOT NULL DEFAULT 1,
    points_awarded INTEGER NOT NULL DEFAULT 10,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, checkin_date)
);

CREATE TABLE IF NOT EXISTS referrals (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    inviter_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_id      INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    invite_code     TEXT NOT NULL,
    reward_vip_days INTEGER NOT NULL DEFAULT 3,
    reward_points   INTEGER NOT NULL DEFAULT 50,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS link_health_checks (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    source_id   INTEGER NOT NULL,
    source_code TEXT NOT NULL DEFAULT '',
    episode_id  INTEGER NOT NULL,
    play_url    TEXT NOT NULL,
    http_status INTEGER NOT NULL DEFAULT 0,
    latency_ms  INTEGER NOT NULL DEFAULT 0,
    is_alive    INTEGER NOT NULL DEFAULT 0,
    error_msg   TEXT NOT NULL DEFAULT '',
    checked_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
