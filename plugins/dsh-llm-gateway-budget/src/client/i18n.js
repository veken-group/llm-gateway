const labels = {
  matchBaseUrl:['自动匹配模型 URL','Auto-match model URL'],
  matchHelp:['清空后会尝试所有提供商。手动选择来源可跳过匹配。','Clear to try all providers. Selecting a source overrides the rule.'],
  endpoint:['接口未部署','No API'], noMatch:['未匹配网关','No match'], noKey:['未配置密钥','No key'],
  auth:['密钥无效','Auth error'], offline:['连接失败','Offline'], badData:['响应异常','Bad data'], failed:['查询失败','Error'],
  endpointHelp:['已自动匹配该网关与密钥，但目标服务端尚未部署 /api/v1/self/budget 接口（请更新部署 llm-gateway 后端与 Nginx）。','Matched provider and key, but the server does not expose /api/v1/self/budget yet (redeploy llm-gateway backend & Nginx).'],
  noMatchHelp:['未在模型配置中找到 URL 匹配自动规则的提供商，请检查模型设置或修改下方匹配 URL。','No configured model provider matches the auto-match URL. Check Models settings or update the match URL below.'],
  noKeyHelp:['已匹配目标提供商，但未读取到对应的 API Key，请在“模型”设置中配置该提供商密钥。','Matched the provider, but no API key is configured for it in Models settings.'],
  authHelp:['网关拒绝了该密钥（401/403），请确认配置的是完整有效的 llm-gateway Virtual Key。','Gateway rejected the key (401/403). Verify the configured llm-gateway Virtual Key.'],
  offlineHelp:['请检查网关地址和网络连接后重试。','Check the gateway URL and network connection, then retry.'],
  badDataHelp:['预算数据格式异常，请检查服务端接口版本。','Unexpected budget response. Check the server API version.'],
  nav:['llm-gateway 预算','llm-gateway Budget'], title:['预算余量','Budget'], remaining:['剩余额度','Remaining'], used:['已用','Used'], unlimited:['不限','Unlimited'],
  team:['受团队预算限制','Team limited'], personal:['个人密钥','Personal key'], group:['团队','Team'],
  refresh:['刷新','Refresh'],close:['关闭','Close'], reset:['重置','Reset'],due:['等待重置','Reset pending'],
  days:['天后','d left'],hours:['小时后','h left'],minutes:['分钟后','m left'],
  period:['本期密钥用量','Key this period'],last24h:['过去 24 小时','Last 24 hours'],
  trends:['推理用量趋势','Usage trends'],range24h:['近 24 小时','Last 24h'],rangePeriod:['本期','This period'],
  kpiTokens:['总 Token 消耗','Total Tokens'],kpiCache:['上下文缓存命中率','Prompt Cache Hit Rate'],
  kpiCacheHint:['命中缓存 / 总提示词输入 Token','Cached read / total prompt tokens'],
  kpiRequests:['总推理请求数','Inference Requests'],kpiCost:['累计费用与 P95 延迟','Total Cost & P95 Latency'],
  ok:['成功','OK'],err:['失败','Err'],reqsShort:['次请求','reqs'],
  requests:['请求','Requests'], outcome:['成功 / 失败','Success / error'],cost:['估算费用','Est. cost'],
  tokens:['总 Token','Total tokens'], breakdown:['输入 / 缓存 / 输出','Input / cached / output'],hit:['缓存命中率','Cache hit rate'],
  setup:['请在设置 → llm-gateway 预算中选择来源或填写地址和凭据名。','Open Settings → llm-gateway Budget to select a source or enter a URL and credential name.'],
  stale:['上次成功数据','Last successful snapshot'],unknown:['用量数据不可用','Usage unavailable'],loading:['正在读取…','Loading…'],
  auto:['自动发现','Auto-detect'],provider:['连接来源','Source'],baseUrl:['门户 / 网关地址','Portal / gateway URL'],
  apiKeyEnv:['凭据名 / 环境变量名','Credential / environment name'],pollIntervalSec:['轮询秒数（0 为手动）','Poll seconds (0 manual)'],
  warnThresholdPct:['警告阈值 %','Warning %'],criticalThresholdPct:['严重阈值 %','Critical %'],currencySymbol:['货币符号','Currency symbol'],
  credential:['更新 DSH 凭据','Update DSH credential'],save:['保存设置','Save settings'],test:['测试连接','Test connection'],
  saved:['已保存','Saved'],readOnly:['配置只读','Read-only profile'],display:['显示与刷新','Display & refresh'],
  manual:['手动连接需同时填写两项，优先于自动发现。仅使用可信地址。','Fill both fields to override discovery. Use only trusted URLs.'],
  trust:['请先在此地址下更新专用 DSH 凭据，或在主机配置地址与凭据名。','Update a dedicated DSH credential for this URL first, or bind both fields on the host.'],
  advice:['检查地址、凭据和接口权限。','Check the URL, credential and API access.'], exceeded:['预算已用尽','Budget exhausted'],
  limit:['上限','Limit'], updated:['更新于','Updated'],cycle:['周期','Cycle'], unavailable:['未配置','Not configured']
}
const errors = {ENDPOINT_NOT_FOUND:'endpoint',NO_MATCHING_PROVIDER:'noMatch',NO_KEY:'noKey',
  HTTP_401:'auth',HTTP_403:'auth',NETWORK:'offline',TIMEOUT:'offline',INVALID_RESPONSE:'badData'}
export function errorText(code,t,detail=false) {
  const id=errors[code]
  if (!detail) return t(id || 'failed')
  return id ? t(id+'Help') : code+' · '+t('advice')
}
export const dictionaries = Object.fromEntries(['zh','en'].map((lang,i)=>[lang,
  Object.fromEntries(Object.entries(labels).map(([k,v])=>[k,v[i]]))]))
