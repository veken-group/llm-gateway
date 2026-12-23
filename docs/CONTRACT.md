# llm-gateway 系统接口与数据契约（CONTRACT）

> 本文档是 **后端（`backend/`）**、**前端（`frontend/`）**、**部署与运维（`deploy/` & `scripts/`）** 三线并行开发的唯一权威契约。所有实现必须严格遵循本文档的路径、字段名、状态码、数据库 Schema 与 Bifrost OSS v2.9.2 真实 API 规范。

---

## 1. 经源码核验的 Bifrost OSS v2.9.2 真实契约

已直接核验 `maximhq/bifrost` tag `transports/v2.9.2`（Docker 镜像固定 **`maximhq/bifrost:v2.9.2`**，禁止 `:latest`）。

### 1.1 运行配置（`config.json` 挂载至 `/app/data/config.json`）
- `version: 2`（严格 deny-by-default：空数组 `[]` 表示全部拒绝，`["*"]` 表示全部允许）。
- `encryption_key: "env.BIFROST_ENCRYPTION_KEY"`。
- `client`:
  - `enable_logging: true`
  - `disable_content_logging: false`（记录完整请求与回答内容）
  - `enforce_auth_on_inference: true`（强制推理请求必须携带有效 Virtual Key，自动联动 `enforce_governance_header: true`）
- `governance.auth_config`:
  - `is_enabled: true`
  - `admin_username: "env.BIFROST_ADMIN_USERNAME"`
  - `admin_password: "env.BIFROST_ADMIN_PASSWORD"`（Bifrost 启动时自动 bcrypt 哈希并入库）
- `config_store` & `logs_store`:
  - `enabled: true`, `type: "postgres"`, 均指向 `bifrost` 数据库；
  - `logs_store.writer`: `{ "batch_interval": "500ms", "max_batch_size": 100 }`（缩短日志落库延迟）。

### 1.2 控制面调用 Bifrost 管理 API 的鉴权方式
- 在 `middlewares.go` 中核验：当 `auth_config.is_enabled = true` 时，发送
  `Authorization: Bearer <base64(admin_username:admin_password)>`
  会设置 `IsLocalAdminContextKey = true`（注意：`Basic` 不会设置 local admin，不能用于修改 `network_config.base_url` / `allow_private_network`；**必须使用 `Bearer <base64(user:pass)>`**）。
- 健康检查：`GET /health`（无需鉴权）→ `200 {"status":"ok","components":{"db_pings":"ok"}}`。

### 1.3 Provider & Provider Key API
1. **新增 Provider**：`POST /api/providers`
   ```json
   {
     "provider": "mock-openai",
     "network_config": {
       "base_url": "http://mock-llm:18091",
       "default_request_timeout_in_seconds": 60,
       "max_retries": 1,
       "allow_private_network": true
     },
     "custom_provider_config": {
       "base_provider_type": "openai",
       "is_key_less": false
     }
   }
   ```
   - **重要**：
     - 标准 Provider（如 `openai`、`anthropic`）不传 `custom_provider_config`；自定义 Provider 必须传 `custom_provider_config.base_provider_type`（如 `"openai"` 或 `"anthropic"`）。
     - `base_url` **不要**携带尾部 `/v1`（Bifrost OpenAI provider 会自动拼接 `/v1/chat/completions`、`/v1/responses`、`/v1/models`）。
     - `POST /api/providers` 若已存在返回 `409`，更新走 `PUT /api/providers/{provider}`（均不可携带 `keys` 字段）。
2. **新增 Provider Key**：`POST /api/providers/{provider}/keys`
   ```json
   {
     "name": "primary-key",
     "value": "sk-upstream-xxx",
     "models": ["*"],
     "weight": 1.0,
     "enabled": true
   }
   ```
   - 查询已有 Key：`GET /api/providers/{provider}/keys` → `{"keys": [...], "total": N}`。
   - 更新 Key：`PUT /api/providers/{provider}/keys/{key_id}`。
   - **重要**：`models` 必须为 `["*"]`（或明确模型列表），空数组在 v2 下会拒绝全部模型。

### 1.4 Governance Teams & Virtual Keys API
1. **创建团队**：`POST /api/governance/teams`
   ```json
   {
     "name": "team-rd",
     "budgets": [{ "max_limit": 500.0, "reset_duration": "1M" }],
     "rate_limit": {
       "token_max_limit": 2000000,
       "token_reset_duration": "1m",
       "request_max_limit": 600,
       "request_reset_duration": "1m"
     }
   }
   ```
   响应：`{"message": "Team created successfully", "team": {"id": "<uuid>", "name": "team-rd", ...}}`（若同名冲突返回 `409`，可用 `GET /api/governance/teams` 按名反查实现幂等）。
2. **更新团队**：`PUT /api/governance/teams/{team_id}`（字段同上）。
3. **删除团队**：`DELETE /api/governance/teams/{team_id}`。
4. **创建 Virtual Key**：`POST /api/governance/virtual-keys`
   ```json
   {
     "name": "zhangsan-key",
     "description": "RD Engineer Key",
     "team_id": "<bifrost_team_id>",
     "allow_all_providers": false,
     "is_active": true,
     "disable_content_logging": false,
     "provider_configs": [
       {
         "provider": "mock-openai",
         "weight": 1.0,
         "allowed_models": ["model-a", "model-b"],
         "key_ids": ["*"]
       }
     ],
     "budgets": [{ "max_limit": 100.0, "reset_duration": "1M" }],
     "rate_limit": {
       "token_max_limit": 500000,
       "token_reset_duration": "1m",
       "request_max_limit": 120,
       "request_reset_duration": "1m"
     },
     "metadata": {
       "llm_gateway_key_id": "1",
       "llm_gateway_team_id": "1",
       "llm_gateway_user_id": "1"
     }
   }
   ```
   - **关键约束**：
     - 每个 `provider_configs` 项**必须包含 `"key_ids": ["*"]`**（否则 Bifrost v2.9.2 默认 `allow_all_keys=false` 拒绝所有上游 Key！）。
     - `allowed_models` 传入不带 provider 前缀的模型名（如 `["model-a", "model-b"]`）；若并集为空，传入 `"provider_configs": []`。
     - 响应：`{"message": "...", "virtual_key": {"id": "<vk_uuid>", "name": "...", "value": "sk-bf-...", "is_active": true, ...}}`。
5. **更新 Virtual Key**：`PUT /api/governance/virtual-keys/{vk_id}`（结构同创建请求，支持替换 `provider_configs`、`team_id`、`budgets`、`rate_limit`、`is_active`、`metadata`）。
6. **轮换 Virtual Key**：`POST /api/governance/virtual-keys/{vk_id}/rotate` → `{"message": "...", "virtual_key": {"id": "...", "value": "sk-bf-NEW..."}}`。
7. **删除 Virtual Key**：`DELETE /api/governance/virtual-keys/{vk_id}`。

### 1.5 数据面推理协议与拦截状态码
- OpenAI Chat Completions：`POST /v1/chat/completions`（model 格式：`<provider>/<model_key>`，如 `mock-openai/model-a`，或标准 provider 如 `openai/model-a`）
- OpenAI Responses：`POST /v1/responses`
- Anthropic Messages：`POST /anthropic/v1/messages`（以及 `/v1/messages` 兼容入口）
- Key 鉴权 Header：`Authorization: Bearer sk-bf-...`、`x-bf-vk: sk-bf-...`、`x-api-key: sk-bf-...`
- **策略拒绝状态码（已核验 `plugins/governance/main.go`）**：
  - 未授权模型 (`DecisionModelBlocked`)：**HTTP 403**
  - 未授权 Provider (`DecisionProviderBlocked`)：**HTTP 403**
  - 超限流 (`DecisionRateLimited` / `DecisionTokenLimited` / `DecisionRequestLimited`)：**HTTP 429**
  - 超预算 (`DecisionBudgetExceeded`)：**HTTP 402**

### 1.6 Bifrost PostgreSQL `logs` 表关键列（`bifrost` 库）
- `id` (varchar), `timestamp` (timestamptz), `provider` (varchar), `model` (varchar)
- `virtual_key_id` (varchar), `virtual_key_name` (varchar), `team_id` (varchar), `team_name` (varchar)
- `prompt_tokens` (int，包含缓存 Token), `cached_read_tokens` (int), `completion_tokens` (int), `total_tokens` (int)
- `cost` (float8), `latency` (float8, ms), `status` (varchar: `processing`/`success`/`error`), `stream` (bool)
- `content_summary` (text), `tool_call_names` (text，逗号分隔)
- 大字段（**仅详情接口查询**）：`input_history` (text JSON), `responses_input_history` (text JSON), `output_message` (text JSON), `responses_output` (text JSON), `tools` (text JSON), `tool_calls` (text JSON), `token_usage` (text JSON), `error_details` (text JSON), `raw_request` (text), `raw_response` (text)
- **Token 拆分计算公式**：
  - `cached_tokens = COALESCE(cached_read_tokens, 0)`
  - `input_tokens = GREATEST(COALESCE(prompt_tokens, 0) - COALESCE(cached_read_tokens, 0), 0)`
  - `output_tokens = COALESCE(completion_tokens, 0)`
  - `total_tokens = COALESCE(NULLIF(total_tokens, 0), COALESCE(prompt_tokens, 0) + COALESCE(completion_tokens, 0))`
  - `cache_hit_rate = CASE WHEN COALESCE(prompt_tokens, 0) > 0 THEN cached_read_tokens::float8 / prompt_tokens::float8 ELSE 0 END`

---

## 2. 控制面 PostgreSQL DDL（`llm-gateway` 数据库）

SQL 迁移文件位于 `backend/migrations/`，按版本前缀顺序执行（如 `000001_init.sql`），必须幂等且支持自动启动迁移 + `-migrate-only` 独立命令。

```sql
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
```

---

## 3. REST API 契约（`/api/v1`，完全遵循 `ronannnn/infra` Envelope）

### 3.1 统一响应格式（对齐 `v-nuxt-ui/infra`）
- **成功**：HTTP `200` / `201`
  ```json
  { "success": true, "code": 0, "showType": 0, "data": {}, "message": "" }
  ```
- **失败**：真实 HTTP `4xx` / `5xx`
  ```json
  {
    "success": false,
    "error": {
      "kind": "validation_failed",
      "reason": "key.alias_exists",
      "message": "Virtual key alias already exists",
      "fields": []
    },
    "requestId": "req-xxx",
    "showType": 4
  }
  ```
- **Token 失败 reason 约定**（`v-nuxt-ui/infra` `createInfraClient` 自动识别）：
  - Access Token 过期/无效：HTTP `401`，`error.kind = "unauthenticated"`，`error.reason = "auth.access_token_invalid"`
  - Refresh Token 过期/无效：HTTP `401`，`error.kind = "unauthenticated"`，`error.reason = "auth.refresh_token_invalid"`

### 3.2 健康检查（免鉴权）
- `GET /healthz` → `200 {"status":"ok"}`
- `GET /readyz` → `200 {"status":"ready","db":"ok","bifrostLogsDb":"ok"}`

### 3.3 认证接口（免鉴权：login/refresh；需鉴权：logout/me）
- `POST /api/v1/auth/login`
  - Req: `{"username":"admin","password":"..."}`
  - Res `data`: `{"accessToken":"...","refreshToken":"...","user":{"id":1,"username":"admin"}}`
- `POST /api/v1/auth/refresh`
  - Req: `{"refreshToken":"..."}`
  - Res `data`: `{"accessToken":"...","refreshToken":"..."}`
- `POST /api/v1/auth/logout` → Res `data`: `null`
- `GET /api/v1/auth/me` → Res `data`: `{"id":1,"username":"admin","nickname":"Administrator","needChangePwd":false,"roleIds":[1]}`

### 3.4 网关节点管理（`/api/v1/nodes`）
- `GET /api/v1/nodes` → `data: { items: GatewayNodeDTO[], total: number }`
- `POST /api/v1/nodes` → Req: `{ name, baseUrl, adminUsername, adminPassword, isPrimary?, isActive? }` → `data: GatewayNodeDTO`
- `GET /api/v1/nodes/{id}` → `data: GatewayNodeDTO`
- `PUT /api/v1/nodes/{id}` → Req: `{ name?, baseUrl?, adminUsername?, adminPassword?, isPrimary?, isActive? }` → `data: GatewayNodeDTO`
- `DELETE /api/v1/nodes/{id}` → `data: { deleted: true }`
- `POST /api/v1/nodes/{id}/health-check` → `data: GatewayNodeDTO`
- `POST /api/v1/nodes/{id}/reconcile` → `data: { nodeId, providersSynced, teamsSynced, keysSynced, failedCount, errors: string[] }`

`GatewayNodeDTO`:
```ts
{
  id: number
  name: string
  baseUrl: string
  adminUsername: string
  hasAdminPassword: boolean
  isPrimary: boolean
  isActive: boolean
  healthStatus: 'unknown' | 'healthy' | 'unhealthy'
  version: string
  lastHealthCheckAt: string | null
  lastError: string
  syncedKeyCount: number
  failedKeyCount: number
  createdAt: string
  updatedAt: string
}
```

### 3.5 Provider 与模型管理（`/api/v1/providers`, `/api/v1/models`）
- `GET /api/v1/providers` → `data: { items: ProviderDTO[], total: number }`
- `POST /api/v1/providers` → Req: `{ name, displayName, providerType, baseProviderType, baseUrl, apiKey, allowPrivateNetwork, isActive? }` → `data: { provider: ProviderDTO, syncSummary: SyncSummaryDTO }`
- `GET /api/v1/providers/{id}` → `data: ProviderDTO`
- `PUT /api/v1/providers/{id}` → Req: `{ displayName?, providerType?, baseProviderType?, baseUrl?, apiKey?, allowPrivateNetwork?, isActive? }` → `data: { provider: ProviderDTO, syncSummary: SyncSummaryDTO }`
- `DELETE /api/v1/providers/{id}` → `data: { deleted: true }`
- `POST /api/v1/providers/{id}/sync` → `data: SyncSummaryDTO`

- `GET /api/v1/models` (`?providerId=&active=&search=`) → `data: { items: ModelDTO[], total: number }`
- `POST /api/v1/models` → Req: `{ providerId, modelKey, displayName, upstreamModel?, contextWindow?, inputPricePer1m?, cachedPricePer1m?, outputPricePer1m?, isActive? }` → `data: ModelDTO`
- `GET /api/v1/models/{id}` → `data: ModelDTO`
- `PUT /api/v1/models/{id}` → `data: ModelDTO`（若 `isActive` 变更，自动重算并同步受影响 Key）
- `DELETE /api/v1/models/{id}` → `data: { deleted: true }`

`ModelDTO`:
```ts
{
  id: number
  providerId: number
  providerName: string
  providerDisplayName: string
  modelKey: string          // e.g. "model-a"
  fullModelName: string     // e.g. "mock-openai/model-a"
  displayName: string
  upstreamModel: string
  contextWindow: number
  inputPricePer1m: number
  cachedPricePer1m: number
  outputPricePer1m: number
  isActive: boolean
  createdAt: string
  updatedAt: string
}
```

### 3.6 模型包管理（`/api/v1/packages`）
- `GET /api/v1/packages` → `data: { items: ModelPackageDTO[], total: number }`
- `POST /api/v1/packages` → Req: `{ code, name, description?, modelIds: number[], isActive? }` → `data: ModelPackageDTO`
- `GET /api/v1/packages/{id}` → `data: ModelPackageDTO`
- `PUT /api/v1/packages/{id}` → Req: `{ name?, description?, isActive? }` → `data: { package: ModelPackageDTO, affectedKeyCount: number, syncSummary: SyncSummaryDTO }`
- `PUT /api/v1/packages/{id}/models` → Req: `{ modelIds: number[] }` → `data: { package: ModelPackageDTO, affectedTeamCount: number, affectedKeyCount: number, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/packages/{id}/preview-impact` → Req: `{ modelIds: number[] }` → `data: PackageImpactPreviewDTO`
- `DELETE /api/v1/packages/{id}` → `data: { deleted: true }`

`ModelPackageDTO`:
```ts
{
  id: number
  code: string
  name: string
  description: string
  isActive: boolean
  models: ModelBriefDTO[]
  assignedTeams: { id: number; code: string; name: string; keyCount: number }[]
  affectedKeyCount: number
  createdAt: string
  updatedAt: string
}
```
`PackageImpactPreviewDTO`:
```ts
{
  packageId: number
  addedModels: ModelBriefDTO[]
  removedModels: ModelBriefDTO[]
  affectedTeams: { id: number; code: string; name: string; keyCount: number }[]
  affectedKeyCount: number
  keysRetainingRemovedViaExtra: number
}
```

### 3.7 团队管理（`/api/v1/teams`）
- `GET /api/v1/teams` → `data: { items: TeamDTO[], total: number }`
- `POST /api/v1/teams` → Req: `{ code, name, description?, budgetUsd?, budgetResetDuration?, tpmLimit?, rpmLimit?, packageIds?: number[], isActive? }` → `data: { team: TeamDTO, syncSummary: SyncSummaryDTO }`
- `GET /api/v1/teams/{id}` → `data: TeamDTO`
- `PUT /api/v1/teams/{id}` → Req: `{ name?, description?, budgetUsd?, budgetResetDuration?, tpmLimit?, rpmLimit?, isActive? }` → `data: { team: TeamDTO, syncSummary: SyncSummaryDTO }`
- `PUT /api/v1/teams/{id}/packages` → Req: `{ packageIds: number[] }` → `data: { team: TeamDTO, affectedKeyCount: number, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/teams/{id}/preview-packages` → Req: `{ packageIds: number[] }` → `data: TeamPackagePreviewDTO`
- `DELETE /api/v1/teams/{id}` → `data: { deleted: true }`

`TeamDTO`:
```ts
{
  id: number
  code: string
  name: string
  description: string
  budgetUsd: number | null
  budgetResetDuration: string
  tpmLimit: number | null
  rpmLimit: number | null
  isActive: boolean
  packages: { id: number; code: string; name: string; modelCount: number }[]
  inheritedModels: ModelBriefDTO[]
  memberCount: number
  keyCount: number
  createdAt: string
  updatedAt: string
}
```

### 3.8 人员管理（`/api/v1/users`）
- `GET /api/v1/users` (`?teamId=&search=`) → `data: { items: UserDTO[], total: number }`
- `POST /api/v1/users` → Req: `{ username, displayName, email?, teamId?, isActive? }` → `data: UserDTO`
- `GET /api/v1/users/{id}` → `data: UserDTO`
- `PUT /api/v1/users/{id}` → Req: `{ displayName?, email?, teamId?, isActive? }` → `data: UserDTO`
- `DELETE /api/v1/users/{id}` → `data: { deleted: true }`

### 3.9 Virtual Key 生命周期与并集模型管理（`/api/v1/keys`）
- `GET /api/v1/keys` (`?teamId=&userId=&active=&syncStatus=&search=`) → `data: { items: VirtualKeyDTO[], total: number }`
- `POST /api/v1/keys`
  - Req: `{ userId, teamId?, alias, description?, budgetUsd?, budgetResetDuration?, tpmLimit?, rpmLimit?, extraModelIds?: number[] }`
  - Res `data`: `{ key: VirtualKeyDTO, plaintextKey: string, syncSummary: SyncSummaryDTO }`（**仅此接口与 rotate 返回 `plaintextKey`**）
- `GET /api/v1/keys/{id}` → `data: VirtualKeyDTO`
- `PUT /api/v1/keys/{id}` → Req: `{ alias?, description?, teamId?, budgetUsd?, budgetResetDuration?, tpmLimit?, rpmLimit?, isActive? }` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`（支持团队变更并保留 `extra_models`）
- `PUT /api/v1/keys/{id}/extra-models` → Req: `{ modelIds: number[] }` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/keys/{id}/extra-models/{modelId}` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`
- `DELETE /api/v1/keys/{id}/extra-models/{modelId}` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/keys/{id}/rotate` → `data: { key: VirtualKeyDTO, plaintextKey: string, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/keys/{id}/revoke` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`
- `POST /api/v1/keys/{id}/sync` → `data: { key: VirtualKeyDTO, syncSummary: SyncSummaryDTO }`

`VirtualKeyDTO`:
```ts
{
  id: number
  userId: number
  userName: string
  userDisplayName: string
  teamId: number | null
  teamCode: string | null
  teamName: string | null
  alias: string
  description: string
  keyPrefix: string        // e.g. "sk-bf-9a1b...7f2c"
  budgetUsd: number | null
  budgetResetDuration: string
  tpmLimit: number | null
  rpmLimit: number | null
  isActive: boolean
  revokedAt: string | null
  syncStatus: 'pending' | 'synced' | 'partial_failed' | 'failed'
  lastSyncedAt: string | null
  lastSyncError: string
  inheritedModels: (ModelBriefDTO & { sourcePackageCodes: string[] })[]
  extraModels: ModelBriefDTO[]
  effectiveModels: (ModelBriefDTO & { sources: ('team_package' | 'key_extra')[] })[]
  nodeBindings: {
    nodeId: number
    nodeName: string
    externalVkId: string
    syncStatus: string
    syncedModels: string[]
    lastSyncedAt: string | null
    lastError: string
  }[]
  createdAt: string
  updatedAt: string
}
```

### 3.10 同步任务队列（`/api/v1/sync-tasks`）
- `GET /api/v1/sync-tasks` (`?page=1&pageSize=20&status=&entityType=&nodeId=`) → `data: { items: SyncTaskDTO[], total, page, pageSize }`
- `POST /api/v1/sync-tasks/{id}/retry` → `data: SyncTaskDTO`

### 3.11 用量监控（`/api/v1/usage`）
公共查询参数：`startTime` (RFC3339, 默认近 24h), `endTime` (RFC3339, 默认 now), `teamId?`, `keyId?`, `model?`。
- `GET /api/v1/usage/overview`
  - Res `data`:
    ```ts
    {
      summary: {
        totalRequests: number
        successRequests: number
        errorRequests: number
        rateLimited429Requests: number
        inputTokens: number
        cachedTokens: number
        outputTokens: number
        totalTokens: number
        cacheHitRate: number      // 0..1
        totalCostUsd: number
        avgLatencyMs: number
        p95LatencyMs: number
        avgRpm: number
        avgTpm: number
      }
      topKeys: UsageBreakdownRowDTO[]
      modelDistribution: UsageBreakdownRowDTO[]
      teamDistribution: UsageBreakdownRowDTO[]
      nodeHealth: { total: number; healthy: number; unhealthy: number; unknown: number }
    }
    ```
- `GET /api/v1/usage/timeseries` (`&interval=1m|5m|15m|1h|1d`)
  - Res `data`: `{ interval: string, points: UsageTimePointDTO[] }`
    ```ts
    UsageTimePointDTO = {
      timestamp: string
      requests: number
      successRequests: number
      errorRequests: number
      rateLimited429: number
      rpm: number
      tpm: number
      inputTokens: number
      cachedTokens: number
      outputTokens: number
      totalTokens: number
      cacheHitRate: number
      costUsd: number
      avgLatencyMs: number
    }
    ```
- `GET /api/v1/usage/breakdown` (`&groupBy=key|team|model&limit=50`)
  - Res `data`: `{ groupBy: string, items: UsageBreakdownRowDTO[] }`
    ```ts
    UsageBreakdownRowDTO = {
      key: string           // keyId / teamId / model
      label: string         // keyAlias / teamName / model
      subLabel?: string     // userName / teamName / provider
      requests: number
      successRequests: number
      errorRequests: number
      rateLimited429: number
      inputTokens: number
      cachedTokens: number
      outputTokens: number
      totalTokens: number
      cacheHitRate: number
      costUsd: number
      avgLatencyMs: number
    }
    ```

### 3.12 请求与回答审计日志（`/api/v1/logs`）
- `GET /api/v1/logs` (`?page=1&pageSize=20&startTime=&endTime=&keyId=&teamId=&model=&status=&search=`)
  - **硬性性能红线**：SQL 严禁 `SELECT` `input_history`、`output_message`、`tools`、`raw_request`、`raw_response` 等大字段，仅返回轻量摘要。
  - Res `data`: `{ items: AuditLogSummaryDTO[], total: number, page: number, pageSize: number }`
    ```ts
    AuditLogSummaryDTO = {
      id: string
      timestamp: string
      virtualKeyId: number | null
      externalVkId: string
      keyAlias: string
      userName: string
      teamId: number | null
      teamName: string
      provider: string
      model: string
      status: string
      httpStatus: number | null
      stream: boolean
      latencyMs: number
      inputTokens: number
      cachedTokens: number
      outputTokens: number
      totalTokens: number
      cacheHitRate: number
      costUsd: number
      contentSummary: string
      toolCallNames: string[]
      hasError: boolean
      errorSummary: string
      messageFingerprint: string
    }
    ```
- `GET /api/v1/logs/{id}` (`?redact=true|false`, 默认 `true`)
  - 按需读取完整请求/回答，解析 `systemBlocks`、`messages`、`tools`、`responseMessage`（含流式拼装与 Tool Calls）、`errorDetails`，并按 `redact` 开关脱敏敏感 Key/Token。
  - Res `data`: `AuditLogDetailDTO`（继承 `AuditLogSummaryDTO` 字段，外加 `systemBlocks`, `messages`, `tools`, `responseMessage`, `errorDetails`, `rawRequestSizeBytes`, `rawResponseSizeBytes`, `redacted`）
- `GET /api/v1/logs/export` (`?format=ndjson|csv&startTime=&endTime=&keyId=&teamId=&model=&status=`)
  - 流式导出下游审计分析字段（含 `log_id`, `timestamp`, `key_id`, `key_alias`, `team_id`, `team_name`, `provider`, `model`, `status`, `input_tokens`, `cached_tokens`, `output_tokens`, `cost_usd`, `latency_ms`, `message_fingerprint`）。

---

### 3.13 Virtual Key 自助预算与剩余额度

两个 GET 接口均使用完整 Virtual Key，无需管理员 JWT。推荐 `Authorization: Bearer <key>`、`x-bf-vk: <key>` 或 `x-api-key: <key>`。沿用模型发现的凭据提取顺序，先尝试 x-bf-vk，再尝试 Authorization、x-api-key、api-key、x-goog-api-key。兼容查询参数 key、api_key，建议使用请求头以避免 URL 日志记录凭据。响应禁止缓存（no-store、private）。

| 路径 | HTTP 200 | HTTP 401 |
| --- | --- | --- |
| `/api/v1/self/budget` | §3.1 的 data 为下述 SelfBudget | error.kind 为 unauthenticated，error.reason 为 key.invalid |
| `/v1/self/budget` | 直接返回 SelfBudget | error.type 为 authentication_error，error.code 为 invalid_api_key，附 message |

缺失、错误、脱敏、停用或吊销的密钥均返回 401。其他读取错误返回 500，控制面使用标准错误封装，裸接口使用 server_error / internal_error。

```ts
type Budget = {
  limit: number | null
  spent: number
  remaining: number | null
  utilization: number | null
  exceeded: boolean
  unlimited: boolean
  resetDuration: string
  windowStart: string
  nextResetAt: string
  source: "bifrost" | "logs" | "unavailable"
}
type UsagePoint = {
  timestamp: string
  requests: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  cost: number
}
type Usage = {
  requests: number
  successRequests: number
  errorRequests: number
  rateLimited429: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  cost: number
  avgLatencyMs: number
  p95LatencyMs: number
  avgRpm: number
  avgTpm: number
  interval: string
  series: UsagePoint[]
}
type SelfBudget = {
  asOf: string
  currency: "CNY"
  currencySymbol: "¥"
  key: {
    id: number
    alias: string
    keyPrefix: string
    userName: string
    userDisplayName: string
    isActive: true
    tpmLimit: number | null
    rpmLimit: number | null
    budget: Budget
  }
  team: {
    id: number
    code: string
    name: string
    tpmLimit: number | null
    rpmLimit: number | null
    budget: Budget
  } | null
  effective: Budget & { limitingScope: "key" | "team" | "none" }
  usage: {
    period: Usage
    last24h: Usage
  }
}
```

- 时间为 UTC RFC 3339。金额按 CNY 展示，沿用数据库数值，不做汇率转换。keyPrefix 仅含脱敏值。无团队时 team 为 null。
- limit 取 llm-gateway 配置。无上限时 unlimited 为 true，limit、remaining、utilization 均为 null，exceeded 为 false。有上限时 remaining 取 0 和 limit − spent 的较大值，spent ≥ limit 即超限。utilization 为 spent / limit，可大于 1。上限为零时，未消费取 0，已有消费取 1。
- effective 完整复制剩余额度较小的有限预算，持平选 key；只有一方有限时选该方；均无限时复制 key 并标记 none。团队与密钥的结算窗口可不同。
- Bifrost 预算按主节点优先、节点 ID 升序匹配，同一绑定取最新创建的记录。以 created_at（缺失时 last_reset）为滚动起点。无预算记录时使用控制面实体创建时间及周期。空周期默认 1M，s/m/h/d/w/M/Q/Y 分别按秒、分钟、小时、天、7 天、30 天、90 天、365 天计算。
- 若 windowStart 晚于 last_reset，忽略旧周期用量。优先取本期正数 current_usage，否则用本期正数日志成本补足；两者均为零且有预算记录时来源仍为 bifrost。无预算记录时使用 logs；无可用数据时标记 unavailable，spent 的零值不能证明未消费。仅对配置上限的团队汇总未吊销成员密钥的日志。
- usage 只统计当前密钥，period 为 [key.budget.windowStart, asOf)，last24h 为 [asOf − 24h, asOf)。日志缺失时各项为零且 series 为空数组。inputTokens 不含缓存读取，cacheHitRate 为缓存读取量除以总提示量，无提示时取零。last24h.series 固定按 1h 分桶返回 24 个连续时间点；period.series 按窗口跨度自适应分桶（最多 31 个时间点），供前端绘制迷你趋势图。日志 cost 为零时按模型目录补价，故 period.cost 与预算 spent 可能不同。

## 4. 统一端口与环境变量清单

### 4.1 容器内部与宿主机默认端口
| 服务 | 容器名 | 容器端口 | 默认宿主机端口（可 `.env` 覆盖） | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| Frontend + Nginx 入口 | `llm-gateway-portal` | `80` | `LLM_GATEWAY_WEB_PORT=18080` | 管理后台 SPA + `/api/v1/*` 反代 + `/v1/*` & `/anthropic/*` 推理反代 |
| Bifrost OSS v2.9.2 | `llm-gateway-bifrost` | `8080` | `LLM_GATEWAY_GATEWAY_PORT=18081` | 数据面直连入口（OpenAI/Anthropic 协议） |
| Go 控制面后端 | `llm-gateway-backend` | `8090` | 仅内部网络（或 `127.0.0.1:18090`） | REST API + 同步/对账 Worker |
| PostgreSQL 17 | `llm-gateway-postgres` | `5432` | 仅内部网络 | 同时托管 `llm-gateway` 与 `bifrost` 两库 |
| Mock 上游 LLM | `llm-gateway-mock-llm` | `18091` | 仅内部网络 | 零费用端到端验收专用（支持非流式/SSE/Tool Calls/Cached Tokens） |

### 4.2 必填环境变量（`.env.example` 提供模板，严禁代码硬编码）
- `POSTGRES_USER`、`POSTGRES_PASSWORD`
- `LLM_GATEWAY_DB_DSN`（连接 `llm-gateway` 库）、`LLM_GATEWAY_BIFROST_LOGS_DSN`（只读连接 `bifrost` 库）
- `LLM_GATEWAY_JWT_ACCESS_SECRET`、`LLM_GATEWAY_JWT_REFRESH_SECRET`（>= 32 字节随机串）
- `LLM_GATEWAY_MASTER_KEY`（32 字节 hex/base64，用于 AES-256-GCM 加密上游 API Key 与节点密码）
- `LLM_GATEWAY_ADMIN_USERNAME`、`LLM_GATEWAY_ADMIN_PASSWORD`（首次启动数据库无管理员时引导创建）
- `BIFROST_ENCRYPTION_KEY`、`BIFROST_ADMIN_USERNAME`、`BIFROST_ADMIN_PASSWORD`
- `LLM_GATEWAY_DEFAULT_NODE_NAME`、`LLM_GATEWAY_DEFAULT_NODE_URL`（如 `http://bifrost:8080`，首次启动若无节点则自动注册默认主节点）
- `LLM_GATEWAY_WEB_PORT`（默认 `18080`）、`LLM_GATEWAY_GATEWAY_PORT`（默认 `18081`）
