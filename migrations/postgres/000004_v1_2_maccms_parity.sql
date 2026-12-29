-- OpenVOD CMS v1.2.0 MacCMS Parity & Webmaster Pro Schema (PostgreSQL 16)

CREATE TABLE IF NOT EXISTS video_downloads (
    id BIGSERIAL PRIMARY KEY,
    video_id BIGINT NOT NULL REFERENCES videos(id) ON DELETE CASCADE,
    provider VARCHAR(64) NOT NULL DEFAULT 'quark',
    title VARCHAR(160) NOT NULL,
    download_url TEXT NOT NULL,
    extract_code VARCHAR(32) NOT NULL DEFAULT '',
    file_size VARCHAR(32) NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_vd_video ON video_downloads(video_id, sort_order);

CREATE TABLE IF NOT EXISTS articles (
    id BIGSERIAL PRIMARY KEY,
    slug VARCHAR(160) NOT NULL UNIQUE,
    title VARCHAR(255) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '影视资讯',
    cover_url VARCHAR(512) NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    content_html TEXT NOT NULL DEFAULT '',
    author VARCHAR(64) NOT NULL DEFAULT '编辑部',
    related_video_id BIGINT REFERENCES videos(id) ON DELETE SET NULL,
    hits BIGINT NOT NULL DEFAULT 0,
    status SMALLINT NOT NULL DEFAULT 1,
    published_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_articles_status_pub ON articles(status, published_at DESC);

CREATE TABLE IF NOT EXISTS video_reports (
    id BIGSERIAL PRIMARY KEY,
    video_id BIGINT NOT NULL,
    episode_id BIGINT NOT NULL DEFAULT 0,
    video_title VARCHAR(255) NOT NULL DEFAULT '',
    source_code VARCHAR(64) NOT NULL DEFAULT '',
    reason VARCHAR(64) NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    reporter_ip VARCHAR(64) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    admin_note TEXT NOT NULL DEFAULT '',
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_vr_status ON video_reports(status, created_at DESC);

CREATE TABLE IF NOT EXISTS guestbooks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT,
    author_name VARCHAR(64) NOT NULL DEFAULT '匿名影迷',
    category VARCHAR(32) NOT NULL DEFAULT 'request',
    content TEXT NOT NULL,
    admin_reply TEXT NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    ip_hash VARCHAR(64) NOT NULL DEFAULT '',
    replied_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_gb_status ON guestbooks(status, created_at DESC);

CREATE TABLE IF NOT EXISTS friend_links (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    url VARCHAR(512) NOT NULL,
    logo_url VARCHAR(512) NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
