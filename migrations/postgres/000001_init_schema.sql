-- OpenVOD CMS Initial Schema (PostgreSQL 16+)
-- Recommended primary database dialect with native JSONB, GIN and trigram search support.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Categories
CREATE TABLE IF NOT EXISTS categories (
    id              BIGSERIAL PRIMARY KEY,
    parent_id       BIGINT NOT NULL DEFAULT 0,
    name            VARCHAR(64) NOT NULL,
    slug            VARCHAR(64) NOT NULL UNIQUE,
    icon            VARCHAR(128) NOT NULL DEFAULT '',
    sort_order      INT NOT NULL DEFAULT 0,
    is_visible      BOOLEAN NOT NULL DEFAULT TRUE,
    filter_schema   JSONB NOT NULL DEFAULT '{}'::jsonb,
    seo_title       VARCHAR(255) NOT NULL DEFAULT '',
    seo_keywords    VARCHAR(255) NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_categories_parent_sort ON categories (parent_id, sort_order);

-- 2. Videos
CREATE TABLE IF NOT EXISTS videos (
    id               BIGSERIAL PRIMARY KEY,
    category_id      BIGINT NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    slug             VARCHAR(160) NOT NULL UNIQUE,
    title            VARCHAR(255) NOT NULL,
    normalized_title VARCHAR(255) NOT NULL,
    sub_title        VARCHAR(255) NOT NULL DEFAULT '',
    aliases          JSONB NOT NULL DEFAULT '[]'::jsonb,
    poster_url       VARCHAR(512) NOT NULL DEFAULT '',
    backdrop_url     VARCHAR(512) NOT NULL DEFAULT '',
    synopsis         TEXT NOT NULL DEFAULT '',
    release_year     SMALLINT NOT NULL DEFAULT 0,
    region           VARCHAR(64) NOT NULL DEFAULT '',
    language         VARCHAR(64) NOT NULL DEFAULT '',
    directors        JSONB NOT NULL DEFAULT '[]'::jsonb,
    actors           JSONB NOT NULL DEFAULT '[]'::jsonb,
    genres           JSONB NOT NULL DEFAULT '[]'::jsonb,
    remarks          VARCHAR(128) NOT NULL DEFAULT '',
    is_completed     BOOLEAN NOT NULL DEFAULT FALSE,
    rating           NUMERIC(3,1) NOT NULL DEFAULT 0.0,
    rating_count     INT NOT NULL DEFAULT 0,
    hits_total       BIGINT NOT NULL DEFAULT 0,
    hits_day         BIGINT NOT NULL DEFAULT 0,
    hits_week        BIGINT NOT NULL DEFAULT 0,
    hits_month       BIGINT NOT NULL DEFAULT 0,
    tmdb_id          VARCHAR(32) NOT NULL DEFAULT '',
    douban_id        VARCHAR(32) NOT NULL DEFAULT '',
    imdb_id          VARCHAR(32) NOT NULL DEFAULT '',
    locked_fields    JSONB NOT NULL DEFAULT '[]'::jsonb,
    seo_title        VARCHAR(255) NOT NULL DEFAULT '',
    seo_keywords     VARCHAR(255) NOT NULL DEFAULT '',
    seo_description  TEXT NOT NULL DEFAULT '',
    status           SMALLINT NOT NULL DEFAULT 1, -- 0:draft 1:published 2:offline 3:pending_review
    is_featured      BOOLEAN NOT NULL DEFAULT FALSE,
    published_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at       TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_videos_filter_latest ON videos (status, category_id, release_year, updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_videos_filter_hot    ON videos (status, category_id, region, hits_total DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_videos_dedup         ON videos (normalized_title, release_year, category_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_videos_tmdb          ON videos (tmdb_id) WHERE tmdb_id <> '';
CREATE INDEX IF NOT EXISTS idx_videos_douban        ON videos (douban_id) WHERE douban_id <> '';
CREATE INDEX IF NOT EXISTS idx_videos_genres_gin    ON videos USING GIN (genres);
CREATE INDEX IF NOT EXISTS idx_videos_title_trgm    ON videos USING GIN (title gin_trgm_ops);
CREATE INDEX IF NOT EXISTS idx_videos_norm_trgm     ON videos USING GIN (normalized_title gin_trgm_ops);

-- 3. Tags & VideoTags
CREATE TABLE IF NOT EXISTS tags (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(64) NOT NULL,
    slug        VARCHAR(64) NOT NULL UNIQUE,
    tag_type    VARCHAR(32) NOT NULL DEFAULT 'genre', -- genre / topic / custom
    video_count INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS video_tags (
    tag_id   BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    video_id BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, video_id)
);

CREATE INDEX IF NOT EXISTS idx_video_tags_video ON video_tags (video_id);

-- 4. Play Sources (Unified lines for hosted HLS & external collectors)
CREATE TABLE IF NOT EXISTS play_sources (
    id            BIGSERIAL PRIMARY KEY,
    code          VARCHAR(64) NOT NULL UNIQUE,
    name          VARCHAR(64) NOT NULL,
    source_type   VARCHAR(32) NOT NULL, -- hosted_hls / external_m3u8 / parser_json / parser_iframe
    parser_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    sort_order    INT NOT NULL DEFAULT 0,
    is_enabled    BOOLEAN NOT NULL DEFAULT TRUE,
    remarks       VARCHAR(255) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Users (Created before media_assets for uploaded_by reference)
CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      VARCHAR(64) NOT NULL UNIQUE,
    email         VARCHAR(128) NOT NULL UNIQUE,
    nickname      VARCHAR(64) NOT NULL DEFAULT '',
    avatar_url    VARCHAR(512) NOT NULL DEFAULT '',
    password_hash VARCHAR(255) NOT NULL,
    role          VARCHAR(32) NOT NULL DEFAULT 'member', -- super_admin / editor / member
    vip_level     SMALLINT NOT NULL DEFAULT 0,
    vip_expire_at TIMESTAMPTZ,
    points        INT NOT NULL DEFAULT 0,
    totp_secret   VARCHAR(255) NOT NULL DEFAULT '',
    totp_enabled  BOOLEAN NOT NULL DEFAULT FALSE,
    status        SMALLINT NOT NULL DEFAULT 1, -- 1:active 0:banned
    last_login_at TIMESTAMPTZ,
    last_login_ip VARCHAR(64) NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Media Assets (Self-hosted videos & FFmpeg HLS outputs)
CREATE TABLE IF NOT EXISTS media_assets (
    id                            BIGSERIAL PRIMARY KEY,
    title                         VARCHAR(255) NOT NULL,
    file_hash                     VARCHAR(64) NOT NULL UNIQUE,
    storage_driver                VARCHAR(32) NOT NULL DEFAULT 'local', -- local / s3 / r2 / oss
    bucket                        VARCHAR(128) NOT NULL DEFAULT '',
    source_key                    VARCHAR(512) NOT NULL DEFAULT '',
    master_m3u8_key               VARCHAR(512) NOT NULL DEFAULT '',
    poster_key                    VARCHAR(512) NOT NULL DEFAULT '',
    sprite_vtt_key                VARCHAR(512) NOT NULL DEFAULT '',
    sprite_img_key                VARCHAR(512) NOT NULL DEFAULT '',
    renditions                    JSONB NOT NULL DEFAULT '[]'::jsonb,
    hls_key_id                    VARCHAR(64) NOT NULL DEFAULT '',
    hls_key_cipher                VARCHAR(255) NOT NULL DEFAULT '',
    video_codec                   VARCHAR(32) NOT NULL DEFAULT '',
    audio_codec                   VARCHAR(32) NOT NULL DEFAULT '',
    width                         INT NOT NULL DEFAULT 0,
    height                        INT NOT NULL DEFAULT 0,
    duration_sec                  INT NOT NULL DEFAULT 0,
    file_size                     BIGINT NOT NULL DEFAULT 0,
    transcode_status              SMALLINT NOT NULL DEFAULT 0, -- 0:uploading 1:queued 2:processing 3:ready 4:failed
    delete_source_after_transcode BOOLEAN NOT NULL DEFAULT FALSE,
    uploaded_by                   BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_media_assets_status ON media_assets (transcode_status, created_at DESC);

-- 7. Video Episodes (Normalized episode storage)
CREATE TABLE IF NOT EXISTS video_episodes (
    id              BIGSERIAL PRIMARY KEY,
    video_id        BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    source_id       BIGINT NOT NULL REFERENCES play_sources(id) ON DELETE CASCADE,
    asset_id        BIGINT REFERENCES media_assets(id) ON DELETE SET NULL,
    episode_no      INT NOT NULL DEFAULT 1,
    title           VARCHAR(128) NOT NULL,
    play_url        TEXT NOT NULL DEFAULT '',
    subtitles       JSONB NOT NULL DEFAULT '[]'::jsonb,
    duration_sec    INT NOT NULL DEFAULT 0,
    intro_end_sec   INT NOT NULL DEFAULT 0,
    outro_start_sec INT NOT NULL DEFAULT 0,
    is_vip          BOOLEAN NOT NULL DEFAULT FALSE,
    preview_sec     INT NOT NULL DEFAULT 0,
    sort_order      INT NOT NULL DEFAULT 0,
    raw_hash        VARCHAR(64) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (video_id, source_id, episode_no)
);

CREATE INDEX IF NOT EXISTS idx_video_episodes_lookup ON video_episodes (video_id, source_id, sort_order, episode_no);

-- 8. Transcode Jobs
CREATE TABLE IF NOT EXISTS transcode_jobs (
    id              BIGSERIAL PRIMARY KEY,
    asset_id        BIGINT NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
    preset          VARCHAR(64) NOT NULL DEFAULT 'auto_remux',
    encrypt_hls     BOOLEAN NOT NULL DEFAULT FALSE,
    generate_sprite BOOLEAN NOT NULL DEFAULT TRUE,
    status          VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending / running / completed / failed / cancelled
    progress_pct    SMALLINT NOT NULL DEFAULT 0,
    worker_id       VARCHAR(128) NOT NULL DEFAULT '',
    hw_accel        VARCHAR(32) NOT NULL DEFAULT 'none',
    attempts        SMALLINT NOT NULL DEFAULT 0,
    max_attempts    SMALLINT NOT NULL DEFAULT 3,
    error_message   TEXT NOT NULL DEFAULT '',
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transcode_jobs_status ON transcode_jobs (status, created_at ASC);

-- 9. Collector Sources, Mappings, Logs
CREATE TABLE IF NOT EXISTS collect_sources (
    id             BIGSERIAL PRIMARY KEY,
    name           VARCHAR(128) NOT NULL,
    api_url        VARCHAR(512) NOT NULL,
    protocol       VARCHAR(32) NOT NULL DEFAULT 'maccms_json', -- maccms_json / maccms_xml / plugin
    plugin_id      VARCHAR(64) NOT NULL DEFAULT '',
    auth_headers   JSONB NOT NULL DEFAULT '{}'::jsonb,
    proxy_url      VARCHAR(255) NOT NULL DEFAULT '',
    rate_limit_qps INT NOT NULL DEFAULT 5,
    sync_policy    JSONB NOT NULL DEFAULT '{}'::jsonb,
    cron_expr      VARCHAR(64) NOT NULL DEFAULT '',
    is_enabled     BOOLEAN NOT NULL DEFAULT TRUE,
    last_synced_at TIMESTAMPTZ,
    last_cursor    VARCHAR(128) NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS collect_mappings (
    id                BIGSERIAL PRIMARY KEY,
    collect_source_id BIGINT NOT NULL REFERENCES collect_sources(id) ON DELETE CASCADE,
    remote_type_id    VARCHAR(64) NOT NULL,
    remote_type_name  VARCHAR(128) NOT NULL DEFAULT '',
    local_category_id BIGINT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    UNIQUE (collect_source_id, remote_type_id)
);

CREATE TABLE IF NOT EXISTS collect_logs (
    id                BIGSERIAL PRIMARY KEY,
    collect_source_id BIGINT NOT NULL REFERENCES collect_sources(id) ON DELETE CASCADE,
    trigger_type      VARCHAR(32) NOT NULL DEFAULT 'manual', -- manual / cron
    hours_window      INT NOT NULL DEFAULT 24,
    status            VARCHAR(32) NOT NULL DEFAULT 'running', -- running / completed / failed / cancelled
    current_page      INT NOT NULL DEFAULT 0,
    total_pages       INT NOT NULL DEFAULT 0,
    created_count     INT NOT NULL DEFAULT 0,
    updated_count     INT NOT NULL DEFAULT 0,
    skipped_count     INT NOT NULL DEFAULT 0,
    failed_count      INT NOT NULL DEFAULT 0,
    error_summary     TEXT NOT NULL DEFAULT '',
    started_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_collect_logs_source ON collect_logs (collect_source_id, started_at DESC);

-- 10. User Histories, Favorites, Danmaku, Comments
CREATE TABLE IF NOT EXISTS user_histories (
    id           BIGSERIAL PRIMARY KEY,
    user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id     BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    episode_id   BIGINT NOT NULL REFERENCES video_episodes(id) ON DELETE CASCADE,
    progress_sec INT NOT NULL DEFAULT 0,
    duration_sec INT NOT NULL DEFAULT 0,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, video_id)
);

CREATE INDEX IF NOT EXISTS idx_user_histories_recent ON user_histories (user_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS user_favorites (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id   BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, video_id)
);

CREATE TABLE IF NOT EXISTS danmaku (
    id          BIGSERIAL PRIMARY KEY,
    episode_id  BIGINT NOT NULL REFERENCES video_episodes(id) ON DELETE CASCADE,
    user_id     BIGINT REFERENCES users(id) ON DELETE SET NULL,
    time_offset NUMERIC(10,3) NOT NULL DEFAULT 0,
    color       VARCHAR(16) NOT NULL DEFAULT '#FFFFFF',
    mode        SMALLINT NOT NULL DEFAULT 0, -- 0:scroll 1:top 2:bottom
    content     VARCHAR(255) NOT NULL,
    ip_hash     VARCHAR(64) NOT NULL DEFAULT '',
    status      SMALLINT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_danmaku_episode ON danmaku (episode_id, status, time_offset);

CREATE TABLE IF NOT EXISTS comments (
    id          BIGSERIAL PRIMARY KEY,
    video_id    BIGINT REFERENCES videos(id) ON DELETE CASCADE,
    user_id     BIGINT REFERENCES users(id) ON DELETE SET NULL,
    parent_id   BIGINT NOT NULL DEFAULT 0,
    author_name VARCHAR(64) NOT NULL DEFAULT '',
    content     TEXT NOT NULL,
    rating      SMALLINT NOT NULL DEFAULT 0,
    likes_count INT NOT NULL DEFAULT 0,
    ip_hash     VARCHAR(64) NOT NULL DEFAULT '',
    status      SMALLINT NOT NULL DEFAULT 1, -- 0:pending 1:approved 2:hidden
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_comments_video ON comments (video_id, status, created_at DESC);

-- 11. Themes, Plugins, Plugin KV, System Settings
CREATE TABLE IF NOT EXISTS themes (
    id              VARCHAR(64) PRIMARY KEY,
    name            VARCHAR(128) NOT NULL,
    version         VARCHAR(32) NOT NULL DEFAULT '1.0.0',
    engine          VARCHAR(32) NOT NULL DEFAULT 'pongo2', -- pongo2 / nextjs_headless
    author          VARCHAR(64) NOT NULL DEFAULT '',
    manifest        JSONB NOT NULL DEFAULT '{}'::jsonb,
    settings_values JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active       BOOLEAN NOT NULL DEFAULT FALSE,
    installed_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS plugins (
    id            VARCHAR(64) PRIMARY KEY,
    name          VARCHAR(128) NOT NULL,
    version       VARCHAR(32) NOT NULL DEFAULT '1.0.0',
    runtime       VARCHAR(32) NOT NULL DEFAULT 'goja_js', -- goja_js / webhook
    manifest      JSONB NOT NULL DEFAULT '{}'::jsonb,
    config_values JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_enabled    BOOLEAN NOT NULL DEFAULT FALSE,
    installed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS plugin_kv (
    plugin_id  VARCHAR(64) NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
    k          VARCHAR(128) NOT NULL,
    v          JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (plugin_id, k)
);

CREATE TABLE IF NOT EXISTS system_settings (
    group_name VARCHAR(64) NOT NULL,
    key_name   VARCHAR(64) NOT NULL,
    value_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_secret  BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_name, key_name)
);
