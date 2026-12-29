-- OpenVOD CMS V1.0 GA Migration (MySQL 8.0+)
SET NAMES utf8mb4;

CREATE TABLE IF NOT EXISTS redeem_cards (
    id         BIGINT AUTO_INCREMENT PRIMARY KEY,
    code       VARCHAR(64) NOT NULL,
    card_type  VARCHAR(32) NOT NULL DEFAULT 'vip_days',
    value      INT NOT NULL DEFAULT 30,
    batch_no   VARCHAR(64) NOT NULL DEFAULT '',
    used_by    BIGINT NULL,
    used_at    DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    UNIQUE KEY uk_redeem_cards_code (code),
    KEY idx_redeem_cards_batch (batch_no)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS ad_slots (
    slot_key   VARCHAR(64) PRIMARY KEY,
    name       VARCHAR(128) NOT NULL,
    html_code  TEXT NOT NULL,
    is_enabled TINYINT(1) NOT NULL DEFAULT 0,
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS audit_logs (
    id         BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT NOT NULL DEFAULT 0,
    username   VARCHAR(64) NOT NULL DEFAULT '',
    action     VARCHAR(64) NOT NULL,
    target     VARCHAR(128) NOT NULL DEFAULT '',
    ip         VARCHAR(64) NOT NULL DEFAULT '',
    detail     TEXT NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    KEY idx_audit_logs_created (created_at),
    KEY idx_audit_logs_action (action, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
