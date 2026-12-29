-- OpenVOD CMS v1.1.0 Migration (PostgreSQL 16+)
-- Adds topics, hot search keywords, online orders & TVOD, checkins, referrals, link health checks, and schedule/TVOD columns.

ALTER TABLE videos ADD COLUMN IF NOT EXISTS schedule_weekday SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN IF NOT EXISTS tvod_price_cents INT NOT NULL DEFAULT 0;
CREATE INDEX IF NOT EXISTS idx_videos_schedule ON videos (schedule_weekday) WHERE schedule_weekday > 0;

ALTER TABLE users ADD COLUMN IF NOT EXISTS invite_code VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS invited_by BIGINT;
CREATE INDEX IF NOT EXISTS idx_users_invite_code ON users (invite_code) WHERE invite_code <> '';

CREATE TABLE IF NOT EXISTS topics (
    id          BIGSERIAL PRIMARY KEY,
    slug        VARCHAR(128) NOT NULL UNIQUE,
    title       VARCHAR(160) NOT NULL,
    sub_title   VARCHAR(255) NOT NULL DEFAULT '',
    cover_url   VARCHAR(512) NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    sort_order  INT NOT NULL DEFAULT 0,
    is_visible  BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS topic_videos (
    topic_id   BIGINT NOT NULL REFERENCES topics(id) ON DELETE CASCADE,
    video_id   BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    sort_order INT NOT NULL DEFAULT 0,
    PRIMARY KEY (topic_id, video_id)
);

CREATE TABLE IF NOT EXISTS search_keywords (
    id               BIGSERIAL PRIMARY KEY,
    keyword          VARCHAR(128) NOT NULL UNIQUE,
    hit_count        BIGINT NOT NULL DEFAULT 1,
    last_results     BIGINT NOT NULL DEFAULT 0,
    last_searched_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_search_keywords_hot ON search_keywords (hit_count DESC);

CREATE TABLE IF NOT EXISTS orders (
    id           BIGSERIAL PRIMARY KEY,
    order_no     VARCHAR(64) NOT NULL UNIQUE,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_type VARCHAR(32) NOT NULL,
    product_id   BIGINT NOT NULL DEFAULT 0,
    product_name VARCHAR(160) NOT NULL,
    value        INT NOT NULL DEFAULT 0,
    amount_cents INT NOT NULL DEFAULT 0,
    currency     VARCHAR(16) NOT NULL DEFAULT 'CNY',
    gateway      VARCHAR(32) NOT NULL DEFAULT 'epay',
    trade_no     VARCHAR(128) NOT NULL DEFAULT '',
    pay_url      VARCHAR(512) NOT NULL DEFAULT '',
    status       VARCHAR(32) NOT NULL DEFAULT 'pending',
    paid_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_orders_user ON orders (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS user_purchases (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id   BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    order_no   VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, video_id)
);

CREATE TABLE IF NOT EXISTS user_checkins (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    checkin_date   VARCHAR(16) NOT NULL,
    streak_days    INT NOT NULL DEFAULT 1,
    points_awarded INT NOT NULL DEFAULT 10,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, checkin_date)
);

CREATE TABLE IF NOT EXISTS referrals (
    id              BIGSERIAL PRIMARY KEY,
    inviter_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    invitee_id      BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    invite_code     VARCHAR(32) NOT NULL,
    reward_vip_days INT NOT NULL DEFAULT 3,
    reward_points   INT NOT NULL DEFAULT 50,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS link_health_checks (
    id          BIGSERIAL PRIMARY KEY,
    source_id   BIGINT NOT NULL,
    source_code VARCHAR(64) NOT NULL DEFAULT '',
    episode_id  BIGINT NOT NULL,
    play_url    TEXT NOT NULL,
    http_status INT NOT NULL DEFAULT 0,
    latency_ms  INT NOT NULL DEFAULT 0,
    is_alive    BOOLEAN NOT NULL DEFAULT FALSE,
    error_msg   TEXT NOT NULL DEFAULT '',
    checked_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_lhc_source_checked ON link_health_checks (source_id, checked_at DESC);
