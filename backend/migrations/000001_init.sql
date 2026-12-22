-- 1. 管理员账户（用于控制面登录）
CREATE TABLE IF NOT EXISTS admin_users (
    id              BIGSERIAL PRIMARY KEY,
    username        VARCHAR(120) NOT NULL UNIQUE,
    nickname        VARCHAR(120) NOT NULL DEFAULT '',
    password_hash   VARCHAR(255) NOT NULL,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    need_change_pwd BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. 刷新会话表（兼容 ronannnn/infra security/authn/session 或自管会话）
CREATE TABLE IF NOT EXISTS admin_refresh_sessions (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash      VARCHAR(128) NOT NULL UNIQUE,
    device_type     VARCHAR(64) NOT NULL DEFAULT 'web',
    expires_at      TIMESTAMPTZ NOT NULL,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_admin_refresh_sessions_user ON admin_refresh_sessions(user_id);

-- 3. Bifrost 网关节点（支持 1..N 台独立 Bifrost OSS 实例）
CREATE TABLE IF NOT EXISTS gateway_nodes (
    id                   BIGSERIAL PRIMARY KEY,
    name                 VARCHAR(120) NOT NULL UNIQUE,
    base_url             VARCHAR(512) NOT NULL,
    admin_username       VARCHAR(120) NOT NULL DEFAULT '',
    admin_password_enc   TEXT NOT NULL DEFAULT '',
    is_primary           BOOLEAN NOT NULL DEFAULT FALSE,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    health_status        VARCHAR(32) NOT NULL DEFAULT 'unknown', -- unknown | healthy | unhealthy
    version              VARCHAR(64) NOT NULL DEFAULT '',
    last_health_check_at TIMESTAMPTZ,
    last_error           TEXT NOT NULL DEFAULT '',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. 上游 Provider 接入配置
CREATE TABLE IF NOT EXISTS providers (
    id                    BIGSERIAL PRIMARY KEY,
    name                  VARCHAR(100) NOT NULL UNIQUE, -- Bifrost provider key, e.g. mock-openai / openai / anthropic
    display_name          VARCHAR(150) NOT NULL,
    provider_type         VARCHAR(32) NOT NULL DEFAULT 'custom', -- openai | anthropic | custom
    base_provider_type    VARCHAR(32) NOT NULL DEFAULT 'openai', -- custom 时的基础协议类型
    base_url              VARCHAR(512) NOT NULL DEFAULT '',
    api_key_enc           TEXT NOT NULL DEFAULT '',
    api_key_masked        VARCHAR(64) NOT NULL DEFAULT '',
    allow_private_network BOOLEAN NOT NULL DEFAULT FALSE,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. 模型目录
CREATE TABLE IF NOT EXISTS models (
    id                   BIGSERIAL PRIMARY KEY,
    provider_id          BIGINT NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
    model_key            VARCHAR(150) NOT NULL, -- 模型标识，如 model-a / claude-sonnet-4-5
    display_name         VARCHAR(200) NOT NULL,
    upstream_model       VARCHAR(200) NOT NULL, -- 实际调用的模型 ID，默认同 model_key
    context_window       INTEGER NOT NULL DEFAULT 128000,
    input_price_per_1m   NUMERIC(12, 6) NOT NULL DEFAULT 0,
    cached_price_per_1m  NUMERIC(12, 6) NOT NULL DEFAULT 0,
    output_price_per_1m  NUMERIC(12, 6) NOT NULL DEFAULT 0,
    is_active            BOOLEAN NOT NULL DEFAULT TRUE,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider_id, model_key)
);
CREATE INDEX IF NOT EXISTS idx_models_provider ON models(provider_id);

-- 6. 模型包
CREATE TABLE IF NOT EXISTS model_packages (
    id          BIGSERIAL PRIMARY KEY,
    code        VARCHAR(100) NOT NULL UNIQUE, -- 如 pkg-rd
    name        VARCHAR(150) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. 模型包内模型关联
CREATE TABLE IF NOT EXISTS model_package_items (
    package_id  BIGINT NOT NULL REFERENCES model_packages(id) ON DELETE CASCADE,
    model_id    BIGINT NOT NULL REFERENCES models(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (package_id, model_id)
);
CREATE INDEX IF NOT EXISTS idx_mpi_model ON model_package_items(model_id);

-- 8. 团队
CREATE TABLE IF NOT EXISTS teams (
    id                    BIGSERIAL PRIMARY KEY,
    code                  VARCHAR(100) NOT NULL UNIQUE, -- 如 team-rd
    name                  VARCHAR(150) NOT NULL UNIQUE,
    description           TEXT NOT NULL DEFAULT '',
    budget_usd            NUMERIC(14, 4),               -- NULL 表示不限
    budget_reset_duration VARCHAR(16) NOT NULL DEFAULT '1M',
    tpm_limit             BIGINT,
    rpm_limit             BIGINT,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9. 团队-模型包多对多关联
CREATE TABLE IF NOT EXISTS team_packages (
    team_id     BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    package_id  BIGINT NOT NULL REFERENCES model_packages(id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (team_id, package_id)
);
CREATE INDEX IF NOT EXISTS idx_tp_package ON team_packages(package_id);

-- 10. 团队在各网关节点上的映射
CREATE TABLE IF NOT EXISTS team_node_bindings (
    team_id          BIGINT NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    gateway_node_id  BIGINT NOT NULL REFERENCES gateway_nodes(id) ON DELETE CASCADE,
    external_team_id VARCHAR(255) NOT NULL,
    sync_status      VARCHAR(32) NOT NULL DEFAULT 'synced',
    last_synced_at   TIMESTAMPTZ,
    last_error       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (team_id, gateway_node_id)
);

-- 11. 人员（User）
CREATE TABLE IF NOT EXISTS users (
    id           BIGSERIAL PRIMARY KEY,
    username     VARCHAR(120) NOT NULL UNIQUE,
    display_name VARCHAR(150) NOT NULL,
    email        VARCHAR(200) NOT NULL DEFAULT '',
    team_id      BIGINT REFERENCES teams(id) ON DELETE SET NULL,
    is_active    BOOLEAN NOT NULL DEFAULT TRUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_users_team ON users(team_id);

-- 12. Virtual Key（严禁明文存储，仅存前缀 + SHA-256 哈希）
CREATE TABLE IF NOT EXISTS virtual_keys (
    id                    BIGSERIAL PRIMARY KEY,
    user_id               BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    team_id               BIGINT REFERENCES teams(id) ON DELETE SET NULL,
    alias                 VARCHAR(150) NOT NULL UNIQUE,
    description           TEXT NOT NULL DEFAULT '',
    key_prefix            VARCHAR(48) NOT NULL DEFAULT '',  -- 如 sk-bf-8a2b...91ef
    key_hash              VARCHAR(128) NOT NULL DEFAULT '', -- SHA-256(plaintext)
    budget_usd            NUMERIC(14, 4),
    budget_reset_duration VARCHAR(16) NOT NULL DEFAULT '1M',
    tpm_limit             BIGINT,
    rpm_limit             BIGINT,
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    revoked_at            TIMESTAMPTZ,
    sync_status           VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending | synced | partial_failed | failed
    last_synced_at        TIMESTAMPTZ,
    last_sync_error       TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_vk_user ON virtual_keys(user_id);
CREATE INDEX IF NOT EXISTS idx_vk_team ON virtual_keys(team_id);

-- 13. Key 个人额外模型（与团队模型包完全隔离存储，确保改包/换包永不丢失！）
CREATE TABLE IF NOT EXISTS key_extra_models (
    virtual_key_id BIGINT NOT NULL REFERENCES virtual_keys(id) ON DELETE CASCADE,
    model_id       BIGINT NOT NULL REFERENCES models(id) ON DELETE CASCADE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (virtual_key_id, model_id)
);
CREATE INDEX IF NOT EXISTS idx_kem_model ON key_extra_models(model_id);

-- 14. Virtual Key 在各 Bifrost 节点上的映射
CREATE TABLE IF NOT EXISTS virtual_key_node_bindings (
    virtual_key_id    BIGINT NOT NULL REFERENCES virtual_keys(id) ON DELETE CASCADE,
    gateway_node_id   BIGINT NOT NULL REFERENCES gateway_nodes(id) ON DELETE CASCADE,
    external_vk_id    VARCHAR(255) NOT NULL DEFAULT '',
    sync_status       VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending | synced | failed
    synced_models_json TEXT NOT NULL DEFAULT '[]',
    last_synced_at    TIMESTAMPTZ,
    last_error        TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (virtual_key_id, gateway_node_id)
);
CREATE INDEX IF NOT EXISTS idx_vknb_external_vk ON virtual_key_node_bindings(external_vk_id);

-- 15. 幂等异步同步与重试任务表
CREATE TABLE IF NOT EXISTS sync_tasks (
    id              BIGSERIAL PRIMARY KEY,
    task_type       VARCHAR(64) NOT NULL,  -- sync_provider | sync_team | sync_key | delete_key | reconcile_node
    entity_type     VARCHAR(64) NOT NULL,  -- provider | team | virtual_key | gateway_node
    entity_id       BIGINT NOT NULL,
    gateway_node_id BIGINT NOT NULL REFERENCES gateway_nodes(id) ON DELETE CASCADE,
    idempotency_key VARCHAR(200) NOT NULL,
    status          VARCHAR(32) NOT NULL DEFAULT 'pending', -- pending | running | succeeded | retrying | failed
    attempts        INTEGER NOT NULL DEFAULT 0,
    max_attempts    INTEGER NOT NULL DEFAULT 8,
    next_retry_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    payload_json    TEXT NOT NULL DEFAULT '{}',
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sync_tasks_sched ON sync_tasks(status, next_retry_at);
CREATE INDEX IF NOT EXISTS idx_sync_tasks_idem ON sync_tasks(idempotency_key);
