window.__ModuleLoader__.load({ id: "dsh-closeai-budget", factory(require) {
"use strict"
const React = require("react"), { createPortal } = require("react-dom")
function apiFor(ctx) {
  return async (method,payload={})=>{
    try {
      const r = await ctx.connection.rpc.call('/api','closeai-budget/'+method,payload)
      if (r.ok) return r.value
    } catch {}
    return {status:'error',error:{code:'TRANSPORT'}}
  }
}

const money = (n,symbol) => n==null ? '—' : symbol+n.toLocaleString(undefined,{minimumFractionDigits:2,maximumFractionDigits:2})
const tokens = n => n?.toLocaleString() ?? '—'
const percent = n => n==null ? '—' : +(100*n).toFixed(1)+'%'
const dateText = s => Date.parse(s) ? new Date(s).toLocaleString() : '—'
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

const labels = {
  matchBaseUrl:['自动匹配模型 URL','Auto-match model URL'],
  matchHelp:['清空后会尝试所有提供商。手动选择来源可跳过匹配。','Clear to try all providers. Selecting a source overrides the rule.'],
  endpoint:['接口未部署','No API'], noMatch:['未匹配网关','No match'], noKey:['未配置密钥','No key'],
  auth:['密钥无效','Auth error'], offline:['连接失败','Offline'], badData:['响应异常','Bad data'], failed:['查询失败','Error'],
  endpointHelp:['已自动匹配该网关与密钥，但目标服务端尚未部署 /api/v1/self/budget 接口（请更新部署 CloseAI 后端与 Nginx）。','Matched provider and key, but the server does not expose /api/v1/self/budget yet (redeploy CloseAI backend & Nginx).'],
  noMatchHelp:['未在模型配置中找到 URL 匹配自动规则的提供商，请检查模型设置或修改下方匹配 URL。','No configured model provider matches the auto-match URL. Check Models settings or update the match URL below.'],
  noKeyHelp:['已匹配目标提供商，但未读取到对应的 API Key，请在“模型”设置中配置该提供商密钥。','Matched the provider, but no API key is configured for it in Models settings.'],
  authHelp:['网关拒绝了该密钥（401/403），请确认配置的是完整有效的 CloseAI Virtual Key。','Gateway rejected the key (401/403). Verify the configured CloseAI Virtual Key.'],
  offlineHelp:['请检查网关地址和网络连接后重试。','Check the gateway URL and network connection, then retry.'],
  badDataHelp:['预算数据格式异常，请检查服务端接口版本。','Unexpected budget response. Check the server API version.'],
  nav:['CloseAI 预算','CloseAI Budget'], title:['预算余量','Budget'], remaining:['剩余额度','Remaining'], used:['已用','Used'], unlimited:['不限','Unlimited'],
  team:['受团队预算限制','Team limited'], personal:['个人密钥','Personal key'], group:['团队','Team'],
  refresh:['刷新','Refresh'],close:['关闭','Close'], reset:['重置','Reset'],due:['等待重置','Reset pending'],
  days:['天后','d left'],hours:['小时后','h left'],minutes:['分钟后','m left'],
  period:['本期密钥用量','Key this period'],last24h:['过去 24 小时','Last 24 hours'],
  requests:['请求','Requests'], outcome:['成功 / 失败','Success / error'],cost:['估算费用','Est. cost'],
  tokens:['总 Token','Total tokens'], breakdown:['输入 / 缓存 / 输出','Input / cached / output'],hit:['缓存命中率','Cache hit rate'],
  setup:['请在设置 → CloseAI 预算中选择来源或填写地址和凭据名。','Open Settings → CloseAI Budget to select a source or enter a URL and credential name.'],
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
.cb{--line:var(--dsw-alias-border-l2,#8884);--muted:var(--dsw-alias-label-secondary,#878b95);--accent:var(--dsw-alias-state-business-primary,#487bee);--tone:#199978;color:var(--dsw-alias-label-primary,CanvasText);font:inherit;font-size:13px;line-height:1.5;font-variant-numeric:tabular-nums;min-width:0;overflow-wrap:anywhere}
.cb[data-level=warn]{--tone:#cc8819}.cb[data-level=critical]{--tone:var(--dsw-alias-state-error-primary,#d54c4c)}.cb[data-level=off]{--tone:var(--muted)}
.cb button,.cb input,.cb select,button.cb{box-sizing:border-box;font-family:inherit;color:inherit;background:transparent;border:1px solid var(--line);border-radius:9px;padding:6px 10px;max-width:100%;min-width:0}
.cb option{background:var(--dsw-alias-bg-base,Canvas)}.cb button,button.cb{cursor:pointer}.cb button:disabled{opacity:.5;cursor:default}
.cb button:hover,button.cb:hover{background:var(--dsw-alias-interactive-bg-hover,#8881)}
.cb .primary{color:var(--accent);font-weight:600;border-color:currentColor}
.cb .row{display:flex;align-items:center;justify-content:space-between;gap:7px;flex-wrap:wrap}
.cb .row>span,.cb small{color:var(--muted);font-size:12px}.cb .stack,.cb.stack{display:grid;gap:10px;grid-template-columns:minmax(0,1fr)}
.cb .grid{display:grid;gap:10px;grid-template-columns:repeat(auto-fit,minmax(min(195px,100%),1fr))}
.cb .panel{padding:14px;border:1px solid var(--line);border-radius:14px}.cb .hero{font-size:29px;letter-spacing:-.03em;line-height:1.25}
.cb .track{display:block;height:4px;background:var(--line);border-radius:8px;overflow:hidden}.cb .track i{display:block;height:100%;background:var(--tone)}
.cb .dot{display:inline-block;flex:none;background:var(--tone);width:7px;height:7px;border-radius:50%}
.cb .badge{font-size:12px;color:var(--accent);background:color-mix(in srgb,currentColor 9%,transparent);padding:2px 7px;border-radius:6px}
.cb .error{color:var(--dsw-alias-state-error-primary,#d54c4c)}
button.cb.wide{display:grid;grid-template-columns:minmax(0,1fr);gap:6px;width:100%;text-align:left;font-size:12px}.cb.wide .row{flex-wrap:nowrap}.cb.wide small,.cb.wide strong{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
button.cb.rail{position:relative;width:36px;height:36px;padding:7px;display:grid;place-items:center;border:none}.cb.rail .dot{position:absolute;top:4px;right:4px}
dialog.cb{margin:auto;padding:20px;width:min(560px,92vw);max-height:86vh;overflow:auto;box-sizing:border-box;border:1px solid var(--line);border-radius:20px;background:var(--dsw-alias-bg-base,Canvas);box-shadow:0 18px 72px #0003}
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
  function quota(title,x) {
    const q=x.budget
    return h('div',{className:'cb panel stack','data-level':level(q,s.config)},
      h('strong',null,title),row(t('limit'),fmt(q.limit)),row(t('used'),fmt(q.spent)),bar(q),
      row(t('remaining'),fmt(q.remaining)),row(t('cycle'),q.resetDuration),row('TPM / RPM',[x.tpmLimit,x.rpmLimit].map(v=>v??'—').join(' / ')),
      h('small',null,q.source==='unavailable'?t('unknown'):q.source,' · ',dateText(q.nextResetAt)))
  }
  function usage(k) {
    const u=b.usage[k]
    return box('panel stack',h('strong',null,t(k)),row(t('requests'),tokens(u.requests)),
      k==='period' && box('stack',row(t('outcome'),tokens(u.successRequests)+' / '+tokens(u.errorRequests)),
        row(t('breakdown'),[u.inputTokens,u.cachedTokens,u.outputTokens].map(tokens).join(' / ')),row(t('hit'),percent(u.cacheHitRate))),
      row(t('tokens'),tokens(u.totalTokens)),row(t('cost'),fmt(u.cost)))
  }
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
        box('grid',quota(t('personal'),b.key),b.team && quota(t('group')+' · '+b.team.name+' / '+b.team.code,b.team)),
        box('grid',usage('period'),usage('last24h')),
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
  return h(React.Fragment,null,h('button',{type:'button',className:'cb '+(wide?'wide':'rail'),title,'aria-label':title,
    'aria-haspopup':'dialog','aria-expanded':open,'data-level':level(b,s.config),onClick:()=>setOpen(true)},
    wide?box('row',icon(),t('title'),dot,h('strong',null,value)):icon(),wide?b&&bar(b):dot,wide&&h('small',null,note)),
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
  const ns='closeai-budget', api=apiFor(ctx)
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
