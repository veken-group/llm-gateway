import { normalize, validRef } from './config.js'
import { discover, resolveKey } from './discovery.js'
import { probe } from './client.js'

const failure = code => ({ok:false,status:'error',error:{code,message:code}})
export function createService(ctx,initial,request=probe) {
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
