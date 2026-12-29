-- OpenVOD CMS v1.2.0 MacCMS Parity & Webmaster Pro Schema (MySQL 8.0)

CREATE TABLE IF NOT EXISTS video_downloads (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    video_id BIGINT NOT NULL,
    provider VARCHAR(64) NOT NULL DEFAULT 'quark',
    title VARCHAR(160) NOT NULL,
    download_url TEXT NOT NULL,
    extract_code VARCHAR(32) NOT NULL DEFAULT '',
    file_size VARCHAR(32) NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_vd_video (video_id, sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS articles (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    slug VARCHAR(160) NOT NULL,
    title VARCHAR(255) NOT NULL,
    category VARCHAR(64) NOT NULL DEFAULT '影视资讯',
    cover_url VARCHAR(512) NOT NULL DEFAULT '',
    summary TEXT NOT NULL,
    content_html MEDIUMTEXT NOT NULL,
    author VARCHAR(64) NOT NULL DEFAULT '编辑部',
    related_video_id BIGINT NULL,
    hits BIGINT NOT NULL DEFAULT 0,
    status TINYINT NOT NULL DEFAULT 1,
    published_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_articles_slug (slug),
    KEY idx_articles_status_pub (status, published_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS video_reports (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    video_id BIGINT NOT NULL,
    episode_id BIGINT NOT NULL DEFAULT 0,
    video_title VARCHAR(255) NOT NULL DEFAULT '',
    source_code VARCHAR(64) NOT NULL DEFAULT '',
    reason VARCHAR(64) NOT NULL,
    detail TEXT NOT NULL,
    reporter_ip VARCHAR(64) NOT NULL DEFAULT '',
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    admin_note TEXT NOT NULL,
    resolved_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_vr_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS guestbooks (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NULL,
    author_name VARCHAR(64) NOT NULL DEFAULT '匿名影迷',
    category VARCHAR(32) NOT NULL DEFAULT 'request',
    content TEXT NOT NULL,
    admin_reply TEXT NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'open',
    ip_hash VARCHAR(64) NOT NULL DEFAULT '',
    replied_at TIMESTAMP NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_gb_status (status, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS friend_links (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    url VARCHAR(512) NOT NULL,
    logo_url VARCHAR(512) NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    is_enabled TINYINT(1) NOT NULL DEFAULT 1,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
