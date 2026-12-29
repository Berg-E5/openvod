-- OpenVOD CMS V1.0 GA Migration (SQLite 3)

CREATE TABLE IF NOT EXISTS redeem_cards (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    code       TEXT NOT NULL UNIQUE,
    card_type  TEXT NOT NULL DEFAULT 'vip_days',
    value      INTEGER NOT NULL DEFAULT 30,
    batch_no   TEXT NOT NULL DEFAULT '',
    used_by    INTEGER,
    used_at    DATETIME,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_redeem_cards_batch ON redeem_cards (batch_no);

CREATE TABLE IF NOT EXISTS ad_slots (
    slot_key   TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    html_code  TEXT NOT NULL DEFAULT '',
    is_enabled INTEGER NOT NULL DEFAULT 0,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL DEFAULT 0,
    username   TEXT NOT NULL DEFAULT '',
    action     TEXT NOT NULL,
    target     TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs (created_at DESC);
