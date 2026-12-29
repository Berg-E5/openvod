-- OpenVOD CMS v1.1.0 Migration (MySQL 8.0+)
SET NAMES utf8mb4;

ALTER TABLE videos ADD COLUMN schedule_weekday TINYINT NOT NULL DEFAULT 0;
ALTER TABLE videos ADD COLUMN tvod_price_cents INT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN invite_code VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN invited_by BIGINT NULL;

CREATE TABLE IF NOT EXISTS topics (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    slug        VARCHAR(128) NOT NULL,
    title       VARCHAR(160) NOT NULL,
    sub_title   VARCHAR(255) NOT NULL DEFAULT '',
    cover_url   VARCHAR(512) NOT NULL DEFAULT '',
    description TEXT NOT NULL,
    sort_order  INT NOT NULL DEFAULT 0,
    is_visible  TINYINT(1) NOT NULL DEFAULT 1,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_topics_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS topic_videos (
    topic_id   BIGINT NOT NULL,
    video_id   BIGINT NOT NULL,
    sort_order INT NOT NULL DEFAULT 0,
    PRIMARY KEY (topic_id, video_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS search_keywords (
    id               BIGINT AUTO_INCREMENT PRIMARY KEY,
    keyword          VARCHAR(128) NOT NULL,
    hit_count        BIGINT NOT NULL DEFAULT 1,
    last_results     BIGINT NOT NULL DEFAULT 0,
    last_searched_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_sk_keyword (keyword),
    KEY idx_sk_hot (hit_count)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS orders (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    order_no     VARCHAR(64) NOT NULL,
    user_id      BIGINT NOT NULL,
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
    paid_at      DATETIME(3) NULL,
    created_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_orders_no (order_no),
    KEY idx_orders_user (user_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS user_purchases (
    id         BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT NOT NULL,
    video_id   BIGINT NOT NULL,
    order_no   VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_up_user_video (user_id, video_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS user_checkins (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id        BIGINT NOT NULL,
    checkin_date   VARCHAR(16) NOT NULL,
    streak_days    INT NOT NULL DEFAULT 1,
    points_awarded INT NOT NULL DEFAULT 10,
    created_at     DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_uc_user_day (user_id, checkin_date)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS referrals (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    inviter_id      BIGINT NOT NULL,
    invitee_id      BIGINT NOT NULL,
    invite_code     VARCHAR(32) NOT NULL,
    reward_vip_days INT NOT NULL DEFAULT 3,
    reward_points   INT NOT NULL DEFAULT 50,
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_ref_invitee (invitee_id),
    KEY idx_ref_inviter (inviter_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS link_health_checks (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    source_id   BIGINT NOT NULL,
    source_code VARCHAR(64) NOT NULL DEFAULT '',
    episode_id  BIGINT NOT NULL,
    play_url    TEXT NOT NULL,
    http_status INT NOT NULL DEFAULT 0,
    latency_ms  INT NOT NULL DEFAULT 0,
    is_alive    TINYINT(1) NOT NULL DEFAULT 0,
    error_msg   TEXT NOT NULL,
    checked_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_lhc_source (source_id, checked_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
