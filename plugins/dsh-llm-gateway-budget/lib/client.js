window.__ModuleLoader__.load({ id: "dsh-llm-gateway-budget", factory(require) {
"use strict"
const React = require("react"), { createPortal } = require("react-dom")
function apiFor(ctx) {
  return async (method,payload={})=>{
    try {
      const r = await ctx.connection.rpc.call('/api','llm-gateway-budget/'+method,payload)
      if (r.ok) return r.value
    } catch {}
    return {status:'error',error:{code:'TRANSPORT'}}
  }
}

const money = (n,symbol) => n==null ? '—' : symbol+n.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:2})
const costMoney = (n,symbol) => !Number.isFinite(n) ? '—' : n>0 && n<0.0001 ? '<'+symbol+'0.0001' : symbol+n.toFixed(4)
const tokens = n => n?.toLocaleString() ?? '—'
const compactTokens = n => {
  if (!Number.isFinite(n)) return '—'
  if (n>=1e9) return (n/1e9).toFixed(2)+'B'
  if (n>=1e6) return (n/1e6).toFixed(2)+'M'
  if (n>=1e3) return (n/1e3).toFixed(1)+'K'
  return Math.round(n).toLocaleString()
}
const latency = ms => !Number.isFinite(ms) ? '—' : ms>=1000 ? (ms/1000).toFixed(2)+'s' : Math.round(ms)+'ms'
const percent = n => n==null ? '—' : +(100*n).toFixed(1)+'%'
const dateText = s => Date.parse(s) ? new Date(s).toLocaleString() : '—'
function teamLeafName(fullName) {
  const segs = typeof fullName === 'string' ? fullName.trim().split(/\s*\/\s*/).filter(Boolean) : []
  if (!segs.length) return ''
  const last = segs[segs.length - 1]
  return last.replace(/[（(]直属[）)]$/, '').trim() || last
}
function bucketTime(s,interval) {
  const ts = Date.parse(s)
  if (!Number.isFinite(ts)) return '—'
  const d = new Date(ts)
  return interval?.endsWith('d')
    ? d.toLocaleDateString([],{month:'numeric',day:'numeric'})
    : d.toLocaleTimeString([],{hour:'2-digit',minute:'2-digit'})
}
function countdown(s,t) {
  const m = Math.ceil((Date.parse(s)-Date.now())/60000)
  if (!Number.isFinite(m)) return '—'
  return m<=0 ? t('due') : Math.ceil(m/(m>=1440?1440:m>=60?60:1))+t(m>=1440?'days':m>=60?'hours':'minutes')
}
function level(b,c) {
  if (!b) return 'off'
  const crit=c?.criticalThresholdPct ?? 90, warn=c?.warnThresholdPct ?? 75
  const pct=typeof b.utilization==='number' ? b.utilization*100 : -1
  if (b.exceeded || pct>=crit) return 'critical'
  if (b.source==='unavailable') return 'off'
  return pct>=warn ? 'warn':'normal'
}
function sparklineGeometry(data, width = 84, height = 32) {
  const vals = Array.isArray(data) ? data.filter(Number.isFinite) : []
  const pad = 3, w = Math.max(24, width), h = Math.max(16, height)
  if (!vals.length) return { line: '', area: '', pts: [], last: null, w, h, pad }
  const min = Math.min(...vals), max = Math.max(...vals), span = max - min
  const pts = vals.map((val, idx) => {
    const x = vals.length === 1 ? w / 2 : pad + (idx / (vals.length - 1)) * (w - pad * 2)
    const y = span === 0 ? (max === 0 ? h - pad : h / 2) : h - pad - ((val - min) / span) * (h - pad * 2)
    return { x: Math.round(x * 10) / 10, y: Math.round(y * 10) / 10 }
  })
  if (pts.length === 1) {
    const p = pts[0]
    return { line: `M ${pad} ${p.y} L ${w - pad} ${p.y}`, area: '', pts, last: p, w, h, pad }
  }
  let line = `M ${pts[0].x} ${pts[0].y}`
  for (let i = 1; i < pts.length; i++) {
    const prev = pts[i - 1], curr = pts[i]
    const mx = Math.round(((prev.x + curr.x) / 2) * 10) / 10
    line += ` C ${mx} ${prev.y}, ${mx} ${curr.y}, ${curr.x} ${curr.y}`
  }
  const first = pts[0], last = pts[pts.length - 1]
  return { line, area: `${line} L ${last.x} ${h - pad} L ${first.x} ${h - pad} Z`, pts, last, w, h, pad }
}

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
function errorText(code,t,detail=false) {
  const id=errors[code]
  if (!detail) return t(id || 'failed')
  return id ? t(id+'Help') : code+' · '+t('advice')
}
const dictionaries = Object.fromEntries(['zh','en'].map((lang,i)=>[lang,
  Object.fromEntries(Object.entries(labels).map(([k,v])=>[k,v[i]]))]))

const css = `
.cb{--line:var(--dsw-alias-border-l2,#8884);--muted:var(--dsw-alias-label-secondary,#878b95);--accent:var(--dsw-alias-state-business-primary,#487bee);--tone:#199978;--cb-primary:#10b981;--cb-success:#16a34a;--cb-warning:#f59e0b;--cb-error:#e11d48;color:var(--dsw-alias-label-primary,CanvasText);font:inherit;font-size:13px;line-height:1.5;font-variant-numeric:tabular-nums;min-width:0;overflow-wrap:anywhere}
.cb[data-level=warn]{--tone:#cc8819}.cb[data-level=critical]{--tone:var(--dsw-alias-state-error-primary,#d54c4c)}.cb[data-level=off]{--tone:var(--muted)}
.cb button,.cb input,.cb select,button.cb{box-sizing:border-box;font-family:inherit;color:inherit;background:transparent;border:1px solid var(--line);border-radius:9px;padding:6px 10px;max-width:100%;min-width:0}
.cb option{background:var(--dsw-alias-bg-base,Canvas)}.cb button,button.cb{cursor:pointer}.cb button:disabled{opacity:.5;cursor:default}
.cb button:hover,button.cb:hover{background:var(--dsw-alias-interactive-bg-hover,#8881)}
.cb .primary{color:var(--accent);font-weight:600;border-color:currentColor}
.cb .row{display:flex;align-items:center;justify-content:space-between;gap:7px;flex-wrap:wrap}
.cb .row>span,.cb small{color:var(--muted);font-size:12px}.cb .stack,.cb.stack{display:grid;gap:10px;grid-template-columns:minmax(0,1fr)}
.cb .grid{display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(min(195px,100%),1fr))}
.cb .panel{padding:14px;border:1px solid var(--line);border-radius:14px}.cb .hero{font-size:29px;letter-spacing:-.03em;line-height:1.25}
.cb .track{display:block;height:4px;background:var(--line);border-radius:8px;overflow:hidden}.cb .track i{display:block;height:100%;background:var(--tone)}.cb .track.ghost{background:transparent}
.cb .quota{display:grid;gap:10px;grid-template-columns:minmax(0,1fr);align-content:start}.cb .quota .row{flex-wrap:nowrap;line-height:1.4}.cb .quota-title,.cb .quota-foot{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .dot{display:inline-block;flex:none;background:var(--tone);width:7px;height:7px;border-radius:50%}
.cb .badge{font-size:12px;color:var(--accent);background:color-mix(in srgb,currentColor 9%,transparent);padding:2px 7px;border-radius:6px}
.cb .error{color:var(--dsw-alias-state-error-primary,#d54c4c)}
.cb .seg{display:inline-flex;padding:2px;gap:2px;border:1px solid var(--line);border-radius:9px;background:color-mix(in srgb,var(--line) 22%,transparent);background-clip:padding-box}
.cb .seg button{border:none;border-radius:7px;padding:3px 9px;font-size:11px;line-height:1.4;color:var(--muted)}
.cb .seg button[aria-pressed=true]{background:var(--dsw-alias-bg-base,Canvas);color:var(--dsw-alias-label-primary,CanvasText);font-weight:600;box-shadow:0 1px 2px #0002}
.cb .kpi-wrap{container-type:inline-size;min-width:0;border:1px solid var(--line);border-radius:14px;overflow:hidden}
.cb .kpi-strip{display:grid;grid-template-columns:minmax(0,1fr)}
.cb .kpi-card{padding:14px;display:flex;align-items:flex-end;justify-content:space-between;gap:10px;min-width:0}
.cb .kpi-card+.kpi-card{border-top:1px solid var(--line)}
.cb .kpi-meta{min-width:0;flex:1;display:grid;gap:5px}
.cb .kpi-head{display:flex;align-items:center;gap:5px;color:var(--muted);font-size:12px;font-weight:500;min-width:0}
.cb .kpi-head span{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .kpi-head svg{flex:none;opacity:.72}
.cb .kpi-num{display:flex;align-items:baseline;gap:7px;flex-wrap:wrap}
.cb .kpi-val{font-size:21px;font-weight:700;letter-spacing:-.025em;line-height:1.15;color:var(--dsw-alias-label-primary,CanvasText)}
.cb .kpi-pill{display:inline-block;font-size:11px;font-weight:500;line-height:1.35;padding:1px 6px;border-radius:6px;border:1px solid color-mix(in srgb,currentColor 22%,transparent);background:color-mix(in srgb,currentColor 10%,transparent);color:var(--muted);white-space:nowrap}
.cb .kpi-pill[data-tone=success]{color:var(--cb-success)}.cb .kpi-pill[data-tone=error]{color:var(--cb-error)}
.cb .kpi-hint{font-size:11px;color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.cb .kpi-spark{flex:none;overflow:visible;display:block;cursor:crosshair}
@container (min-width:440px){.cb .kpi-strip{grid-template-columns:repeat(2,minmax(0,1fr))}.cb .kpi-card:nth-child(2){border-top:none}.cb .kpi-card:nth-child(even){border-left:1px solid var(--line)}}
@container (min-width:860px){.cb .kpi-strip{grid-template-columns:repeat(4,minmax(0,1fr))}.cb .kpi-card+.kpi-card{border-top:none;border-left:1px solid var(--line)}}
button.cb.wide{display:grid;grid-template-columns:minmax(0,1fr);gap:6px;width:100%;text-align:left;font-size:12px}.cb.wide .row{flex-wrap:nowrap}.cb.wide small,.cb.wide strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}.cb.wide .foot{gap:8px}.cb.wide .foot small{min-width:0;flex:1}
button.cb.rail{position:relative;width:36px;height:36px;padding:7px;display:grid;place-items:center;border:none}.cb.rail .dot{position:absolute;top:4px;right:4px}
dialog.cb{margin:auto;padding:20px;width:min(680px,92vw);max-height:86vh;overflow:auto;box-sizing:border-box;border:1px solid var(--line);border-radius:20px;background:var(--dsw-alias-bg-base,Canvas);box-shadow:0 18px 72px #0003}
dialog.cb::backdrop{background:#10152455}.cb label{display:grid;gap:5px;color:var(--muted)}.cb label input{color:var(--dsw-alias-label-primary,CanvasText)}
.cb .spin{display:inline-block;animation:cbspin 1s linear infinite}@keyframes cbspin{to{transform:rotate(360deg)}}
`

function makeStore(api,doc=document) {
  let state={status:'loading'}, timer, trailing, last=0, provider='', seq=0, stopped=false
  const listeners=new Set()
  const interval=()=> (state.config?.pollIntervalSec ?? 60)*1000
  function emit(next) { state=next; listeners.forEach(fn=>fn()) }
  function schedule() {
    clearTimeout(timer)
    if (!stopped && interval() && !doc.hidden) timer=setTimeout(()=>refresh(),interval())
  }
  async function refresh(force=false) {
    const id=++seq
    clearTimeout(timer)
    clearTimeout(trailing)
    emit({...state,loading:true})
    const next=await api('get',{force,provider})
    if (stopped || id!==seq) return
    last=Date.now()
    emit({...next,config:next.config ?? state.config,loading:false})
    schedule()
  }
  function visibility() {
    clearTimeout(timer)
    if (doc.hidden) { clearTimeout(timer); clearTimeout(trailing) }
    else if (interval() && Date.now()-last>=interval()) refresh()
    else if (interval()) timer=setTimeout(()=>refresh(),Math.max(1,interval()-(Date.now()-last)))
  }
  doc.addEventListener('visibilitychange',visibility)
  return {read:()=>state,subscribe(fn){listeners.add(fn);return ()=>listeners.delete(fn)},refresh,
    select(value){provider=value;return refresh(true)},
    finished(){if (!doc.hidden && interval()) {
      clearTimeout(trailing)
      trailing=setTimeout(()=>refresh(),Math.max(350,5000-(Date.now()-last)))
    }},
    stop(){stopped=true;clearTimeout(timer);clearTimeout(trailing);doc.removeEventListener('visibilitychange',visibility)}}
}


const el = React.createElement
const sparkColors = {
  primary: 'var(--cb-primary,#10b981)',
  success: 'var(--cb-success,#16a34a)',
  warning: 'var(--cb-warning,#f59e0b)',
  error: 'var(--cb-error,#e11d48)',
  tone: 'var(--tone,#199978)'
}

function Sparkline({ id, data, color = 'primary', width = 84, height = 32, strokeWidth = 1.75, dotR = 2.25, activeIndex = -1, onHover }) {
  const g = sparklineGeometry(data, width, height)
  if (!g.line) return null
  const stroke = sparkColors[color] || sparkColors.primary
  const focus = activeIndex >= 0 && activeIndex < g.pts.length ? g.pts[activeIndex] : g.last
  const interactive = typeof onHover === 'function' && g.pts.length > 1
  function handleMove(event) {
    const rect = event.currentTarget.getBoundingClientRect?.()
    if (!rect || !rect.width) return
    const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width))
    onHover(Math.round(ratio * (g.pts.length - 1)))
  }
  return el('svg', {
    width: g.w, height: g.h, viewBox: `0 0 ${g.w} ${g.h}`,
    className: 'kpi-spark', 'aria-hidden': true,
    onMouseMove: interactive ? handleMove : undefined,
    onMouseLeave: interactive ? () => onHover(-1) : undefined
  },
    el('defs', null,
      el('linearGradient', { id, x1: '0', y1: '0', x2: '0', y2: '1' },
        el('stop', { offset: '0%', stopColor: stroke, stopOpacity: '0.24' }),
        el('stop', { offset: '100%', stopColor: stroke, stopOpacity: '0' }))),
    g.area && el('path', { d: g.area, fill: `url(#${id})` }),
    activeIndex >= 0 && focus && el('line', {
      x1: focus.x, y1: g.pad, x2: focus.x, y2: g.h - g.pad,
      stroke, strokeWidth: 1, strokeOpacity: 0.35, strokeDasharray: '2 2'
    }),
    el('path', { d: g.line, fill: 'none', stroke, strokeWidth, strokeLinecap: 'round', strokeLinejoin: 'round' }),
    activeIndex >= 0 && focus && el('circle', { cx: focus.x, cy: focus.y, r: dotR + 2.2, fill: stroke, fillOpacity: 0.2 }),
    focus && el('circle', { cx: focus.x, cy: focus.y, r: activeIndex >= 0 ? dotR + 0.5 : dotR, fill: stroke }))
}

function kpiIcon(kind) {
  const props = { width: 13, height: 13, viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', strokeWidth: 1.8, strokeLinecap: 'round', strokeLinejoin: 'round', 'aria-hidden': true }
  if (kind === 'tokens') return el('svg', props, el('circle', { cx: 8, cy: 8, r: 6 }), el('path', { d: 'M18.09 10.37A6 6 0 1 1 10.34 18' }), el('path', { d: 'M7 6h1v4' }))
  if (kind === 'cache') return el('svg', props, el('path', { d: 'M13 2 3 14h9l-1 8 10-12h-9z' }))
  if (kind === 'requests') return el('svg', props, el('path', { d: 'M22 12h-4l-3 9L9 3l-3 9H2' }))
  return el('svg', props, el('path', { d: 'm12 14 4-4' }), el('path', { d: 'M3.34 19a10 10 0 1 1 17.32 0' }))
}

function KpiCard({ card, id, series, interval }) {
  const [hover, setHover] = React.useState(-1)
  const pt = hover >= 0 && hover < series.length ? series[hover] : null
  const hint = pt ? `${bucketTime(pt.timestamp, interval)} · ${card.pointText(pt)}` : card.hint
  return el('div', { className: 'kpi-card' },
    el('div', { className: 'kpi-meta' },
      el('div', { className: 'kpi-head' }, kpiIcon(card.key), el('span', null, card.label)),
      el('div', { className: 'kpi-num' },
        el('strong', { className: 'kpi-val' }, card.value),
        card.badge && el('span', { className: 'kpi-pill', 'data-tone': card.badgeTone || 'neutral' }, card.badge)),
      el('div', { className: 'kpi-hint', title: hint }, hint)),
    card.spark.length > 0 && el(Sparkline, {
      id, data: card.spark, color: card.color, width: 84, height: 32,
      activeIndex: hover, onHover: setHover
    }))
}

function KpiStrip({ usage, symbol, t, idPrefix }) {
  const [picked, setPicked] = React.useState(null)
  const active = picked ?? (usage?.last24h?.requests > 0 ? 'last24h' : 'period')
  const u = usage?.[active] || usage?.period || usage?.last24h
  if (!u) return null
  const series = Array.isArray(u.series) ? u.series : []
  const okRate = u.requests > 0 && u.successRequests != null ? percent(u.successRequests / u.requests) : ''
  const cards = [
    {
      key: 'tokens',
      label: t('kpiTokens'),
      value: compactTokens(u.totalTokens),
      hint: `In ${compactTokens(u.inputTokens)} · Cache ${compactTokens(u.cachedTokens)} · Out ${compactTokens(u.outputTokens)}`,
      spark: series.map(p => p.totalTokens),
      color: 'primary',
      pointText: p => `${compactTokens(p.totalTokens)} (Cache ${compactTokens(p.cachedTokens)})`
    },
    {
      key: 'cache',
      label: t('kpiCache'),
      value: percent(u.cacheHitRate),
      badge: u.cachedTokens > 0 ? compactTokens(u.cachedTokens) : '',
      badgeTone: (u.cacheHitRate ?? 0) >= 0.5 ? 'success' : 'neutral',
      hint: t('kpiCacheHint'),
      spark: series.map(p => Math.round((p.cacheHitRate || 0) * 1000) / 10),
      color: 'success',
      pointText: p => `${percent(p.cacheHitRate)} · ${compactTokens(p.cachedTokens)}`
    },
    {
      key: 'requests',
      label: t('kpiRequests'),
      value: tokens(u.requests),
      badge: okRate,
      badgeTone: (u.errorRequests || 0) > 0 ? 'error' : 'success',
      hint: u.successRequests != null
        ? `${t('ok')} ${tokens(u.successRequests)} · 429: ${tokens(u.rateLimited429 ?? 0)} · ${t('err')} ${tokens(u.errorRequests ?? 0)}`
        : `${t('tokens')} ${compactTokens(u.totalTokens)}`,
      spark: series.map(p => p.requests),
      color: 'primary',
      pointText: p => `${tokens(p.requests)} ${t('reqsShort')}`
    },
    {
      key: 'cost',
      label: t('kpiCost'),
      value: costMoney(u.cost, symbol),
      badge: u.p95LatencyMs != null ? `P95 ${latency(u.p95LatencyMs)}` : '',
      badgeTone: 'neutral',
      hint: u.avgLatencyMs != null
        ? `Avg ${latency(u.avgLatencyMs)} · RPM ${(u.avgRpm ?? 0).toFixed(1)} · TPM ${compactTokens(u.avgTpm ?? 0)}`
        : `${t('requests')} ${tokens(u.requests)}`,
      spark: series.map(p => p.cost),
      color: 'warning',
      pointText: p => costMoney(p.cost, symbol)
    }
  ]
  return el('div', { className: 'stack' },
    el('div', { className: 'row' },
      el('strong', null, t('trends'), u.interval ? el('small', { style: { fontWeight: 400, marginLeft: 6 } }, u.interval) : null),
      el('div', { className: 'seg', role: 'group', 'aria-label': t('trends') },
        el('button', { type: 'button', 'aria-pressed': active === 'last24h', onClick: () => setPicked('last24h') }, t('range24h')),
        el('button', { type: 'button', 'aria-pressed': active === 'period', onClick: () => setPicked('period') }, t('rangePeriod')))),
    el('div', { className: 'kpi-wrap' },
      el('div', { className: 'kpi-strip' },
        ...cards.map(card => el(KpiCard, { key: card.key, card, id: `cb-sp-${idPrefix}-${card.key}`, series, interval: u.interval })))))
}


const h=React.createElement
const box=(className,...children)=>h('div',{className},...children)
const btn=(text,onClick,disabled=false,className='')=>h('button',{type:'button',onClick,disabled,className},text)
const row=(label,value)=>box('row',h('span',null,label),h('b',null,value))
const bar=b=>b?.utilization==null?null:h('span',{className:'track'},h('i',{style:{width:Math.min(100,Math.max(0,b.utilization*100))+'%'}}))
const icon=()=>h('svg',{width:18,height:18,viewBox:'0 0 24 24',fill:'none',stroke:'currentColor',strokeWidth:1.7,strokeLinejoin:'round','aria-hidden':true},
  h('path',{d:'M3 7V5l14-3v5M3 7h18v14H3zM21 12h-5a2 2 0 0 0 0 4h5'}))
function amount(state,t) {
  const symbol=state.config?.currencySymbol || state.budget?.currencySymbol || '¥'
  return n=>n===null?t('unlimited'):money(n,symbol)
}
function selector(candidates,value,onChange,t) {
  return h('select',{'aria-label':t('provider'),value,onChange:e=>onChange(e.target.value)},
    h('option',{value:''},t('auto')),...candidates.map(x=>h('option',{key:x.provider,value:x.provider},(x.matched?'✓ ':'')+x.displayName+' · '+x.provider)))
}
function sourceText(x) {
  const name=x.displayName && x.displayName!==x.provider ? x.displayName+' ('+x.provider+')' : x.provider
  return [name,x.baseUrl,x.apiKeyEnv || (x.provider && 'llm-pi-ai/'+x.provider)].filter(Boolean).join(' · ')
}
function Details({state:s,t,store,close}) {
  const b=s.budget, e=b?.effective, fmt=amount(s,t)
  const symbol=s.config?.currencySymbol || b?.currencySymbol || '¥'
  const hasBar=b && (b.key.budget.utilization!=null || b.team?.budget.utilization!=null)
  function quota(title,x,tip) {
    const q=x.budget
    const track=q.utilization!=null ? bar(q) : hasBar ? h('span',{className:'track ghost','aria-hidden':true}) : null
    return h('div',{className:'cb panel quota','data-level':level(q,s.config)},
      h('strong',{className:'quota-title',title:tip || title},title),
      row(t('limit'),fmt(q.limit)),row(t('used'),fmt(q.spent)),track,
      row(t('remaining'),fmt(q.remaining)),row(t('cycle'),q.resetDuration),row('TPM / RPM',[x.tpmLimit,x.rpmLimit].map(v=>v??'—').join(' / ')),
      h('small',{className:'quota-foot'},q.source==='unavailable'?t('unknown'):q.source,' · ',dateText(q.nextResetAt)))
  }
  const teamLabel=b?.team && (teamLeafName(b.team.name) || b.team.code)
  const teamTip=b?.team && [b.team.name,b.team.code].filter(Boolean).join(' / ')
  return h('div',{className:'cb stack','data-level':level(e,s.config)},
    box('row',h('strong',null,b?.key.alias || t('nav')),
      box('row',btn(h('span',{className:s.loading?'spin':'',title:t('refresh'),'aria-label':t('refresh')},'↻'),()=>store.refresh(true),s.loading),
        close && btn(t('close'),close))),
    s.source && box('badge',sourceText(s.source)),
    s.error && box('error',(s.stale?t('stale')+' · ':'')+errorText(s.error.code,t,true)),
    !b ? !s.error && box('panel',s.loading?t('loading'):t('setup')) :
      box('stack',h('small',null,b.key.keyPrefix,' · ',b.key.userDisplayName || b.key.userName),
        box('panel stack',box('row',t('title'),e.limitingScope==='team' && box('badge',t('team'))),
          box('row',h('strong',{className:'hero'},e.source==='unavailable'?'—':fmt(e.remaining)),percent(e.utilization)),bar(e),
          e.exceeded && box('error',t('exceeded')),e.source==='unavailable' && box('error',t('unknown')),
          h('small',null,t('reset'),' · ',countdown(e.nextResetAt,t),' · ',dateText(e.nextResetAt))),
        b.usage && h(KpiStrip,{usage:b.usage,symbol,t,idPrefix:close?'modal':'page'}),
        box('grid',quota(t('personal'),b.key),b.team && quota(t('group')+' · '+teamLabel,b.team,teamTip)),
        h('small',null,s.source?.baseUrl,' · ',t('updated'),' ',dateText(s.fetchedAt))),
    close && s.candidates?.length>1 && selector(s.candidates,s.source?.provider || '',store.select,t))
}
function Modal(props) {
  const ref=React.useRef(null)
  React.useEffect(()=>{const d=ref.current;d.showModal();return ()=>d.close()},[])
  return createPortal(h('dialog',{ref,className:'cb','aria-label':props.t('nav'),'aria-modal':true,
    onCancel:props.close,onClick:event=>{if(event.target===ref.current) props.close()}},h(Details,props)),document.body)
}
function SidebarWidget({wide,t,store}) {
  const [open,setOpen]=React.useState(false)
  const s=React.useSyncExternalStore(store.subscribe,store.read)
  const b=s.budget?.effective, fmt=amount(s,t)
  const value=b?.source==='unavailable'?'—':b?fmt(b.remaining):s.loading?'…':s.error?errorText(s.error.code,t):t('unavailable')
  const note=s.stale?t('stale'):s.error?(s.source?.displayName || s.source?.baseUrl || t('nav')):!b?t('setup'):b.source==='unavailable'?t('unknown'):b.limitingScope==='team'?t('team'):
    t('used')+' '+fmt(b.spent)+' / '+fmt(b.limit)+' · '+countdown(b.nextResetAt,t)
  const title=t('title')+' '+value+' · '+(b && !note.startsWith(t('used'))?t('used')+' '+fmt(b.spent)+' · ':'')+note+(s.error?' · '+errorText(s.error.code,t,true):'')
  const dot=h('i',{className:'dot'})
  const usage=s.budget?.usage
  const series=usage?.last24h?.requests>0 ? usage.last24h.series : (usage?.period?.series || usage?.last24h?.series)
  const pulse=Array.isArray(series) && series.length>1 ? (series.some(p=>p.cost>0)?series.map(p=>p.cost):series.map(p=>p.totalTokens)) : null
  const foot=wide && (pulse ? box('row foot',h('small',null,note),h(Sparkline,{id:'cb-sp-side',data:pulse,color:'tone',width:46,height:16,strokeWidth:1.5,dotR:1.75})) : h('small',null,note))
  return h(React.Fragment,null,h('button',{type:'button',className:'cb '+(wide?'wide':'rail'),title,'aria-label':title,
    'aria-haspopup':'dialog','aria-expanded':open,'data-level':level(b,s.config),onClick:()=>setOpen(true)},
    wide?box('row',icon(),t('title'),dot,h('strong',null,value)):icon(),wide?b&&bar(b):dot,foot),
    open && h(Modal,{state:s,t,store,close:()=>setOpen(false)}))
}


function editable(config) {
  return config?.matchBaseUrl==='http://122.247.168.188:18080'
    ? {...config,matchBaseUrl:config.matchBaseUrl+'/v1'} : config
}
function SettingsSection({t,store,api}) {
  const state=React.useSyncExternalStore(store.subscribe,store.read)
  const [info,setInfo]=React.useState(),[form,setForm]=React.useState()
  const [busy,setBusy]=React.useState(false),[message,setMessage]=React.useState('')
  const secret=React.useRef(null)
  React.useEffect(()=>{api('sources').then(r=>{setInfo(r);setForm(editable(r.config))})},[])
  async function submit(action) {
    setBusy(true)
    setMessage('')
    const payload=action==='set-credential'?{apiKeyEnv:form.apiKeyEnv,baseUrl:form.baseUrl,apiKey:secret.current.value}:form
    if (secret.current) secret.current.value=''
    const r=await api(action,payload)
    setBusy(false)
    if (r.saved && r.config) {setInfo({...info,...r});setForm(editable(r.config))}
    if (r.saved || action==='set-credential' && r.ok) await store.select('')
    if (r.error?.code==='UNTRUSTED_SOURCE') return setMessage(t('trust'))
    setMessage((r.saved?t('saved')+' · ':'')+(r.error ? (r.source?sourceText(r.source)+' · ':'')+errorText(r.error.code,t,true) : (r.budget?
      r.budget.key.alias+' · '+amount({...r,config:form},t)(r.budget.effective.remaining):t('saved'))))
  }
  function field(key,type='text') {
    return h('label',null,t(key),h('input',{type,value:form[key],onChange:e=>setForm({...form,
      [key]:type==='number'?Number(e.target.value):e.target.value})}))
  }
  return box('cb stack',h(Details,{t,state,store}),info?.error && errorText(info.error.code,t,true),
    form && box('stack',box('panel stack',h('strong',null,t('provider')),
      selector(info.candidates,form.provider,provider=>setForm({...form,provider,baseUrl:'',apiKeyEnv:''}),t),
      field('matchBaseUrl'),h('small',null,t('matchHelp')),
      h('small',null,t('manual')),field('baseUrl'),field('apiKeyEnv'),
      info.credentialWritable && box('grid',h('input',{type:'password',autoComplete:'new-password',ref:secret,
        placeholder:'Virtual Key','aria-label':'Virtual Key'}),btn(t('credential'),()=>submit('set-credential'),busy || !form.apiKeyEnv)),
      btn(t('test'),()=>submit('test'),busy)),
      box('panel stack',h('strong',null,t('display')),box('grid',field('pollIntervalSec','number'),field('currencySymbol'),
        field('warnThresholdPct','number'),field('criticalThresholdPct','number'))),
      box('row',h('output',{'aria-live':'polite'},message),btn(info.writable?t('save'):t('readOnly'),()=>submit('save-config'),busy||!info.writable,'primary'))))
}


const inject=['connection','locale','slots']
function apply(ctx) {
  const ns='llm-gateway-budget', api=apiFor(ctx)
  ctx.effect(()=>ctx.locale.register(ns,dictionaries))
  const t=ctx.locale.bind(ns)
  const store=makeStore(api)
  ctx.effect(()=>{
    const style=document.createElement('style')
    style.textContent=css
    document.head.append(style)
    return ()=>{store.stop();style.remove()}
  })
  function register(name,Component,options) {
    ctx.slots.inject(name,()=>ctx.slots.register({name,id:ns,locale:ns,
      inject:()=>({store,api}),...options},Component))
  }
  register('sidebar.footer.action',SidebarWidget,{})
  register('settings.section',SettingsSection,{order:45,label:()=>t('nav')})
  ctx.on('connection/reset',()=>store.refresh(true))
  ctx.inject(['remote'],child=>{
    child.effect(()=>child.remote.$on('api-session/status',(_,running)=>{if (!running) store.finished()}))
  })
  store.refresh()
}

return { inject, apply }
} })
