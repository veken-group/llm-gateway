# llm-gateway 算力网关管理平台端到端验收报告（ACCEPTANCE）

- **验收日期**：2026-12-22
- **架构路线**：路线 B（Go 1.26 + `ronannnn/infra` v1.9.0 自研薄控制面 + Bifrost OSS `maximhq/bifrost:v2.9.2` 数据面 + Nuxt 4 / `v-nuxt-ui` v0.4.4 管理后台）
- **部署目标**：示例宿主机 `<DEPLOY_HOST>`（隔离部署目录 `<DEPLOY_DIR>`，Compose 项目名 `llm-gateway`，宿主机原有服务零干扰）
- **总体结论**：**全部 7 项核心业务需求、并集不变量、静态/并发测试与实机全链路验收 100% 通过。**

---

## 1. 服务部署与访问入口

| 入口 | 地址 | 状态 |
| :--- | :--- | :--- |
| 管理后台 Web Portal（Nuxt 4 + `v-nuxt-ui`） | `http://<DEPLOY_HOST>:18080` | `200 OK`（已开放 UFW `18080/tcp`） |
| 控制面健康检查 | `http://<DEPLOY_HOST>:18080/healthz` & `/readyz` | `200 {"status":"ok"}` / `db=ok, bifrostLogsDb=ok` |
| 统一数据面推理入口（经 Nginx 反代） | `http://<DEPLOY_HOST>:18080/v1/*` & `/anthropic/*` | 支持非流式与 SSE 流式转发 |
| Bifrost OSS v2.9.2 直连数据面 | `http://<DEPLOY_HOST>:18081` | `200 {"status":"ok","components":{"db_pings":"ok"}}` |

### 容器运行态（`docker compose up -d --wait`）
| 容器名 | 固定镜像版本 | 资源上限 | 健康状态 |
| :--- | :--- | :--- | :--- |
| `llm-gateway-postgres` | `postgres:17.4-alpine` | `1g` | `healthy` |
| `llm-gateway-bifrost` | `maximhq/bifrost:v2.9.2` | `1g` | `healthy` |
| `llm-gateway-mock-llm` | `llm-gateway-mock-llm:1.0.0` (`python:3.12-alpine`) | `128m` | `healthy` |
| `llm-gateway-backend` | `llm-gateway-backend:1.0.0` (`alpine:3.21`) | `512m` | `healthy` |
| `llm-gateway-portal` | `llm-gateway-portal:1.0.0` (`nginx:1.27-alpine`) | `256m` | `healthy` |

---

## 2. 工程质量与静态/单测验收结果

| 检查项 | 执行命令 / 环境 | 结果 |
| :--- | :--- | :--- |
| Go 静态检查 | `GOEXPERIMENT=jsonv2 go vet ./...` (`golang:1.26.12-alpine`) | **通过** |
| Go 并发竞态单测与集成测试 | `GOEXPERIMENT=jsonv2 CGO_ENABLED=1 go test -race -count=1 -v ./...` | **通过**（`adapter/bifrost`、`crypto`、`handler`、`service` 全绿） |
| SQL 迁移幂等性 | `docker compose run --rm --no-deps backend -migrate-only` | **通过**（重复执行零报错） |
| 前端 TypeScript 类型检查 | `pnpm run typecheck` (`nuxt typecheck`) | **通过**（0 error） |
| 前端生产静态构建 | `pnpm run generate`（Nuxt 4.7.1 + `v-nuxt-ui` 0.4.4） | **通过**（11 个路由全部产出，Docker 多阶段构建成功） |
| 镜像版本与密钥安全检查 | 全仓扫描 `:latest` 与硬编码密钥 | **通过**（无 `:latest`，`.env` 不入库，Key 仅存 SHA-256 哈希与脱敏前缀） |

---

## 3. 七大核心业务需求端到端实测记录（`./scripts/e2e-smoke.sh`）

针对真实运行的 `llm-gateway-portal` + `llm-gateway-backend` + `maximhq/bifrost:v2.9.2` + `postgres:17.4-alpine` + `llm-gateway-mock-llm` 执行自动化脚本，实测日志如下：

1. **健康探针与双库就绪**：
   - `GET /healthz` → `200 status=ok`
   - `GET /readyz` → `200 db=ok bifrostLogsDb=ok`
   - Bifrost `GET /health` → `200 status=ok`
2. **管理员认证与会话**：
   - `POST /api/v1/auth/login` 签发 Access/Refresh JWT，`GET /api/v1/auth/me` 返回 `id=1, username=admin`；Refresh 单次轮换与 Logout 撤销均由单测与集成测试覆盖。
3. **模型与模型包打包（需求 3）**：
   - 接入 `mock-openai` Provider（`http://mock-llm:18091`，`allowPrivateNetwork: true`）并自动同步至 Bifrost（`Bearer base64(admin:pass)` 鉴权）；
   - 注册 `model-a`、`model-b`、`model-c`、`model-d` 四个模型；
   - 创建模型包 `pkg-rd = [model-a, model-b]`。
4. **团队绑定与模型包分配（需求 2 & 4）**：
   - 创建团队 `team-rd` 并绑定 `pkg-rd`。
5. **每人独立 Key 与一次性明文展示（需求 1）**：
   - 创建人员 `zhangsan`、`lisi` 及 Virtual Key `zhangsan-key`、`lisi-key` 并绑定 `team-rd`；
   - 仅创建时返回明文 `sk-bf-...`，随后 `GET /api/v1/keys/{id}` 严格只返回脱敏前缀（如 `sk-bf-****...****`），无任何明文泄漏。
6. **核心不变量：团队模型包 ∪ 个人额外模型（需求 5）**：
   - **初始态**：`zhangsan` 与 `lisi` 调用 `mock-openai/model-a`、`model-b` 均返回 **HTTP 200**，调用未授权 `mock-openai/model-c` 均被真实 Bifrost 拦截返回 **HTTP 403**；
   - **单 Key 独立加模型**：仅给 `zhangsan-key` 追加 `model-c` → `zhangsan` 调 `model-a/b/c` 均 **HTTP 200**，`lisi` 调 `model-c` 仍 **HTTP 403**；
   - **动态改包保留个人额外模型**：将 `pkg-rd` 调整为 `[model-a, model-d]`（新增 `model-d`、移除 `model-b`）→ 自动同步后：
     - `lisi`：`model-a` **200**、`model-d` **200**、`model-b` **403**、`model-c` **403**；
     - `zhangsan`：`model-a` **200**、`model-d` **200**、**`model-c` 200（个人额外模型未丢失）**、`model-b` **403**。
7. **用量监控与 Token 三分项统计（需求 6）**：
   - 实测超长 System Prompt（`prompt=4051, cached=3240, completion=21`）与经 Portal 反代的 SSE 流式请求（`chunks=5, prompt=4050, cached=3240, completion=20, done=true`）；
   - `GET /api/v1/usage/overview`：`totalRequests=20, successRequests=14, inputTokens=1801, cachedTokens=6480, outputTokens=245, totalTokens=8526`；
   - `GET /api/v1/usage/breakdown?groupBy=key` 精准统计 `zhangsan-key`（`requests=11, inputTokens=931, cachedTokens=3240, outputTokens=157`）与 `lisi-key`（`requests=9, inputTokens=870, cachedTokens=3240, outputTokens=88`）。
8. **请求与回答审计日志（需求 7）**：
   - `GET /api/v1/logs?keyId=1` 返回 11 条轻量元信息摘要，自动化校验确认响应中**不含** `messages`、`systemBlocks`、`rawRequest`、`rawResponse`、`input_history`、`output_message` 等百 K 级大字段；
   - `GET /api/v1/logs/{id}` 按需加载完整 `systemBlocks`（附 `charLength` 与 `preview` 供前端默认折叠）、`messages`、`responseMessage` 并默认脱敏敏感 Token；
   - `GET /api/v1/logs/export?format=ndjson` 正常输出 11 行有效 NDJSON，包含 `key_alias`、`team_id`、`message_fingerprint` 及分项 Token，满足下游审计表接入要求。

---

## 4. 宿主机共存验证

验收后核查目标宿主机全部运行容器，原有业务容器及端口均保持原有状态且 `healthy`，零影响。
