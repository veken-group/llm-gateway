-- 16. Virtual Key 密文保险库（AES-256-GCM 加密存储，支持二次鉴权后安全查看/复制；吊销时清空）
ALTER TABLE virtual_keys
    ADD COLUMN IF NOT EXISTS key_enc TEXT NOT NULL DEFAULT '';

-- 17. Virtual Key 二次鉴权与明文查看/复制安全审计表（永不记录明文 Key）
CREATE TABLE IF NOT EXISTS key_reveal_audits (
    id                BIGSERIAL PRIMARY KEY,
    admin_user_id     BIGINT NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    admin_username    VARCHAR(120) NOT NULL,
    virtual_key_id    BIGINT REFERENCES virtual_keys(id) ON DELETE SET NULL,
    virtual_key_alias VARCHAR(150) NOT NULL DEFAULT '',
    action            VARCHAR(64) NOT NULL DEFAULT 'reveal_copy', -- step_up_auth | reveal_copy
    outcome           VARCHAR(64) NOT NULL,                       -- succeeded | denied_password | denied_step_up | denied_rate_limit | denied_revoked | denied_unavailable
    client_ip         VARCHAR(128) NOT NULL DEFAULT '',
    user_agent        VARCHAR(512) NOT NULL DEFAULT '',
    reason            TEXT NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_key_reveal_audits_admin_time ON key_reveal_audits(admin_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_key_reveal_audits_vk_time ON key_reveal_audits(virtual_key_id, created_at DESC);
