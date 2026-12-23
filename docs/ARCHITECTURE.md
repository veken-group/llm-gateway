# llm-gateway 算力网关管理平台架构设计（路线 B）

## 1. 总体架构概述

llm-gateway 采用 **路线 B：Go 自研薄控制面 + Bifrost OSS（Apache 2.0，Go）数据面**，在零商业授权依赖的前提下，补齐企业级多团队、模型包与单 Key 精细权限治理能力，同时保持全栈 Go 架构统一。

```mermaid
flowchart LR
    Client["IDE / SDK / Claude Code / OpenCode"] -->|"/v1/chat/completions\n/v1/responses\n/v1/messages"| Nginx["Nginx Gateway / Portal"]
    Admin["Admin Browser"] -->|"HTTPS / HTTP SPA & /api/v1/*"| Nginx

    Nginx -->|"/api/v1/* & /healthz"| ControlPlane["llm-gateway Go Control Plane\n(Go 1.26 + ronannnn/infra + Chi + GORM)"]
    Nginx -->|"Static SPA (Nuxt 4 + v-nuxt-ui)"| Frontend["Frontend Static Assets"]
    Nginx -->|"/v1/* & /anthropic/*"| Bifrost1["Bifrost OSS v2.9.2 Node 1"]

    ControlPlane -->|"Source of Truth (SQL Migrations + GORM)"| PGllm-gateway[("PostgreSQL 17\nDB: llm-gateway")]
    ControlPlane -->|"GatewayAdapter (BifrostAdapter)\nBearer Admin Sync + Reconcile"| Bifrost1
    ControlPlane -.->|"Multi-node 1..N Fanout"| BifrostN["Bifrost OSS v2.9.2 Node N"]
    ControlPlane -->|"Read-Only Analytics & Audit Queries"| PGBifrost[("PostgreSQL 17\nDB: bifrost")]

    Bifrost1 -->|"Config Store + Logs Store"| PGBifrost
    Bifrost1 -->|"Upstream OpenAI / Anthropic / Mock LLM"| Upstream["LLM Providers / Mock LLM"]
```

### 核心设计决策
1. **双数据库逻辑隔离（同实例双库）**：PostgreSQL 17 实例初始化两个库：
   - `llm-gateway`：控制面唯一事实源（Source of Truth），存储管理员账号、节点、Provider、模型、模型包、团队、人员、Virtual Key 治理策略、个人额外模型、节点绑定与异步同步任务。
   - `bifrost`：Bifrost OSS 原生 `config_store` 与 `logs_store`，由 Bifrost 自身维护表结构；llm-gateway 后端以只读连接池查询 `bifrost.logs` 提供高精度多维用量聚合与按需日志详情，避免重复写入双份百 K 级大报文。
2. **数据面零自研转发，策略全量下发**：
   - 控制面不拦截 LLM 推理热路径，所有推理流量直连 Bifrost OSS（`maximhq/bifrost:v2.9.2`），保持毫秒级网关延迟与原生 SSE/Tool Calls/Anthropic 协议兼容。
   - 控制面通过 `GatewayAdapter` 接口抽象数据面同步；首期落地 `BifrostAdapter`，将 Provider、Team、Virtual Key 及其最终生效模型并集幂等推送至 1..N 台独立 Bifrost OSS 节点，彻底绕开 Bifrost 商业版 Access Profiles 与 Cluster 商业墙。
3. **技术栈统一**：
   - **后端 (`backend/`)**：Go 1.26（`GOEXPERIMENT=jsonv2`）+ `github.com/ronannnn/infra` v1.9.0（Chi v5、GORM、标准 `SuccessEnvelope`/`FailureEnvelope`、JWT + DB Refresh Session 认证、结构化日志与 Cron 调度）+ 版本化嵌入式 SQL 迁移。
   - **前端 (`frontend/`)**：Nuxt 4（`ssr: false` 静态生成）+ `@nuxt/ui` v4 + `v-nuxt-ui` v0.4.4 + `@tanstack/charts`（`UChart`），通过 `v-nuxt-ui/infra` 客户端与后端认证、错误契约原生对齐。
   - **部署 (`deploy/` + 根目录)**：多阶段 Docker 构建、固定版本镜像（禁止 `:latest`）、全容器健康检查与内存限额、内置零费用 Mock 上游 LLM 支持全链路自动化验收。

---

## 2. 最核心业务不变量：并集权限计算引擎

系统必须严格保证以下数学不变量：

$$\text{EffectiveModels}(K) = \left(\bigcup_{P \in \text{Packages}(\text{Team}(K))} \text{Models}(P)\right) \cup \text{ExtraModels}(K)$$

### 数据隔离保证
- 团队继承来源：`teams` ←→ `team_packages` ←→ `model_packages` ←→ `model_package_items` ←→ `models`。
- 个人额外模型来源：独立表 `key_extra_models(virtual_key_id, model_id)`。
- 两者在存储层**完全正交**：
  - 修改某模型包内模型（`PUT /api/v1/packages/{id}/models`）仅变更 `model_package_items`，**绝不触碰** `key_extra_models`；
  - 变更团队绑定模型包（`PUT /api/v1/teams/{id}/packages`）仅变更 `team_packages`，**绝不触碰** `key_extra_models`；
  - 变更某 Key 所属团队（`PUT /api/v1/keys/{id}`）仅更新 `virtual_keys.team_id`，**绝不清空** `key_extra_models`；
  - 增删单 Key 额外模型仅修改该 Key 的 `key_extra_models`，不影响团队其他成员。
- 任何上述变更提交后，权限引擎按并集公式重新计算受影响 Key 的 `EffectiveModels`，按 `provider` 分组生成 Bifrost `provider_configs`：
  - `allow_all_providers: false`（严格拒绝默认放行）；
  - 每个 Provider 生成 `{ "provider": "<provider_name>", "weight": 1.0, "allowed_models": ["model-a", ...], "key_ids": ["*"] }`；
  - 若某 Key 的 `EffectiveModels` 为空，下发 `provider_configs: []`（Bifrost v2 语义为全拒绝）；
  - 若某模型同时被禁用（`models.is_active = false`）或其所属 Provider 被禁用，计算并集时自动过滤剔除，确保下线模型即时失效。

### 同步状态机与幂等容错

```mermaid
stateDiagram-v2
    [*] --> Pending: 策略变更提交事务
    Pending --> Syncing: 立即同步 / Worker 捞取
    Syncing --> Synced: 全部活跃节点推送成功
    Syncing --> PartialFailed: 部分节点成功/部分失败
    Syncing --> Failed: 全部节点失败
    PartialFailed --> Syncing: 指数退避重试 / 手动重同步
    Failed --> Syncing: 指数退避重试 / 定时全量对账
    Synced --> Pending: 团队/模型包/额外模型变更
```

- **幂等键（`idempotency_key`）**：`sync_tasks` 对 `(entity_type, entity_id, gateway_node_id)` 的未完成任务去重合并，避免高频改包产生风暴；
- **后台对账 Worker**：使用 `infra/components/cron` 周期执行：
  1. 每 15 秒扫描 `sync_tasks` 中 `status IN ('pending','retrying') AND next_retry_at <= NOW()` 的任务并按指数退避（15s → 30s → 60s → 120s → 300s，最多 8 次）重试；
  2. 每 5 分钟执行全量漂移对账（Reconcile），核对所有活跃节点与本地 `virtual_key_node_bindings` 的 `synced_models_json` 指纹，自动修复离线恢复节点上的配置漂移。

---

## 3. 安全设计

1. **Virtual Key 凭证安全**：
   - 明文 `sk-bf-...` 仅在 `POST /api/v1/keys` 创建或 `POST /api/v1/keys/{id}/rotate` 轮换响应中一次性返回；
   - 数据库 `virtual_keys` 仅保存 `key_prefix`（如 `sk-bf-9a1b...7f2c`）与 `key_hash`（SHA-256 十六进制），不持久化可回显明文；
   - 上游 Provider API Key 与 Bifrost 节点管理员密码使用 AES-256-GCM（密钥来自环境变量 `LLM_GATEWAY_MASTER_KEY`）加密存储于数据库，API 响应永远只返回脱敏掩码。
2. **管理员认证与会话**：
   - 基于 `github.com/ronannnn/infra` 的 `security/authn/jwt`（HS256 短生命周期 Access Token，默认 30 分钟）+ `security/authn/session`（数据库刷新会话表，支持单次轮换与登出即时吊销）。
   - 禁止在源码中硬编码密钥或初始密码；所有密钥与初始管理员凭证通过 `.env` 注入。
3. **审计日志脱敏与大报文防护**：
   - 列表接口 `GET /api/v1/logs` 仅投影轻量元信息列（不含 `input_history`、`output_message`、`tools`、`raw_request`、`raw_response`），保障 130k–200k 长上下文场景下列表查询毫秒级响应；
   - 详情接口 `GET /api/v1/logs/{id}` 默认开启敏感凭证脱敏（替换 `sk-*`、`Bearer *`、`x-api-key`、`ghp_*` 等模式），前端对超长 `system` 与 `tools` 块默认折叠。

---

## 4. 未来扩展预留

- **`GatewayAdapter` 接口**：解耦控制面与数据面协议，未来可无侵入接入 LiteLLM、Envoy AI Gateway 或多版本 Bifrost；
- **Bifrost 原生 Go 插件扩展点**：全栈 Go 架构允许后续以原生 `PreLLMHook`/`PostLLMHook` 方式将自定义审计/脱敏/标签逻辑编译嵌入 Bifrost 进程；
- **下游审计分析导出**：`GET /api/v1/logs/export` 标准化输出 `key_alias`、`team_id`、`user_id`、`message_fingerprint`（规范化消息序列 SHA-256 指纹）与分项 Token，可直接灌入 ClickHouse / 数仓审计表。
