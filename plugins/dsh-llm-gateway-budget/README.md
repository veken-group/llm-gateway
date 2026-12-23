# llm-gateway 预算余量 · DeepSeek Harness

在 Web 和 Desktop 侧栏查看实际可用余额与微型趋势折线。点击卡片或折叠栏的钱包图标，可查看四联 KPI 迷你趋势图（总 Token 消耗、上下文缓存命中率、总推理请求数、累计费用与 P95 延迟，支持近 24 小时 / 本期切换及悬停查看分桶明细），以及个人与团队预算和重置时间。按 Esc 或点击对话框外部关闭。

## 安装

需要提供 [§3.13 自助预算接口](../../docs/CONTRACT.md) 的 llm-gateway 门户，以及 DSH 0.1.7-rc.1 对应的连接和槽位接口。包内已有构建产物。按需为两个独立配置安装，在本目录执行以下命令。

```powershell
.\scripts\install.ps1 web
.\scripts\install.ps1 desktop
```

macOS / Linux 可执行 `sh scripts/install.sh web` 或 `sh scripts/install.sh desktop`。也可在设置 → 插件 → 安装中输入主机上的插件绝对路径。重启对应的 `dsh web` 或 `dsh desktop`。若使用链接安装，请保留目录。无需运行 npm install。

Desktop 0.3.0-rc.4 使用独立的 `desktop` 配置。更新本地插件后请完全退出并重启 Desktop，若安装的是副本，请先在该配置中更新插件。设置 → llm-gateway 预算会显示来源、地址和凭据引用名。若显示“接口未部署”，请检查 llm-gateway 后端与 Nginx 是否已部署预算接口。

## 使用和配置

1. 默认仅探测 `llm-pi-ai` 中 `baseURL` 与 `http://122.247.168.188:18080/v1` 规范化后相同的提供商。多个匹配时优先 `agent-default-model`。先用 `apiKeyEnv` 查 DSH 凭据和主机环境变量，再查 `llm-pi-ai/<provider>` 记录。只向提供商自己的地址发送其密钥。候选列表用 ✓ 标出匹配项，匹配不代表接口验证通过。清空“自动匹配模型 URL”允许尝试所有提供商，指定提供商或手动绑定地址和凭据可跳过规则。弹窗切换仅对当前客户端生效，持久选择请到设置 → llm-gateway 预算。
2. 手动添加时填写可信门户地址（例如 `https://gateway.example.org/v1`）和专用凭据名（例如 `LLM_GATEWAY_API_KEY`），输入 Virtual Key，点击“更新 DSH 凭据”，再测试连接和保存设置。更新会立即写入 DSH 凭据库，即使尚未保存设置。请勿复用其他业务的凭据名。仅在可信本机或 HTTPS 会话中输入密钥。HTTP 明文链路不保护密钥。
3. 使用已有凭据时，地址和引用须与已有提供商、主机插件配置或本次新写入的凭据绑定一致。也可以在启动 DSH 的主机环境配对设置 `LLM_GATEWAY_BASE_URL` 与 `LLM_GATEWAY_API_KEY`，在界面填写对应地址和变量名。禁止从客户端把任意主机变量转发到新地址。单独填写地址或引用只筛选已有路由。配置只读时可以查看和测试。
4. 地址末尾的 `/v1`、`/api/v1`、`/anthropic` 和 `/anthropic/v1` 会去除。优先请求 `/api/v1/self/budget`，遇到 404、成功响应缺少 JSON 类型或返回 HTML 时回退到 `/v1/self/budget`。不会跟随重定向。401/403 请检查密钥。两条路径均返回 404 或网页时提示“接口未部署”，请核对反代和后端版本。JSON 不符合预算契约时提示“响应异常”。失败缓存 5 分钟，手动刷新和测试可绕过。标记为上次成功的数据可能已过期。
5. 余额取两个有限预算中剩余较少的一方。两个周期可能不同，近期用量只统计当前密钥。来源 unavailable 表示无法确认用量。日志估算费用可能与预算计费不同。货币符号仅改变显示，不换算金额。

| 配置 / Setting | 默认 / Default | 含义 / Meaning |
| --- | --- | --- |
| matchBaseUrl | `http://122.247.168.188:18080/v1` | 自动匹配模型 URL，留空允许全部 / Match one normalized URL, empty allows all |
| provider | 空 / empty | 固定路由 / Pin a provider |
| baseUrl | 空 / empty | 可信门户 / Trusted portal |
| apiKeyEnv | 空 / empty | 凭据引用名 / Reference name only |
| pollIntervalSec | 60 | 0 手动，其他 15–3600 秒 / 0 manual, otherwise 15–3600 s |
| warnThresholdPct | 75 | 警告 / Warning 1–99% |
| criticalThresholdPct | 90 | 严重 / Critical 1–100% |
| currencySymbol | 空 / empty | 服务端符号，兜底 ¥ / Server symbol, then ¥ |

## English setup

From this directory install into each desired profile. The scripts above pass the absolute package path to the same CLI. Settings → Plugins → Install also accepts an absolute path on the host. Restart the corresponding Web or Desktop profile. Keep the directory in place for linked installs.

```sh
dsh plugin --profile web add "$PWD"
dsh plugin --profile desktop add "$PWD"
```

Open the sidebar wallet for the effective balance, separate key and team windows, current key usage and the last 24 hours. The smaller finite balance wins. Unavailable usage and stale snapshots are flagged. The dialog selector is temporary. Settings → llm-gateway Budget saves a preferred provider, thresholds and polling. Auto-detection filters by normalized model URL first (clear matchBaseUrl to allow all), prioritizes the default among matches and sends each provider's own credential only to that provider. Candidates may include unsupported providers.

For a new manual connection enter a trusted HTTPS portal URL and a dedicated credential name, then use **Update DSH credential**, **Test connection** and **Save settings**. Updating a key immediately changes the official DSH store. Never put the key in YAML. Use a trusted local or HTTPS DSH session. Existing references must match a configured provider or host plugin URL and reference pair. Alternatively set both LLM_GATEWAY_BASE_URL and LLM_GATEWAY_API_KEY in the host environment and enter that URL and reference name. UNTRUSTED_SOURCE rejects rebinding an existing secret to another endpoint. A read-only profile cannot save changes.

The Host probes the portal first, retries the bare endpoint on 404 or a successful HTML or non-JSON response, rejects redirects and times out after 5 seconds per source. Manual refresh bypasses the five-minute negative cache. Polling pauses in hidden tabs. Period cost is an estimate and may differ from billed spend.

## 开发与验证 / Development

```sh
node build.mjs
node --test
```

Node 24, no dependency installation. Set DSH_ROOT to the installed @deepseek-ai/dsh package directory outside the default Windows npm layout. Runtime tests skip when absent. DSH's API gateway owns the sole /api interceptor in 0.1.7-rc.1. Five exact POST routes share the authenticated Web/Desktop dispatcher and return DSH RPC envelopes. Only React and ReactDOM are required by the client factory. Tests use isolated contexts and synthetic data. They do not install the plugin or verify live account balances.
