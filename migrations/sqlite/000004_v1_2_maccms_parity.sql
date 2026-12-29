-- OpenVOD CMS v1.2.0 MacCMS Parity & Webmaster Pro Schema (SQLite 3)

CREATE TABLE IF NOT EXISTS video_downloads (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id INTEGER NOT NULL,
    provider TEXT NOT NULL DEFAULT 'quark',
    title TEXT NOT NULL,
    download_url TEXT NOT NULL,
    extract_code TEXT NOT NULL DEFAULT '',
    file_size TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_vd_video ON video_downloads(video_id, sort_order);

CREATE TABLE IF NOT EXISTS articles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    slug TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    category TEXT NOT NULL DEFAULT '影视资讯',
    cover_url TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    content_html TEXT NOT NULL DEFAULT '',
    author TEXT NOT NULL DEFAULT '编辑部',
    related_video_id INTEGER,
    hits INTEGER NOT NULL DEFAULT 0,
    status INTEGER NOT NULL DEFAULT 1,
    published_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_articles_status_pub ON articles(status, published_at DESC);

CREATE TABLE IF NOT EXISTS video_reports (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    video_id INTEGER NOT NULL,
    episode_id INTEGER NOT NULL DEFAULT 0,
    video_title TEXT NOT NULL DEFAULT '',
    source_code TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    reporter_ip TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'open',
    admin_note TEXT NOT NULL DEFAULT '',
    resolved_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_vr_status ON video_reports(status, created_at DESC);

CREATE TABLE IF NOT EXISTS guestbooks (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER,
    author_name TEXT NOT NULL DEFAULT '匿名影迷',
    category TEXT NOT NULL DEFAULT 'request',
    content TEXT NOT NULL,
    admin_reply TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'open',
    ip_hash TEXT NOT NULL DEFAULT '',
    replied_at DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_gb_status ON guestbooks(status, created_at DESC);

CREATE TABLE IF NOT EXISTS friend_links (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    logo_url TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_enabled INTEGER NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
