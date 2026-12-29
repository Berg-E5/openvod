-- OpenVOD CMS Initial Schema (SQLite 3 - Single-Binary Quickstart Mode)
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS categories (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    parent_id       INTEGER NOT NULL DEFAULT 0,
    name            TEXT NOT NULL,
    slug            TEXT NOT NULL UNIQUE,
    icon            TEXT NOT NULL DEFAULT '',
    sort_order      INTEGER NOT NULL DEFAULT 0,
    is_visible      INTEGER NOT NULL DEFAULT 1,
    filter_schema   TEXT NOT NULL DEFAULT '{}',
    seo_title       TEXT NOT NULL DEFAULT '',
    seo_keywords    TEXT NOT NULL DEFAULT '',
    seo_description TEXT NOT NULL DEFAULT '',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_categories_parent_sort ON categories (parent_id, sort_order);

CREATE TABLE IF NOT EXISTS videos (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    category_id      INTEGER NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    slug             TEXT NOT NULL UNIQUE,
    title            TEXT NOT NULL,
    normalized_title TEXT NOT NULL,
    sub_title        TEXT NOT NULL DEFAULT '',
    aliases          TEXT NOT NULL DEFAULT '[]',
    poster_url       TEXT NOT NULL DEFAULT '',
    backdrop_url     TEXT NOT NULL DEFAULT '',
    synopsis         TEXT NOT NULL DEFAULT '',
    release_year     INTEGER NOT NULL DEFAULT 0,
    region           TEXT NOT NULL DEFAULT '',
    language         TEXT NOT NULL DEFAULT '',
    directors        TEXT NOT NULL DEFAULT '[]',
    actors           TEXT NOT NULL DEFAULT '[]',
    genres           TEXT NOT NULL DEFAULT '[]',
    remarks          TEXT NOT NULL DEFAULT '',
    is_completed     INTEGER NOT NULL DEFAULT 0,
    rating           REAL NOT NULL DEFAULT 0.0,
    rating_count     INTEGER NOT NULL DEFAULT 0,
    hits_total       INTEGER NOT NULL DEFAULT 0,
    hits_day         INTEGER NOT NULL DEFAULT 0,
    hits_week        INTEGER NOT NULL DEFAULT 0,
    hits_month       INTEGER NOT NULL DEFAULT 0,
    tmdb_id          TEXT NOT NULL DEFAULT '',
    douban_id        TEXT NOT NULL DEFAULT '',
    imdb_id          TEXT NOT NULL DEFAULT '',
    locked_fields    TEXT NOT NULL DEFAULT '[]',
    seo_title        TEXT NOT NULL DEFAULT '',
    seo_keywords     TEXT NOT NULL DEFAULT '',
    seo_description  TEXT NOT NULL DEFAULT '',
    status           INTEGER NOT NULL DEFAULT 1,
    is_featured      INTEGER NOT NULL DEFAULT 0,
    published_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at       DATETIME
);
CREATE INDEX IF NOT EXISTS idx_videos_filter_latest ON videos (status, category_id, release_year, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_videos_filter_hot    ON videos (status, category_id, region, hits_total DESC);
CREATE INDEX IF NOT EXISTS idx_videos_dedup         ON videos (normalized_title, release_year, category_id);

CREATE TABLE IF NOT EXISTS tags (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    tag_type    TEXT NOT NULL DEFAULT 'genre',
    video_count INTEGER NOT NULL DEFAULT 0,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS video_tags (
    tag_id   INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    video_id INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, video_id)
);

CREATE TABLE IF NOT EXISTS play_sources (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    code          TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    source_type   TEXT NOT NULL,
    parser_config TEXT NOT NULL DEFAULT '{}',
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_enabled    INTEGER NOT NULL DEFAULT 1,
    remarks       TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL UNIQUE,
    nickname      TEXT NOT NULL DEFAULT '',
    avatar_url    TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'member',
    vip_level     INTEGER NOT NULL DEFAULT 0,
    vip_expire_at DATETIME,
    points        INTEGER NOT NULL DEFAULT 0,
    totp_secret   TEXT NOT NULL DEFAULT '',
    totp_enabled  INTEGER NOT NULL DEFAULT 0,
    status        INTEGER NOT NULL DEFAULT 1,
    last_login_at DATETIME,
    last_login_ip TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS media_assets (
    id                            INTEGER PRIMARY KEY AUTOINCREMENT,
    title                         TEXT NOT NULL,
    file_hash                     TEXT NOT NULL UNIQUE,
    storage_driver                TEXT NOT NULL DEFAULT 'local',
    bucket                        TEXT NOT NULL DEFAULT '',
    source_key                    TEXT NOT NULL DEFAULT '',
    master_m3u8_key               TEXT NOT NULL DEFAULT '',
    poster_key                    TEXT NOT NULL DEFAULT '',
    sprite_vtt_key                TEXT NOT NULL DEFAULT '',
    sprite_img_key                TEXT NOT NULL DEFAULT '',
    renditions                    TEXT NOT NULL DEFAULT '[]',
    hls_key_id                    TEXT NOT NULL DEFAULT '',
    hls_key_cipher                TEXT NOT NULL DEFAULT '',
    video_codec                   TEXT NOT NULL DEFAULT '',
    audio_codec                   TEXT NOT NULL DEFAULT '',
    width                         INTEGER NOT NULL DEFAULT 0,
    height                        INTEGER NOT NULL DEFAULT 0,
    duration_sec                  INTEGER NOT NULL DEFAULT 0,
    file_size                     INTEGER NOT NULL DEFAULT 0,
    transcode_status              INTEGER NOT NULL DEFAULT 0,
    delete_source_after_transcode INTEGER NOT NULL DEFAULT 0,
    uploaded_by                   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at                    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS video_episodes (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id        INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    source_id       INTEGER NOT NULL REFERENCES play_sources(id) ON DELETE CASCADE,
    asset_id        INTEGER REFERENCES media_assets(id) ON DELETE SET NULL,
    episode_no      INTEGER NOT NULL DEFAULT 1,
    title           TEXT NOT NULL,
    play_url        TEXT NOT NULL DEFAULT '',
    subtitles       TEXT NOT NULL DEFAULT '[]',
    duration_sec    INTEGER NOT NULL DEFAULT 0,
    intro_end_sec   INTEGER NOT NULL DEFAULT 0,
    outro_start_sec INTEGER NOT NULL DEFAULT 0,
    is_vip          INTEGER NOT NULL DEFAULT 0,
    preview_sec     INTEGER NOT NULL DEFAULT 0,
    sort_order      INTEGER NOT NULL DEFAULT 0,
    raw_hash        TEXT NOT NULL DEFAULT '',
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (video_id, source_id, episode_no)
);
CREATE INDEX IF NOT EXISTS idx_video_episodes_lookup ON video_episodes (video_id, source_id, sort_order, episode_no);

CREATE TABLE IF NOT EXISTS transcode_jobs (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    asset_id        INTEGER NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
    preset          TEXT NOT NULL DEFAULT 'auto_remux',
    encrypt_hls     INTEGER NOT NULL DEFAULT 0,
    generate_sprite INTEGER NOT NULL DEFAULT 1,
    status          TEXT NOT NULL DEFAULT 'pending',
    progress_pct    INTEGER NOT NULL DEFAULT 0,
    worker_id       TEXT NOT NULL DEFAULT '',
    hw_accel        TEXT NOT NULL DEFAULT 'none',
    attempts        INTEGER NOT NULL DEFAULT 0,
    max_attempts    INTEGER NOT NULL DEFAULT 3,
    error_message   TEXT NOT NULL DEFAULT '',
    started_at      DATETIME,
    finished_at     DATETIME,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS collect_sources (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    name           TEXT NOT NULL,
    api_url        TEXT NOT NULL,
    protocol       TEXT NOT NULL DEFAULT 'maccms_json',
    plugin_id      TEXT NOT NULL DEFAULT '',
    auth_headers   TEXT NOT NULL DEFAULT '{}',
    proxy_url      TEXT NOT NULL DEFAULT '',
    rate_limit_qps INTEGER NOT NULL DEFAULT 5,
    sync_policy    TEXT NOT NULL DEFAULT '{}',
    cron_expr      TEXT NOT NULL DEFAULT '',
    is_enabled     INTEGER NOT NULL DEFAULT 1,
    last_synced_at DATETIME,
    last_cursor    TEXT NOT NULL DEFAULT '',
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS collect_mappings (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    collect_source_id INTEGER NOT NULL REFERENCES collect_sources(id) ON DELETE CASCADE,
    remote_type_id    TEXT NOT NULL,
    remote_type_name  TEXT NOT NULL DEFAULT '',
    local_category_id INTEGER NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    UNIQUE (collect_source_id, remote_type_id)
);

CREATE TABLE IF NOT EXISTS collect_logs (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    collect_source_id INTEGER NOT NULL REFERENCES collect_sources(id) ON DELETE CASCADE,
    trigger_type      TEXT NOT NULL DEFAULT 'manual',
    hours_window      INTEGER NOT NULL DEFAULT 24,
    status            TEXT NOT NULL DEFAULT 'running',
    current_page      INTEGER NOT NULL DEFAULT 0,
    total_pages       INTEGER NOT NULL DEFAULT 0,
    created_count     INTEGER NOT NULL DEFAULT 0,
    updated_count     INTEGER NOT NULL DEFAULT 0,
    skipped_count     INTEGER NOT NULL DEFAULT 0,
    failed_count      INTEGER NOT NULL DEFAULT 0,
    error_summary     TEXT NOT NULL DEFAULT '',
    started_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    finished_at       DATETIME
);

CREATE TABLE IF NOT EXISTS user_histories (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id     INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    episode_id   INTEGER NOT NULL REFERENCES video_episodes(id) ON DELETE CASCADE,
    progress_sec INTEGER NOT NULL DEFAULT 0,
    duration_sec INTEGER NOT NULL DEFAULT 0,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, video_id)
);

CREATE TABLE IF NOT EXISTS user_favorites (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    video_id   INTEGER NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_id, video_id)
);

CREATE TABLE IF NOT EXISTS danmaku (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    episode_id  INTEGER NOT NULL REFERENCES video_episodes(id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    time_offset REAL NOT NULL DEFAULT 0,
    color       TEXT NOT NULL DEFAULT '#FFFFFF',
    mode        INTEGER NOT NULL DEFAULT 0,
    content     TEXT NOT NULL,
    ip_hash     TEXT NOT NULL DEFAULT '',
    status      INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_danmaku_episode ON danmaku (episode_id, status, time_offset);

CREATE TABLE IF NOT EXISTS comments (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id    INTEGER REFERENCES videos(id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    parent_id   INTEGER NOT NULL DEFAULT 0,
    author_name TEXT NOT NULL DEFAULT '',
    content     TEXT NOT NULL,
    rating      INTEGER NOT NULL DEFAULT 0,
    likes_count INTEGER NOT NULL DEFAULT 0,
    ip_hash     TEXT NOT NULL DEFAULT '',
    status      INTEGER NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS themes (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    version         TEXT NOT NULL DEFAULT '1.0.0',
    engine          TEXT NOT NULL DEFAULT 'pongo2',
    author          TEXT NOT NULL DEFAULT '',
    manifest        TEXT NOT NULL DEFAULT '{}',
    settings_values TEXT NOT NULL DEFAULT '{}',
    is_active       INTEGER NOT NULL DEFAULT 0,
    installed_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS plugins (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    version       TEXT NOT NULL DEFAULT '1.0.0',
    runtime       TEXT NOT NULL DEFAULT 'goja_js',
    manifest      TEXT NOT NULL DEFAULT '{}',
    config_values TEXT NOT NULL DEFAULT '{}',
    is_enabled    INTEGER NOT NULL DEFAULT 0,
    installed_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS plugin_kv (
    plugin_id  TEXT NOT NULL REFERENCES plugins(id) ON DELETE CASCADE,
    k          TEXT NOT NULL,
    v          TEXT NOT NULL DEFAULT '{}',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (plugin_id, k)
);

CREATE TABLE IF NOT EXISTS system_settings (
    group_name TEXT NOT NULL,
    key_name   TEXT NOT NULL,
    value_json TEXT NOT NULL DEFAULT '{}',
    is_secret  INTEGER NOT NULL DEFAULT 0,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (group_name, key_name)
);
