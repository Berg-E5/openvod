-- OpenVOD CMS V1.0 GA Migration (PostgreSQL 16+)
-- Adds VIP redeem cards, ad slots, and admin audit logs.

CREATE TABLE IF NOT EXISTS redeem_cards (
    id         BIGSERIAL PRIMARY KEY,
    code       VARCHAR(64) NOT NULL UNIQUE,
    card_type  VARCHAR(32) NOT NULL DEFAULT 'vip_days', -- vip_days | points
    value      INT NOT NULL DEFAULT 30,
    batch_no   VARCHAR(64) NOT NULL DEFAULT '',
    used_by    BIGINT REFERENCES users(id) ON DELETE SET NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_redeem_cards_batch ON redeem_cards (batch_no);

CREATE TABLE IF NOT EXISTS ad_slots (
    slot_key   VARCHAR(64) PRIMARY KEY,
    name       VARCHAR(128) NOT NULL,
    html_code  TEXT NOT NULL DEFAULT '',
    is_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL DEFAULT 0,
    username   VARCHAR(64) NOT NULL DEFAULT '',
    action     VARCHAR(64) NOT NULL,
    target     VARCHAR(128) NOT NULL DEFAULT '',
    ip         VARCHAR(64) NOT NULL DEFAULT '',
    detail     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created ON audit_logs (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action  ON audit_logs (action, created_at DESC);
