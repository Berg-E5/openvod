-- OpenVOD CMS Initial Schema (MySQL 8.0+)
-- InnoDB + utf8mb4_0900_ai_ci with FULLTEXT ngram index for CJK search.

SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS categories (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    parent_id       BIGINT NOT NULL DEFAULT 0,
    name            VARCHAR(64) NOT NULL,
    slug            VARCHAR(64) NOT NULL,
    icon            VARCHAR(128) NOT NULL DEFAULT '',
    sort_order      INT NOT NULL DEFAULT 0,
    is_visible      TINYINT(1) NOT NULL DEFAULT 1,
    filter_schema   JSON NOT NULL,
    seo_title       VARCHAR(255) NOT NULL DEFAULT '',
    seo_keywords    VARCHAR(255) NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL,
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_categories_slug (slug),
    KEY idx_categories_parent_sort (parent_id, sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS videos (
    id               BIGINT AUTO_INCREMENT PRIMARY KEY,
    category_id      BIGINT NOT NULL,
    slug             VARCHAR(160) NOT NULL,
    title            VARCHAR(255) NOT NULL,
    normalized_title VARCHAR(255) NOT NULL,
    sub_title        VARCHAR(255) NOT NULL DEFAULT '',
    aliases          JSON NOT NULL,
    poster_url       VARCHAR(512) NOT NULL DEFAULT '',
    backdrop_url     VARCHAR(512) NOT NULL DEFAULT '',
    synopsis         TEXT NOT NULL,
    release_year     SMALLINT NOT NULL DEFAULT 0,
    region           VARCHAR(64) NOT NULL DEFAULT '',
    language         VARCHAR(64) NOT NULL DEFAULT '',
    directors        JSON NOT NULL,
    actors           JSON NOT NULL,
    genres           JSON NOT NULL,
    remarks          VARCHAR(128) NOT NULL DEFAULT '',
    is_completed     TINYINT(1) NOT NULL DEFAULT 0,
    rating           DECIMAL(3,1) NOT NULL DEFAULT 0.0,
    rating_count     INT NOT NULL DEFAULT 0,
    hits_total       BIGINT NOT NULL DEFAULT 0,
    hits_day         BIGINT NOT NULL DEFAULT 0,
    hits_week        BIGINT NOT NULL DEFAULT 0,
    hits_month       BIGINT NOT NULL DEFAULT 0,
    tmdb_id          VARCHAR(32) NOT NULL DEFAULT '',
    douban_id        VARCHAR(32) NOT NULL DEFAULT '',
    imdb_id          VARCHAR(32) NOT NULL DEFAULT '',
    locked_fields    JSON NOT NULL,
    seo_title        VARCHAR(255) NOT NULL DEFAULT '',
    seo_keywords     VARCHAR(255) NOT NULL DEFAULT '',
    seo_description  TEXT NOT NULL,
    status           TINYINT NOT NULL DEFAULT 1,
    is_featured      TINYINT(1) NOT NULL DEFAULT 0,
    published_at     DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    created_at       DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    deleted_at       DATETIME(3) NULL,
    UNIQUE KEY uk_videos_slug (slug),
    KEY idx_videos_filter_latest (deleted_at, status, category_id, release_year, updated_at),
    KEY idx_videos_filter_hot (deleted_at, status, category_id, region, hits_total),
    KEY idx_videos_dedup (normalized_title, release_year, category_id),
    KEY idx_videos_tmdb (tmdb_id),
    KEY idx_videos_douban (douban_id),
    FULLTEXT KEY ft_videos_title (title, sub_title) WITH PARSER ngram,
    CONSTRAINT fk_videos_category FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS tags (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64) NOT NULL,
    slug        VARCHAR(64) NOT NULL,
    tag_type    VARCHAR(32) NOT NULL DEFAULT 'genre',
    video_count INT NOT NULL DEFAULT 0,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_tags_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS video_tags (
    tag_id   BIGINT NOT NULL,
    video_id BIGINT NOT NULL,
    PRIMARY KEY (tag_id, video_id),
    KEY idx_video_tags_video (video_id),
    CONSTRAINT fk_vt_tag FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE,
    CONSTRAINT fk_vt_video FOREIGN KEY (video_id) REFERENCES videos(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS play_sources (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    code          VARCHAR(64) NOT NULL,
    name          VARCHAR(64) NOT NULL,
    source_type   VARCHAR(32) NOT NULL,
    parser_config JSON NOT NULL,
    sort_order    INT NOT NULL DEFAULT 0,
    is_enabled    TINYINT(1) NOT NULL DEFAULT 1,
    remarks       VARCHAR(255) NOT NULL DEFAULT '',
    created_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_play_sources_code (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS users (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    username      VARCHAR(64) NOT NULL,
    email         VARCHAR(128) NOT NULL,
    nickname      VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url    VARCHAR(512) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(32) NOT NULL DEFAULT 'member',
    vip_level     TINYINT NOT NULL DEFAULT 0,
    vip_expire_at DATETIME(3) NULL,
    points        INT NOT NULL DEFAULT 0,
    totp_secret   VARCHAR(255) NOT NULL DEFAULT '',
    totp_enabled  TINYINT(1) NOT NULL DEFAULT 0,
    status        TINYINT NOT NULL DEFAULT 1,
    last_login_at DATETIME(3) NULL,
    last_login_ip VARCHAR(64) NOT NULL DEFAULT '',
    created_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_users_username (username),
    UNIQUE KEY uk_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS media_assets (
    id                            BIGINT AUTO_INCREMENT PRIMARY KEY,
    title                         VARCHAR(255) NOT NULL,
    file_hash                     VARCHAR(64) NOT NULL,
    storage_driver                VARCHAR(32) NOT NULL DEFAULT 'local',
    bucket                        VARCHAR(128) NOT NULL DEFAULT '',
    source_key                    VARCHAR(512) NOT NULL DEFAULT '',
    master_m3u8_key               VARCHAR(512) NOT NULL DEFAULT '',
    poster_key                    VARCHAR(512) NOT NULL DEFAULT '',
    sprite_vtt_key                VARCHAR(512) NOT NULL DEFAULT '',
    sprite_img_key                VARCHAR(512) NOT NULL DEFAULT '',
    renditions                    JSON NOT NULL,
    hls_key_id                    VARCHAR(64) NOT NULL DEFAULT '',
    hls_key_cipher                VARCHAR(255) NOT NULL DEFAULT '',
    video_codec                   VARCHAR(32) NOT NULL DEFAULT '',
    audio_codec                   VARCHAR(32) NOT NULL DEFAULT '',
    width                         INT NOT NULL DEFAULT 0,
    height                        INT NOT NULL DEFAULT 0,
    duration_sec                  INT NOT NULL DEFAULT 0,
    file_size                     BIGINT NOT NULL DEFAULT 0,
    transcode_status              TINYINT NOT NULL DEFAULT 0,
    delete_source_after_transcode TINYINT(1) NOT NULL DEFAULT 0,
    uploaded_by                   BIGINT NULL,
    created_at                    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at                    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_media_assets_hash (file_hash),
    KEY idx_media_assets_status (transcode_status, created_at),
    CONSTRAINT fk_media_uploader FOREIGN KEY (uploaded_by) REFERENCES users(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS video_episodes (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    video_id        BIGINT NOT NULL,
    source_id       BIGINT NOT NULL,
    asset_id        BIGINT NULL,
    episode_no      INT NOT NULL DEFAULT 1,
    title           VARCHAR(128) NOT NULL,
    play_url        TEXT NOT NULL,
    subtitles       JSON NOT NULL,
    duration_sec    INT NOT NULL DEFAULT 0,
    intro_end_sec   INT NOT NULL DEFAULT 0,
    outro_start_sec INT NOT NULL DEFAULT 0,
    is_vip          TINYINT(1) NOT NULL DEFAULT 0,
    preview_sec     INT NOT NULL DEFAULT 0,
    sort_order      INT NOT NULL DEFAULT 0,
    raw_hash        VARCHAR(64) NOT NULL DEFAULT '',
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_episodes_video_source_no (video_id, source_id, episode_no),
    KEY idx_video_episodes_lookup (video_id, source_id, sort_order, episode_no),
    CONSTRAINT fk_ep_video FOREIGN KEY (video_id) REFERENCES videos(id) ON DELETE CASCADE,
    CONSTRAINT fk_ep_source FOREIGN KEY (source_id) REFERENCES play_sources(id) ON DELETE CASCADE,
    CONSTRAINT fk_ep_asset FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS transcode_jobs (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    asset_id        BIGINT NOT NULL,
    preset          VARCHAR(64) NOT NULL DEFAULT 'auto_remux',
    encrypt_hls     TINYINT(1) NOT NULL DEFAULT 0,
    generate_sprite TINYINT(1) NOT NULL DEFAULT 1,
    status          VARCHAR(32) NOT NULL DEFAULT 'pending',
    progress_pct    TINYINT NOT NULL DEFAULT 0,
    worker_id       VARCHAR(128) NOT NULL DEFAULT '',
    hw_accel        VARCHAR(32) NOT NULL DEFAULT 'none',
    attempts        TINYINT NOT NULL DEFAULT 0,
    max_attempts    TINYINT NOT NULL DEFAULT 3,
    error_message   TEXT NOT NULL,
    started_at      DATETIME(3) NULL,
    finished_at     DATETIME(3) NULL,
    created_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    KEY idx_transcode_jobs_status (status, created_at),
    CONSTRAINT fk_tj_asset FOREIGN KEY (asset_id) REFERENCES media_assets(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS collect_sources (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    api_url        VARCHAR(512) NOT NULL,
    protocol       VARCHAR(32) NOT NULL DEFAULT 'maccms_json',
    plugin_id      VARCHAR(64) NOT NULL DEFAULT '',
    auth_headers   JSON NOT NULL,
    proxy_url      VARCHAR(255) NOT NULL DEFAULT '',
    rate_limit_qps INT NOT NULL DEFAULT 5,
    sync_policy    JSON NOT NULL,
    cron_expr      VARCHAR(64) NOT NULL DEFAULT '',
    is_enabled     TINYINT(1) NOT NULL DEFAULT 1,
    last_synced_at DATETIME(3) NULL,
    last_cursor    VARCHAR(128) NOT NULL DEFAULT '',
    created_at     DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at     DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS collect_mappings (
    id                BIGINT AUTO_INCREMENT PRIMARY KEY,
    collect_source_id BIGINT NOT NULL,
    remote_type_id    VARCHAR(64) NOT NULL,
    remote_type_name  VARCHAR(128) NOT NULL DEFAULT '',
    local_category_id BIGINT NOT NULL,
    UNIQUE KEY uk_collect_mapping (collect_source_id, remote_type_id),
    CONSTRAINT fk_cm_source FOREIGN KEY (collect_source_id) REFERENCES collect_sources(id) ON DELETE CASCADE,
    CONSTRAINT fk_cm_category FOREIGN KEY (local_category_id) REFERENCES categories(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS collect_logs (
    id                BIGINT AUTO_INCREMENT PRIMARY KEY,
    collect_source_id BIGINT NOT NULL,
    trigger_type      VARCHAR(32) NOT NULL DEFAULT 'manual',
    hours_window      INT NOT NULL DEFAULT 24,
    status            VARCHAR(32) NOT NULL DEFAULT 'running',
    current_page      INT NOT NULL DEFAULT 0,
    total_pages       INT NOT NULL DEFAULT 0,
    created_count     INT NOT NULL DEFAULT 0,
    updated_count     INT NOT NULL DEFAULT 0,
    skipped_count     INT NOT NULL DEFAULT 0,
    failed_count      INT NOT NULL DEFAULT 0,
    error_summary     TEXT NOT NULL,
    started_at        DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    finished_at       DATETIME(3) NULL,
    KEY idx_collect_logs_source (collect_source_id, started_at),
    CONSTRAINT fk_cl_source FOREIGN KEY (collect_source_id) REFERENCES collect_sources(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS user_histories (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id      BIGINT NOT NULL,
    video_id     BIGINT NOT NULL,
    episode_id   BIGINT NOT NULL,
    progress_sec INT NOT NULL DEFAULT 0,
    duration_sec INT NOT NULL DEFAULT 0,
    updated_at   DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_user_histories (user_id, video_id),
    KEY idx_user_histories_recent (user_id, updated_at),
    CONSTRAINT fk_uh_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_uh_video FOREIGN KEY (video_id) REFERENCES videos(id) ON DELETE CASCADE,
    CONSTRAINT fk_uh_ep FOREIGN KEY (episode_id) REFERENCES video_episodes(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS user_favorites (
    id         BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT NOT NULL,
    video_id   BIGINT NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_user_favorites (user_id, video_id),
    CONSTRAINT fk_uf_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_uf_video FOREIGN KEY (video_id) REFERENCES videos(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS danmaku (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    episode_id  BIGINT NOT NULL,
    user_id     BIGINT NULL,
    time_offset DECIMAL(10,3) NOT NULL DEFAULT 0,
    color       VARCHAR(16) NOT NULL DEFAULT '#FFFFFF',
    mode        TINYINT NOT NULL DEFAULT 0,
    content     VARCHAR(255) NOT NULL,
    ip_hash     VARCHAR(64) NOT NULL DEFAULT '',
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_danmaku_episode (episode_id, status, time_offset),
    CONSTRAINT fk_dm_ep FOREIGN KEY (episode_id) REFERENCES video_episodes(id) ON DELETE CASCADE,
    CONSTRAINT fk_dm_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS comments (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    video_id    BIGINT NULL,
    user_id     BIGINT NULL,
    parent_id   BIGINT NOT NULL DEFAULT 0,
    author_name VARCHAR(64) NOT NULL DEFAULT '',
    content     TEXT NOT NULL,
    rating      TINYINT NOT NULL DEFAULT 0,
    likes_count INT NOT NULL DEFAULT 0,
    ip_hash     VARCHAR(64) NOT NULL DEFAULT '',
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_comments_video (video_id, status, created_at),
    CONSTRAINT fk_cmt_video FOREIGN KEY (video_id) REFERENCES videos(id) ON DELETE CASCADE,
    CONSTRAINT fk_cmt_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS themes (
    id              VARCHAR(64) PRIMARY KEY,
    name            VARCHAR(128) NOT NULL,
    version         VARCHAR(32) NOT NULL DEFAULT '1.0.0',
    engine          VARCHAR(32) NOT NULL DEFAULT 'pongo2',
    author          VARCHAR(64) NOT NULL DEFAULT '',
    manifest        JSON NOT NULL,
    settings_values JSON NOT NULL,
    is_active       TINYINT(1) NOT NULL DEFAULT 0,
    installed_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at      DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS plugins (
    id            VARCHAR(64) PRIMARY KEY,
    name          VARCHAR(128) NOT NULL,
    version       VARCHAR(32) NOT NULL DEFAULT '1.0.0',
    runtime       VARCHAR(32) NOT NULL DEFAULT 'goja_js',
    manifest      JSON NOT NULL,
    config_values JSON NOT NULL,
    is_enabled    TINYINT(1) NOT NULL DEFAULT 0,
    installed_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS plugin_kv (
    plugin_id  VARCHAR(64) NOT NULL,
    k          VARCHAR(128) NOT NULL,
    v          JSON NOT NULL,
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (plugin_id, k),
    CONSTRAINT fk_pkv_plugin FOREIGN KEY (plugin_id) REFERENCES plugins(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS system_settings (
    group_name VARCHAR(64) NOT NULL,
    key_name   VARCHAR(64) NOT NULL,
    value_json JSON NOT NULL,
    is_secret  TINYINT(1) NOT NULL DEFAULT 0,
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (group_name, key_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
