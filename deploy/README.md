# llm-gateway 部署与运维手册

本目录与根目录的 `Dockerfile.backend`、`Dockerfile.frontend`、`docker-compose.yml`、`.env.example` 共同组成 llm-gateway 的全容器化部署方案。整套栈包括：

| 服务 | 容器名 | 镜像 | 容器端口 | 宿主机端口 |
| :--- | :--- | :--- | :--- | :--- |
| `portal`（Nuxt SPA + Nginx 反代） | `llm-gateway-portal` | `llm-gateway-portal:1.0.0`（`nginx:1.27-alpine` 运行） | `80` | `${LLM_GATEWAY_WEB_PORT:-18080}` |
| `bifrost`（数据面，自定义 CAS 构建） | `llm-gateway-bifrost` | `llm-gateway-bifrost:2.9.2-cas`（基于 `maximhq/bifrost:v2.9.2` 运行） | `8080` | `${LLM_GATEWAY_GATEWAY_PORT:-18081}` |
| `backend`（Go 控制面） | `llm-gateway-backend` | `llm-gateway-backend:1.0.0`（`alpine:3.21` 运行） | `8090` | 仅内部网络 |
| `postgres`（双库） | `llm-gateway-postgres` | `postgres:17.4-alpine` | `5432` | 仅内部网络 |

所有服务都位于内部桥接网络 `llm_gateway_net`，配置了 `healthcheck`、`restart: unless-stopped` 与 `mem_limit`，并通过 `depends_on.condition: service_healthy` 保证 `postgres` → `bifrost` / `backend` → `portal` 的就绪顺序。

---

## 1. 环境要求

- Docker Engine 24+（启用 BuildKit）与 Docker Compose v2（`docker compose` 命令）。
- 可用内存建议 ≥ 4 GB（容器限额：Postgres 1g、Bifrost 1g、Backend 512m、Portal 256m）。
- 磁盘 ≥ 5 GB（镜像 + Postgres/Bifrost 数据卷）。
- 构建机可访问 Go 模块代理、npm/pnpm 源与 Docker 镜像仓库；若需离线部署，请预先 `docker build` 并 `docker save` / `docker load`。
- 首次启动需要构建 `bifrost`、`backend`、`portal` 三个本地镜像，仓库中需存在 `gateway/`、`logcas/`、`backend/` 与 `frontend/` 源码。
- `bifrost` 镜像为基于官方 `maximhq/bifrost:v2.9.2` 的自定义 CAS 构建（`Dockerfile.bifrost`），需要 CGO 与 `sqlite-dev`（在构建容器内安装），构建机需可访问 Go 模块代理。

---

## 2. 配置 `.env`

```bash
cp .env.example .env
```

编辑 `.env`，至少替换所有 `change-me-*` 与占位密钥。可使用以下命令生成随机值：

```bash
openssl rand -hex 32      # LLM_GATEWAY_MASTER_KEY、BIFROST_ENCRYPTION_KEY（64 位十六进制 = 32 字节）
openssl rand -base64 48   # LLM_GATEWAY_JWT_ACCESS_SECRET、LLM_GATEWAY_JWT_REFRESH_SECRET、各管理员密码
```

完整环境变量说明（对齐 `docs/CONTRACT.md` §4.2）：

| 变量 | 必填 | 说明 |
| :--- | :--- | :--- |
| `POSTGRES_USER` | 是 | Postgres 超级用户（默认 `llm_gateway`），同时作为 `llm_gateway` 与 `bifrost` 两库所有者。 |
| `POSTGRES_PASSWORD` | 是 | Postgres 密码；请同步更新两个 DSN 中的密码（特殊字符需 URL 编码）。 |
| `LLM_GATEWAY_DB_DSN` | 是 | 控制面连接 `llm_gateway` 库的可写 DSN，主机名使用容器服务名 `postgres`。 |
| `LLM_GATEWAY_BIFROST_LOGS_DSN` | 是 | 控制面只读查询 `bifrost` 库日志的 DSN。 |
| `LLM_GATEWAY_JWT_ACCESS_SECRET` | 是 | 管理员 Access Token 签名密钥，≥ 32 字节随机串。 |
| `LLM_GATEWAY_JWT_REFRESH_SECRET` | 是 | Refresh Session 签名密钥，≥ 32 字节随机串。 |
| `LLM_GATEWAY_MASTER_KEY` | 是 | AES-256-GCM 主密钥（32 字节 hex/base64），用于加密上游 Provider API Key 与 Bifrost 节点管理员密码。 |
| `LLM_GATEWAY_ADMIN_USERNAME` | 是 | 首次启动时引导创建的控制面管理员用户名（默认 `admin`）。 |
| `LLM_GATEWAY_ADMIN_PASSWORD` | 是 | 首次启动时引导创建的控制面管理员密码。 |
| `BIFROST_ENCRYPTION_KEY` | 是 | Bifrost 配置 `config.json` 通过 `env.BIFROST_ENCRYPTION_KEY` 引用。 |
| `BIFROST_ADMIN_USERNAME` | 是 | Bifrost 管理 API 管理员用户名（默认 `admin`）；控制面通过 `Bearer base64(user:pass)` 调用。 |
| `BIFROST_ADMIN_PASSWORD` | 是 | Bifrost 管理 API 管理员密码，启动时由 Bifrost 自动 bcrypt 哈希入库。 |
| `LLM_GATEWAY_DEFAULT_NODE_NAME` | 否 | 首次启动自动注册的默认主节点名称（默认 `primary`）。 |
| `LLM_GATEWAY_DEFAULT_NODE_URL` | 否 | 默认主节点内部地址（默认 `http://bifrost:8080`）。 |
| `LLM_GATEWAY_WEB_PORT` | 否 | Portal 宿主机端口，默认 `18080`。 |
| `LLM_GATEWAY_GATEWAY_PORT` | 否 | Bifrost 宿主机端口，默认 `18081`。 |
| `LLM_GATEWAY_LOG_BODY_RETENTION_DAYS` | 否 | 日志请求/响应体列保留天数，默认 `14`；仅清理重型 prompt/response body 列，用量/成本/延迟指标永久保留；设为 `0` 关闭清理。 |
| `LLM_GATEWAY_CAS_BACKEND` | 否 | 消息级 CAS 存储后端：`fs`（默认，本地磁盘 `/app/blobs`）、`s3`（MinIO/S3 多节点）或 `off`/`disabled`（关闭）。 |
| `LLM_GATEWAY_CAS_DIR` | 否 | `fs` 后端根目录，默认 `/app/blobs`（由 `blobs_data` 卷或 `/data/llm-gateway/blobs` 绑定挂载提供）。 |
| `LLM_GATEWAY_CAS_LRU_SIZE` | 否 | 每进程分片内存 LRU 容量（缓存 SHA-256 数量），默认 `262144`。 |
| `LLM_GATEWAY_CAS_TOUCH_INTERVAL_HOURS` | 否 | 已缓存 blob 的 `mtime` 刷新最小间隔（小时），默认 `12`。 |
| `LLM_GATEWAY_CAS_INLINE_THRESHOLD_BYTES` | 否 | 单 blob 字段小于该字节数时保留在 PostgreSQL 行内，默认 `4096`。 |
| `LLM_GATEWAY_CAS_IMAGE_MIN_BYTES` | 否 | Base64 字符串被提取为独立二进制 blob 的最小长度，默认 `8192`。 |
| `LLM_GATEWAY_CAS_S3_*` | 否 | 仅 `BACKEND=s3` 时使用：`ENDPOINT` / `BUCKET` / `REGION`（默认 `us-east-1`）/ `PREFIX`（默认 `log-blobs`）/ `ACCESS_KEY` / `SECRET_KEY` / `PATH_STYLE`（默认 `true`）。 |
| `LLM_GATEWAY_BLOBS_VOLUME` | 否 | 命名卷 `blobs_data` 名称，默认 `llm_gateway_blobs_data`。 |

安全提示：

- `.env` 已在 `.gitignore` 中忽略，**严禁提交真实密钥**；生产环境建议使用 Docker secrets 或外部密钥管理系统注入。
- `POSTGRES_PASSWORD` 不要包含未 URL 编码的 `@ : / # ?` 等字符，否则需改写 DSN。
- 宿主机默认只暴露 `portal` 与 `bifrost`；Postgres 5432、Backend 8090、Mock LLM 18091 均不绑定宿主机端口，避免与本地服务冲突。
- 生产环境若不需要外部直连 Bifrost，可将 `bifrost.ports` 改为 `127.0.0.1:${LLM_GATEWAY_GATEWAY_PORT:-18081}:8080` 或删除该映射，只保留 Portal 入口。

---

## 3. 启动与停止

```bash
# 构建镜像并等待所有容器 healthcheck 通过
docker compose up -d --build --wait

# 仅重建自定义 Bifrost CAS 镜像与控制面 Backend（国内构建机指定 Go 代理）
docker compose build --build-arg GOPROXY=https://goproxy.cn,direct bifrost backend

# 查看状态与健康检查
docker compose ps

# 跟踪日志
docker compose logs -f backend bifrost portal

# 停止（保留数据卷）
docker compose down
```

启动后访问：

- 管理后台：`http://localhost:18080`
- 控制面健康检查：`http://localhost:18080/healthz`、`http://localhost:18080/readyz`
- Bifrost 直连数据面：`http://localhost:18081`（`GET /health` 免鉴权；`/v1/*` 推理需携带 Virtual Key）

### 3.1 数据库初始化

PostgreSQL 首次初始化（数据卷为空）时执行 `deploy/postgres/init-databases.sql`：

1. 由 `POSTGRES_DB=llm_gateway` 创建控制面默认库 `llm_gateway`；
2. 脚本幂等创建 UTF8 编码的 `bifrost` 库，供 Bifrost OSS 的 `config_store` 与 `logs_store` 使用，实现控制面业务表与网关表逻辑隔离。

注意：初始化脚本只在 `postgres_data` 卷首次创建时执行。若需要重新初始化，先 `docker compose down -v`（会删除全部数据，请先备份）。

### 3.2 Bifrost 配置与挂载说明

- 配置文件位于 `deploy/bifrost/config.json`，只读挂载到容器 `/app/data/config.json:ro`；
- 同时使用命名卷 `bifrost_data:/app/data`，保证 `/app/data` 目录本身对 Bifrost 运行用户可写（Bifrost 启动时需要在该目录写入/维护本地状态与日志目录），避免把整个 `/app/data` 设为只读导致启动报错；
- 配置中的敏感字段全部使用 `env.BIFROST_*` 引用，由 Compose 环境变量注入，不落盘明文；
- `config_store` 与 `logs_store` 均指向 `bifrost` 库，`logs_store.writer` 使用 `500ms / max 100` 批量写入以缩短日志落库延迟。

### 3.3 SQL 迁移

Backend 默认在启动时自动执行版本化嵌入式 SQL 迁移（幂等）。也可单独执行迁移（例如变更发布前预检）：

```bash
docker compose run --rm backend -migrate-only
```

`Dockerfile.backend` 的 `ENTRYPOINT ["/app/llm-gateway-server"]` 支持直接追加 `-migrate-only` 参数；该命令不会启动 HTTP 服务，迁移完成后退出。若只需执行一次且不希望重启依赖，可配合 `--no-deps`（需确保 `postgres` 已就绪）。

### 3.3.1 旧日志 CAS 回填（Legacy Backfill）

已有历史 `bifrost.logs` 行仍为未压缩的原始 JSON。升级到 Scheme C 后，在业务低峰执行一次性回填，将旧行改写为 `_cas_v1` 清单并把消息/图片 blob 写入共享存储（`LLM_GATEWAY_CAS_*` 需与 `bifrost`、`backend` 一致）：

```bash
docker compose run --rm --no-deps backend -backfill-cas
```

`--no-deps` 避免重启依赖服务，前提是 `postgres` 与 `bifrost` 已就绪且 `/app/blobs`（或 S3）可写。回填幂等，可重复执行；执行前建议备份 `bifrost` 库。

### 3.4 日志与 PostgreSQL 专用数据盘（Dedicated Data Disk for Logs / PostgreSQL Storage）

生产环境建议将 Postgres 与 Bifrost 数据落到独立数据盘（例如云主机挂载的 `/dev/vdb` → `/data`），避免系统盘被日志与数据库写满。默认 `docker-compose.yml` 仍使用命名卷 `postgres_data` / `bifrost_data`，无需改动；需要独立磁盘时通过 `docker-compose.override.yml` 覆盖挂载即可。

1. 格式化并挂载数据盘（仅首次执行，注意 `/dev/vdb` 按实际设备名替换）：

   ```bash
   mkfs.ext4 /dev/vdb
   mkdir -p /data
   blkid /dev/vdb    # 记录 UUID
   echo 'UUID=<uuid> /data ext4 defaults,noatime 0 2' >> /etc/fstab
   mount -a && df -h /data
   ```

2. 创建数据目录并授予容器写权限：

   ```bash
   mkdir -p /data/llm-gateway/postgres /data/llm-gateway/bifrost /data/llm-gateway/blobs
   # Postgres 容器以 uid 70 运行，需自行 chown 数据目录；Bifrost 需对 /app/data 可写
   chown -R 70:70 /data/llm-gateway/postgres
   chmod 0775 /data/llm-gateway/bifrost
   # CAS blob 目录同时被 bifrost 与 backend 读写/GC（均以 1000:0 运行，见 docs/CAS_STORAGE.md §6）
   chown 1000:0 /data/llm-gateway/blobs
   chmod 0775 /data/llm-gateway/blobs
   ```

3. 在仓库根目录创建 `docker-compose.override.yml`，把默认命名卷替换为绑定挂载：

   ```yaml
   services:
     postgres:
       volumes:
         - /data/llm-gateway/postgres:/var/lib/postgresql/data
         - ./deploy/postgres/init-databases.sql:/docker-entrypoint-initdb.d/10-init-databases.sql:ro
     bifrost:
       volumes:
         - /data/llm-gateway/bifrost:/app/data
         - /data/llm-gateway/blobs:/app/blobs
         - ./deploy/bifrost/config.json:/app/data/config.json:ro
     backend:
       volumes:
         - /data/llm-gateway/blobs:/app/blobs
   ```

4. 若从已有命名卷迁移数据：先 `docker compose down`，将旧卷内容复制到新目录（如 `docker run --rm -v llm_gateway_postgres_data:/from -v /data/llm-gateway/postgres:/to alpine sh -c 'cp -av /from/. /to/'`，Bifrost 卷同理），再执行 `docker compose up -d --wait` 并确认 `docker compose ps` 全部健康。

日志体清理由 `LLM_GATEWAY_LOG_BODY_RETENTION_DAYS` 控制（默认 `14`）：

- 仅清理超过 N 天的重型 prompt/response body 列（如 `messages` / `rawRequest` / 响应体），用量、成本、延迟等统计指标永久保留；
- 设为 `0` 关闭清理，数据无限保留；调大/调小后重启 `backend` 生效；
- 即使启用清理，仍建议为 `/data` 设置磁盘与表空间监控。
- CAS blob 的过期回收由 `backend` 的 `PruneLogBodies` 周期性执行：清理超过保留期的行并调用 `BlobStore.SweepExpired` 删除 `mtime` 早于截止时间的 blob；`/data/llm-gateway/blobs` 需与 `bifrost`、`backend` 共享可写权限（`1000:0`，`0775`）。

---

## 4. 生产环境 TLS / 反向代理建议

容器内的 Nginx 面向内网提供 HTTP 80。生产环境建议在 Portal 前再叠加 TLS 终止层：

1. **首选外部 TLS 代理 / 云负载均衡**（Caddy、Traefik、Nginx Ingress 或云 LB）→ 转发到 `portal:80`（或宿主机 `${LLM_GATEWAY_WEB_PORT}`）。
   - 将 `bifrost.ports` 改为仅 `127.0.0.1` 绑定或直接不发布，统一从 `https://<domain>/v1/*`、`/anthropic/*` 进入。
   - 强制 HTTPS 与 HSTS，仅暴露 80（跳转 443）与 443。
2. **或在 Portal Nginx 直接终止 TLS**：在 `deploy/nginx/default.conf` 中新增 443 server 块、挂载证书与私钥（只读），并将 80 重定向至 443；同时在 `Dockerfile.frontend` 中发布 443 端口。
3. **流式推理注意事项**：反向代理必须保持 HTTP/1.1、关闭响应缓冲、将读超时提高至 ≥ 300s，并透传 `Authorization` / `x-api-key` / `x-bf-vk` 与 `X-Request-ID`。仓库内 `deploy/nginx/default.conf` 已对 `/v1/`、`/anthropic/` 按要求配置。
4. **SSE 与长上下文**：不要在 TLS 层启用压缩或缓冲 SSE 流，避免 Claude Code / OpenCode 的流式输出被整包阻塞。
5. **数据库与密钥**：Postgres 端口永不暴露公网；定期 `docker compose exec postgres pg_dump -U "$POSTGRES_USER" ...` 备份 `llm_gateway` 与 `bifrost` 两库；轮换 `.env` 中密钥后重启相关服务。
6. **日志与审计导出**：`/api/v1/logs/export` 已关闭 Nginx `proxy_buffering`；如前置代理支持，保持同样设置以支持大流量流式导出。

---

## 5. 多节点 Bifrost 扩容说明

llm-gateway 控制面将每台 Bifrost OSS 视为独立数据面节点，通过 `gateway_nodes` 表管理与 Reconcile Worker 向所有活跃节点幂等下发 Provider、Team 与 Virtual Key 的最终生效模型并集。扩容步骤如下：

1. 在 `docker-compose.override.yml` 中增加第二个节点（或复制 compose 服务定义），使用不同服务名/容器名/数据卷，例如：

   ```yaml
   services:
     bifrost-2:
       image: llm-gateway-bifrost:2.9.2-cas
       container_name: llm-gateway-bifrost-2
       restart: unless-stopped
       depends_on:
         postgres:
           condition: service_healthy
       environment:
         APP_DIR: /app/data
         APP_PORT: "8080"
         APP_HOST: "0.0.0.0"
         BIFROST_ENCRYPTION_KEY: ${BIFROST_ENCRYPTION_KEY}
         BIFROST_ADMIN_USERNAME: ${BIFROST_ADMIN_USERNAME:-admin}
         BIFROST_ADMIN_PASSWORD: ${BIFROST_ADMIN_PASSWORD}
         BIFROST_PG_HOST: postgres
         BIFROST_PG_PORT: "5432"
         BIFROST_PG_USER: ${POSTGRES_USER:-llm_gateway}
         BIFROST_PG_PASSWORD: ${POSTGRES_PASSWORD}
         BIFROST_PG_DB: bifrost
         LLM_GATEWAY_CAS_BACKEND: ${LLM_GATEWAY_CAS_BACKEND:-s3}
         LLM_GATEWAY_CAS_DIR: ${LLM_GATEWAY_CAS_DIR:-/app/blobs}
         LLM_GATEWAY_CAS_S3_ENDPOINT: ${LLM_GATEWAY_CAS_S3_ENDPOINT:-}
         LLM_GATEWAY_CAS_S3_BUCKET: ${LLM_GATEWAY_CAS_S3_BUCKET:-}
         LLM_GATEWAY_CAS_S3_REGION: ${LLM_GATEWAY_CAS_S3_REGION:-us-east-1}
         LLM_GATEWAY_CAS_S3_PREFIX: ${LLM_GATEWAY_CAS_S3_PREFIX:-log-blobs}
         LLM_GATEWAY_CAS_S3_ACCESS_KEY: ${LLM_GATEWAY_CAS_S3_ACCESS_KEY:-}
         LLM_GATEWAY_CAS_S3_SECRET_KEY: ${LLM_GATEWAY_CAS_S3_SECRET_KEY:-}
         LLM_GATEWAY_CAS_S3_PATH_STYLE: ${LLM_GATEWAY_CAS_S3_PATH_STYLE:-true}
       volumes:
         - bifrost_2_data:/app/data
         - ./deploy/bifrost/config.json:/app/data/config.json:ro
       expose:
         - "8080"
       healthcheck:
         test: ["CMD-SHELL", "wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1"]
         interval: 10s
         timeout: 5s
         retries: 12
         start_period: 30s
       mem_limit: "1g"
       networks:
         - llm_gateway_net

   volumes:
     bifrost_2_data:
       name: llm_gateway_bifrost_data_2
   ```

2. 启动新节点后，在管理后台「网关节点」中新增节点：`baseUrl: http://bifrost-2:8080`，填写相同的 `BIFROST_ADMIN_USERNAME` / `BIFROST_ADMIN_PASSWORD`，非主节点请保持 `isPrimary=false`、`isActive=true`。
3. 控制面会在后续策略变更时扇出同步到所有活跃节点；也可在节点页触发「健康检查」与「Reconcile」执行全量对账，修复离线恢复节点上的配置漂移。
4. 若需让推理流量分摊到多台 Bifrost，可在 `deploy/nginx/default.conf` 的 `upstream llm_gateway_bifrost` 中添加 `server bifrost-2:8080;`（或由前置负载均衡分别转发 `/v1/`、`/anthropic/`），再重载 Portal 容器。
5. 多节点建议：每个节点使用独立 `bifrost_data` 卷；节点间保持镜像版本一致（固定使用自定义 `llm-gateway-bifrost:2.9.2-cas`，禁止使用浮动最新标签或回退到未带 CAS 的官方镜像）。
6. **10,000 用户多节点扩容（S3/MinIO 共享 Blob 存储）**：单机 `LLM_GATEWAY_CAS_BACKEND=fs` 仅适用于单节点共享本地 `/app/blobs`。多节点部署时，每个节点不能依赖本地磁盘上的 blob，必须统一切换到共享对象存储：
   - 部署 MinIO 或云 S3，创建 bucket（如 `llm-gateway-blobs`），并在 `.env` 中设置 `LLM_GATEWAY_CAS_BACKEND=s3` 及 `LLM_GATEWAY_CAS_S3_ENDPOINT` / `BUCKET` / `REGION` / `PREFIX` / `ACCESS_KEY` / `SECRET_KEY` / `PATH_STYLE`；
   - `bifrost`（含所有 `bifrost-2` 等新增节点）与 `backend` 必须使用完全相同的 `LLM_GATEWAY_CAS_*` 配置，才能互相读取与回收 blob；
   - 切换 `fs` → `s3` 属于存储后端变更：建议在停机窗口清空/禁用旧本地 blob 并重新执行一次 `-backfill-cas`（幂等），或保留旧 `/app/blobs` 只读供排查，切勿让部分节点仍指向本地盘；
   - 共享 Postgres 与 S3 后，可横向扩展 Bifrost 节点数，控制面继续通过 `gateway_nodes` 与管理 API 向所有节点幂等扇出配置。

---

## 6. 自动化端到端冒烟测试

全栈就绪并完成 `.env` 配置后执行：

```bash
# Linux / macOS / Git Bash
./scripts/e2e-smoke.sh

# 或直接调用（跨 Linux / Windows，仅依赖 Python 3 标准库）
python scripts/e2e_smoke.py
```

脚本会自动读取仓库根目录 `.env`（已存在的进程环境变量优先），默认访问 `http://127.0.0.1:${LLM_GATEWAY_WEB_PORT}` 与 `http://127.0.0.1:${LLM_GATEWAY_GATEWAY_PORT}`。可用环境变量覆盖：

| 变量 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `LLM_GATEWAY_BASE_URL` | `http://127.0.0.1:${LLM_GATEWAY_WEB_PORT}` | Portal 入口地址。 |
| `LLM_GATEWAY_GATEWAY_URL` | `http://127.0.0.1:${LLM_GATEWAY_GATEWAY_PORT}` | Bifrost 直连地址。 |
| `LLM_GATEWAY_ADMIN_USERNAME` / `LLM_GATEWAY_ADMIN_PASSWORD` | 来自 `.env` | 管理员登录凭证。 |
| `E2E_HEALTH_TIMEOUT` | `60` | 健康检查等待秒数。 |
| `E2E_SYNC_TIMEOUT` | `90` | 控制面到 Bifrost 同步生效等待秒数。 |

脚本验证的完整闭环（任一步失败都会打印详情并以非零退出码退出）：

1. `GET /healthz`、`GET /readyz`、Bifrost `GET /health`；
2. 管理员登录 `POST /api/v1/auth/login` 与 `GET /api/v1/auth/me`；
3. 幂等创建/复用 `mock-openai` Provider（`baseUrl=http://mock-llm:18091`、`allowPrivateNetwork=true`）及 `model-a/b/c/d`；
4. 创建模型包 `pkg-rd = [model-a, model-b]`；
5. 创建团队 `team-rd` 并绑定 `pkg-rd`；
6. 创建人员 `zhangsan`、`lisi` 及 Virtual Key `zhangsan-key`、`lisi-key`，验证一次性 `plaintextKey` 返回且 `GET /api/v1/keys/{id}` 不回显明文；
7. 数据面验证：两人调用 `mock-openai/model-a`、`model-b` 返回 200，调用 `model-c` 返回 403；
8. 为 `zhangsan-key` 单独追加 `model-c`：zhangsan 调 a/b/c 均 200，lisi 调 c 仍 403；
9. 动态更新 `pkg-rd = [model-a, model-d]`：lisi 的 a/d 200、b/c 403；zhangsan 的 a/d/c 200（个人额外模型未丢失）、b 403；
10. 超长 system prompt 非流式请求 + 经 Portal 的 SSE 流式请求，静置 2 秒后校验：
    - `GET /api/v1/usage/overview` 与 `GET /api/v1/usage/breakdown?groupBy=key` 正确聚合请求数及 `inputTokens` / `cachedTokens` / `outputTokens`（`cachedTokens > 0`）；
    - `GET /api/v1/logs?keyId=...` 过滤准确且不含 `messages` / `rawRequest` 等大字段；
    - `GET /api/v1/logs/{id}` 能展开 `systemBlocks`、`messages`、`responseMessage`；
    - `GET /api/v1/logs/export?format=ndjson` 返回有效 NDJSON，包含 `key_alias`、`team_id`、`message_fingerprint`。

脚本可重复执行：Provider / 模型 / 模型包 / 团队 / 人员 / Key 均按名称或别名幂等复用，复用已有 Key 时会重新轮换生成新的明文 Key 以继续验证。

---

## 7. 排障清单

- **`docker compose up` 提示环境变量缺失**：确认已在仓库根目录执行 `cp .env.example .env` 并填好所有必填项；Compose 对缺失密钥使用 `${VAR:?}` 直接报错。
- **查看某容器为何不健康**：
  ```bash
  docker compose ps
  docker compose logs --tail=200 <service>
  docker compose exec <service> wget -qO- http://127.0.0.1:<port>/<health-path>
  ```
- **400/500 端口被占用**：修改 `.env` 中 `LLM_GATEWAY_WEB_PORT` / `LLM_GATEWAY_GATEWAY_PORT`；确认宿主 5432/8080/8090/18091 不被本栈默认占用。
- **`/readyz` 返回 `bifrostLogsDb` 异常**：确认 `bifrost` 数据库已由初始化脚本创建（首次启动卷为空才会执行），并核对 `LLM_GATEWAY_BIFROST_LOGS_DSN` 指向 `.../bifrost`；若曾用旧卷启动，可 `docker compose logs postgres` 查看 `init-databases.sql` 输出。
- **Bifrost 启动报 `/app/data is not writable`**：确认未把整个 `/app/data` 设为只读，并且命名卷 `bifrost_data` 已挂载；不要删除该卷挂载只保留 `config.json` 单文件挂载。
- **Bifrost 健康检查失败**：`docker compose logs bifrost` 检查 `BIFROST_PG_*`、数据库存在性及 `config.json` 语法；`config.json` 中的 `env.*` 变量必须全部在容器环境中提供。
- **推理返回 401/403**：
  - 401 通常为 Virtual Key 无效或未携带 `Authorization: Bearer sk-bf-...`；
  - 403 表示模型/Provider 被策略拦截，先确认控制面同步任务完成（`GET /api/v1/sync-tasks` 或节点 Reconcile），或等待几秒后重试；`e2e_smoke.py` 已内置同步等待轮询。
- **403 后立刻查用量/日志为空**：Bifrost `logs_store` 异步批量写入（500ms），请等待 1–2 秒；确认 `bifrost.logs` 表有数据。
- **`cachedTokens` 为 0**：确认请求包含足够长的 system prompt（≥ 300 字符）或 `cache_control` 标记；Mock LLM 在高缓存场景返回约 80% 的 `prompt_tokens_details.cached_tokens`，Bifrost 需正确透传/记录。
- **日志列表响应急慢或包含大字段**：检查后端是否误投影 `input_history` / `raw_request` 等大列；`e2e_smoke.py` 会静态校验列表字段集合。
- **SSE 流式请求卡住或一次性返回**：检查 Nginx `/v1/` 配置的 `proxy_http_version 1.1`、`proxy_set_header Connection ""`、`proxy_buffering off`、`proxy_read_timeout 300s` 是否生效；前置代理也需关闭缓冲。
- **Windows 下 `python3` 不可用**：使用 `python scripts/e2e_smoke.py` 或 Git Bash 中执行 `./scripts/e2e-smoke.sh`（脚本会自动回退到 `python`）。
- **需要清理全部数据重新开始**：`docker compose down -v`（会删除 `postgres_data`、`bifrost_data`，操作前先备份）。
