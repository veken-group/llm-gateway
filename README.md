# llm-gateway — 企业级算力网关管理平台

基于 **路线 B（Go 自研薄控制面 + Bifrost OSS v2.9.2 数据面）** 的企业级 AI 算力网关治理与可观测平台。

## 核心架构
- **控制面 (`backend/`)**：Go 1.26 (`GOEXPERIMENT=jsonv2`) + `github.com/ronannnn/infra` + Chi + GORM + PostgreSQL 17
- **数据面 (`Bifrost OSS v2.9.2`)**：OpenAI (`/v1/chat/completions`, `/v1/responses`) 与 Anthropic (`/anthropic/v1/messages`, `/v1/messages`) 协议转发、Virtual Key 鉴权与拦截、流量日志采集
- **管理后台 (`frontend/`)**：Nuxt 4 + `@nuxt/ui` v4 + `v-nuxt-ui` + `@tanstack/charts`
- **容器编排 (`deploy/` + `docker-compose.yml`)**：一键拉起 PostgreSQL、Bifrost OSS、Go Backend、Nginx/Frontend 与零费用 Mock 上游 LLM

## 文档导航
- [DeepSeek Harness 预算插件](plugins/dsh-llm-gateway-budget/README.md) — 在 Web 和 Desktop 侧栏查看个人与团队预算及近期用量。
- [架构设计](docs/ARCHITECTURE.md)
- [接口与数据契约](docs/CONTRACT.md)
- [部署指南](deploy/README.md)
- [验收报告](docs/ACCEPTANCE.md)

## 目录分工
- `docs/` — 架构设计、契约文档与验收报告
- `backend/` — Go 控制面服务、SQL 迁移、并集权限计算引擎、`BifrostAdapter` 与同步 Worker
- `frontend/` — Nuxt 4 + `v-nuxt-ui` 管理后台
- `plugins/` — DeepSeek Harness 插件（`dsh-llm-gateway-budget`）
- `deploy/` & `scripts/` — Docker / Nginx / Bifrost 配置、Mock 上游 LLM 与端到端验收脚本
