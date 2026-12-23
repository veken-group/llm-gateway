import { createRequire } from 'node:module'
const defaults = { matchBaseUrl:'http://122.247.168.188:18080/v1', baseUrl:'', apiKeyEnv:'', provider:'', pollIntervalSec:60, warnThresholdPct:75, criticalThresholdPct:90, currencySymbol:'' }
const validRef = s => typeof s === 'string' && /^[A-Za-z_][A-Za-z0-9_]*$/.test(s)
function normalizeUrl(s) {
  if (!s) return ''
  if (typeof s !== 'string' || !/^https?:\/\//i.test(s) || /sk-[a-z0-9_-]{8,}/i.test(decodeURIComponent(s))) throw Error('url')
  const url = new URL(s)
  if (!/^https?:$/.test(url.protocol) || url.username || url.password || /[?#\\]/.test(s)) throw Error('url')
  return url.origin + url.pathname.replace(/\/+$/, '').replace(/\/(?:anthropic(?:\/v1)?|api\/v1|v1)$/i,'').replace(/\/+$/, '')
}
function normalize(raw={}) {
  const c = {...defaults}
  for (const k of Object.keys(c)) {
    const field = raw[k]
    const v = typeof field?.get === 'function' ? field.get() : field
    if (typeof c[k] === 'string' && typeof v === 'string') c[k] = v.trim()
    if (typeof c[k] === 'number' && Number.isFinite(v)) c[k] = Math.round(v)
  }
  c.matchBaseUrl = normalizeUrl(c.matchBaseUrl)
  c.baseUrl = normalizeUrl(c.baseUrl)
  if (c.apiKeyEnv && !validRef(c.apiKeyEnv) || c.currencySymbol.length > 8 || /sk-|bearer /i.test(c.provider+c.currencySymbol)) throw Error('config')
  c.pollIntervalSec = c.pollIntervalSec === 0 ? 0 : Math.min(3600,Math.max(15,c.pollIntervalSec))
  c.warnThresholdPct = Math.min(99,Math.max(1,c.warnThresholdPct))
  c.criticalThresholdPct = Math.min(100,Math.max(1,c.criticalThresholdPct))
  return c
}

// Standard Schema for Cordis, plus the serialized Schemastery graph consumed by SettingsForms.
const standard = {
  type:'object', meta:{default:{}},
  dict:Object.fromEntries(Object.entries(defaults).map(([key,v]) => [key,{type:typeof v,meta:{default:v,volatile:true}}])),
  '~standard': {version:1,vendor:'llm-gateway',validate(input) {
    try { return {value:normalize(input)} } catch { return {issues:[{message:'Invalid llm-gateway settings'}]} }
  }},
  toJSON() {
    const refs = {}, dict = {}
    Object.entries(this.dict).forEach(([key,node],i) => { refs[i+1]=node; dict[key]=i+1 })
    return {uid:0,refs:{...refs,0:{type:'object',meta:this.meta,dict}}}
  }
}

// Resolve the DSH-owned peer from the CLI entry, including local file: installations.
// Plain Node tests and standalone imports use the equivalent Standard Schema above.
function hostSchema() {
  if (process.argv[1]) {
    const load = createRequire(process.argv[1])
    try {
      const peer = load('@deepseek-ai/schemastery')
      const z = peer.default ?? peer
      return z.object(Object.fromEntries(Object.entries(defaults).map(([k,v])=>
        [k,z[typeof v]().default(v).volatile()])))
    } catch (error) {
      if (error.code !== 'MODULE_NOT_FOUND') throw error
    }
  }
  return standard
}
const Config=hostSchema()


function discover(rows,matchBaseUrl) {
  const value = ns => rows.find(row => row.ns === ns)?.value
  const selected = value('agent-default-model')?.provider
  const defaultProvider = typeof selected==='string' && !/sk-/i.test(selected) ? selected : undefined
  const candidates = []
  for (const [provider,p] of Object.entries(value('llm-pi-ai')?.providers ?? {})) {
    try {
      if (!p.baseURL || /sk-/i.test(provider)) continue
      const baseUrl = normalizeUrl(p.baseURL)
      candidates.push({kind:'provider',provider,baseUrl,matched:!matchBaseUrl || baseUrl===matchBaseUrl,
        displayName:typeof p.displayName === 'string' && !/sk-|bearer /i.test(p.displayName) ? p.displayName : provider,
        apiKeyEnv:validRef(p.apiKeyEnv) ? p.apiKeyEnv : undefined})
    } catch { /* Skip non-HTTP or credential-bearing URLs. */ }
  }
  candidates.sort((a,b)=> Number(b.provider===defaultProvider)-Number(a.provider===defaultProvider))
  return {defaultProvider,candidates}
}

// DSH's credentialRef and credentialKey are runtime identity brands with these grammars.
async function resolveKey(credentials,source) {
  const ref = source.apiKeyEnv
  if (validRef(ref)) {
    let resolved
    try { resolved = await credentials?.resolve(ref) } catch {}
    const key = resolved?.value || (Object.hasOwn(process.env,ref) && process.env[ref])
    if (key) return key
  }
  if (source.provider && /^[a-z][a-z0-9-]*$/.test(source.provider)) {
    const r = await credentials?.readRecord?.('llm-pi-ai/'+source.provider)
    if (r?.kind === 'api-key' || !r?.kind) return r?.key || r?.apiKey || r?.value
  }
}

// Project only the Phase 1 fields. Never forward upstream bodies or exception text.
function project(raw,secret) {
  const str = v => typeof v === 'string' && !v.includes(secret) && !/sk-[a-z0-9_-]{10,}/i.test(v) ? v.slice(0,160) : ''
  const num = v => { if (!Number.isFinite(v)) throw Error(); return v }
  const maybe = v => v === null ? null : num(v)
  const optNum = v => Number.isFinite(v) ? v : null
  const numbers = (x,fields) => Object.fromEntries(fields.split(' ').map(k=>[k,num(x[k])]))
  function budgetOf(b) {
    if (typeof b.unlimited !== 'boolean' || typeof b.exceeded !== 'boolean' || !['logs','bifrost','unavailable'].includes(b.source)) throw Error()
    return {limit:maybe(b.limit),spent:num(b.spent),remaining:maybe(b.remaining),utilization:maybe(b.utilization),
      unlimited:b.unlimited,exceeded:b.exceeded,source:b.source,resetDuration:str(b.resetDuration),
      nextResetAt:str(b.nextResetAt),windowStart:str(b.windowStart)}
  }
  const entity = x => ({id:num(x.id),tpmLimit:maybe(x.tpmLimit),rpmLimit:maybe(x.rpmLimit),budget:budgetOf(x.budget)})
  const {key:k,team,effective,usage} = raw
  const scope = effective.limitingScope
  if (!str(k.alias) || !['key','team','none'].includes(scope) || k.isActive !== true) throw Error()
  const pointOf = p => ({timestamp:str(p.timestamp),...numbers(p,'requests inputTokens cachedTokens outputTokens totalTokens cacheHitRate cost')})
  const usageOf = (x,requireOutcome=false) => ({
    ...numbers(x,'requests inputTokens cachedTokens outputTokens totalTokens cacheHitRate cost'),
    successRequests:requireOutcome?num(x.successRequests):optNum(x.successRequests),
    errorRequests:requireOutcome?num(x.errorRequests):optNum(x.errorRequests),
    rateLimited429:optNum(x.rateLimited429),avgLatencyMs:optNum(x.avgLatencyMs),p95LatencyMs:optNum(x.p95LatencyMs),
    avgRpm:optNum(x.avgRpm),avgTpm:optNum(x.avgTpm),
    interval:typeof x.interval==='string'?str(x.interval).slice(0,16):'',
    series:Array.isArray(x.series)?x.series.slice(-48).map(pointOf):[]
  })
  const maskPrefix = v => { const s = str(v); return !s ? '' : /\.\.\.|…|\*{2,}/.test(s) ? s.slice(0,24) : s.slice(0,7)+'…' }
  return {asOf:str(raw.asOf),currency:'CNY',currencySymbol:str(raw.currencySymbol),
    key:{...entity(k),alias:str(k.alias),keyPrefix:maskPrefix(k.keyPrefix),isActive:true,
      userName:str(k.userName),userDisplayName:str(k.userDisplayName)},
    team:team && {...entity(team),name:str(team.name),code:str(team.code)},
    effective:{...budgetOf(effective),limitingScope:scope},
    usage:{period:usageOf(usage.period,true),last24h:usageOf(usage.last24h,false)}}
}

async function probe(baseUrl,key,timeout=5000) {
  const signal = AbortSignal.timeout(timeout)
  let code = 'NETWORK'
  try {
    for (const prefix of ['/api/v1','/v1']) {
      code = 'NETWORK'
      const response = await fetch(baseUrl+prefix+'/self/budget',{redirect:'error',signal,
        headers:{Authorization:'Bearer '+key,Accept:'application/json'}})
      if (response.status===404 || (response.ok && !/json/i.test(response.headers.get('content-type') ?? ''))) {
        await response.body?.cancel()
        continue
      }
      if (!response.ok) {
        await response.body?.cancel()
        return {error:{code:'HTTP_'+response.status,message:'HTTP '+response.status}}
      }
      code = 'INVALID_RESPONSE'
      let text = '', bytes = 0
      const decoder = new TextDecoder()
      for await (const chunk of response.body) {
        bytes += chunk.byteLength
        if (bytes > 65536) throw Error()
        text += decoder.decode(chunk,{stream:true})
        if (text.trimStart().startsWith('<')) break
      }
      if (text.trimStart().startsWith('<')) continue
      const json = JSON.parse(text+decoder.decode())
      return {budget:project(json?.data ?? json,key)}
    }
    return {error:{code:'ENDPOINT_NOT_FOUND',message:'ENDPOINT_NOT_FOUND'}}
  } catch {
    if (signal.aborted) code='TIMEOUT'
    return {error:{code,message:code}}
  }
}


const failure = code => ({ok:false,status:'error',error:{code,message:code}})
function createService(ctx,initial,request=probe) {
  const get = key => ctx.get ? ctx.get(key) : ctx[key]
  let current = normalize(initial), cache = new Map()
  const bindings = new Map()
  async function run(action,p) {
    const credentials = get('credentials'), settings = get('settings')
    const rows = await settings?.describe({redactSecrets:true}) ?? []
    const entry = rows.find(r=>r.ns==='llm-gateway-budget')
    const config = normalize(entry?.value ?? current)
    if (action==='sources') {
      const {defaultProvider,candidates} = discover(rows,config.matchBaseUrl)
      let credentialWritable = false
      try { credentialWritable = !!(await credentials?.describe(config.apiKeyEnv || 'LLM_GATEWAY_API_KEY'))?.writable } catch {}
      return {config,candidates,defaultProvider,credentialWritable,writable:!!settings?.writable}
    }
    if (action==='set-credential') {
      if (!validRef(p.apiKeyEnv) || typeof p.apiKey!=='string' || !p.apiKey.trim() || /[\r\n]/.test(p.apiKey)) return failure('INVALID_CONFIG')
      if (!credentials?.set || !(await credentials.describe(p.apiKeyEnv)).writable) return failure('READ_ONLY')
      let destination = ''
      if (p.baseUrl) {
        try { destination = normalize({baseUrl:p.baseUrl}).baseUrl } catch { return failure('INVALID_CONFIG') }
      }
      await credentials.set(p.apiKeyEnv,p.apiKey.trim())
      if (destination) bindings.set(p.apiKeyEnv,destination)
      cache = new Map()
      return {ok:true}
    }
    if (!['test','get','save-config'].includes(action)) return failure('UNKNOWN_METHOD')
    let c
    try {
      c = action==='get' ? (p.provider ? normalize({...config,provider:p.provider,baseUrl:'',apiKeyEnv:''}) : config)
        : normalize({...config,...p})
    } catch { return failure('INVALID_CONFIG') }
    const {candidates} = discover(rows,c.matchBaseUrl)
    const common = {config,candidates}
    const manual = c.baseUrl && c.apiKeyEnv
    const matches = candidates.filter(x=>(c.provider ? x.provider===c.provider : x.matched)
      && (!c.baseUrl || x.baseUrl===c.baseUrl) && (!c.apiKeyEnv || x.apiKeyEnv===c.apiKeyEnv))
    const noMatch = !manual && !c.provider && c.matchBaseUrl && !candidates.some(x=>x.matched)
    if (!noMatch && !manual && (c.baseUrl || c.apiKeyEnv) && !matches.length) return failure('PAIR_REQUIRED')
    // A renderer must never redirect a provider's credentials or arbitrary process.env names.
    if (manual && !(config.baseUrl===c.baseUrl && config.apiKeyEnv===c.apiKeyEnv)
      && !candidates.some(x=>x.baseUrl===c.baseUrl && x.apiKeyEnv===c.apiKeyEnv)
      && bindings.get(c.apiKeyEnv)!==c.baseUrl
      && !(c.apiKeyEnv==='LLM_GATEWAY_API_KEY' && process.env.LLM_GATEWAY_BASE_URL
        && normalize({baseUrl:process.env.LLM_GATEWAY_BASE_URL}).baseUrl===c.baseUrl)
      && !(c.apiKeyEnv==='CLOSEAI_API_KEY' && process.env.CLOSEAI_BASE_URL
        && normalize({baseUrl:process.env.CLOSEAI_BASE_URL}).baseUrl===c.baseUrl))
      return failure('UNTRUSTED_SOURCE')
    if (action==='save-config') {
      if (!settings?.writable) return failure('READ_ONLY')
      await settings.update('llm-gateway-budget',c,entry?.revision)
      current=c
      cache=new Map()
      return {...await run('get',{force:true}),saved:true}
    }
    const sources = manual ? [{kind:'manual',baseUrl:c.baseUrl,apiKeyEnv:c.apiKeyEnv}]
      : matches
    if (action!=='test') {
      const live = new Set([...candidates,...sources].map(x=>JSON.stringify(x)))
      for (const id of cache.keys()) if (!live.has(id)) cache.delete(id)
    }
    let last, stale
    for (const source of sources) {
      const id = JSON.stringify(source), table=cache
      let item = table.get(id)
      if (!item?.pending && (action==='test' || p.force || !item || Date.now()>=item.until)) {
        item = {good:item?.good}
        table.set(id,item)
        item.pending = (async()=>{
          let result
          try {
            const key = await resolveKey(credentials,source)
            result = key ? await request(source.baseUrl,key) : failure('NO_KEY')
          } catch { result=failure('CREDENTIAL_ERROR') }
          item.error=result.error
          if (result.budget) item.good={budget:result.budget,fetchedAt:new Date().toISOString()}
          else if (['HTTP_401','HTTP_403','NO_KEY','CREDENTIAL_ERROR'].includes(result.error.code)) item.good=undefined
          item.until=Date.now()+(result.error ? 300000 : 5000)
          item.pending=null
        })()
      }
      await item.pending
      if (!item.error) return action==='test' ? {ok:true,source,...item.good} : {...common,status:'ok',source,...item.good}
      last={...common,status:'error',error:item.error,source}
      if (item.good) stale ??= {...last,...item.good,stale:true}
    }
    if (noMatch)
      return {...common,...failure('NO_MATCHING_PROVIDER'),status:'unconfigured'}
    if (action==='test') return last ? {...last,ok:false} : failure('NO_SOURCE')
    return stale ?? last ?? {...common,status:'unconfigured'}
  }
  return async (endpoint,payload={})=>{
    try { return await run(endpoint.slice('llm-gateway-budget/'.length),payload) }
    catch { return failure('HOST_ERROR') }
  }
}

const name = 'llm-gateway-budget'
const inject = ['connection']

function apply(ctx,config) {
  ctx.inject(['settings'],child=> {
    child.effect(()=>child.settings.configure({auto:false},ctx.fiber))
  })
  const dispatch = createService(ctx,config)
  const handle = async (method,payload)=>({ok:true,value:await dispatch(method,payload)})
  // DSH 0.1.7 allows only one /api interceptor (owned by api-gateway).
  // Exact routes take precedence on the same authenticated Web/Desktop dispatcher.
  if (!ctx.connection.fetch?.register) {
    ctx.connection.rpc.intercept('/api',method=>method.startsWith(name+'/'),handle)
    return
  }
  for (const action of ['get','sources','test','save-config','set-credential']) {
    const method=name+'/'+action
    ctx.connection.fetch.register({path:'/api/'+method,methods:['POST'],requestBody:'buffered',
      async fetch(req) {
        let body
        try { body=await req.json() } catch {}
        if (body?.type!=='client-request' || body.method!==method || typeof body.rpcId!=='string')
          return new Response(null,{status:400})
        return Response.json({type:'server-response',rpcId:body.rpcId,result:await handle(method,body.payload)})
      }})
  }
}

export { name, inject, Config, apply }
