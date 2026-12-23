import { createRequire } from 'node:module'
export const defaults = { matchBaseUrl:'http://122.247.168.188:18080/v1', baseUrl:'', apiKeyEnv:'', provider:'', pollIntervalSec:60, warnThresholdPct:75, criticalThresholdPct:90, currencySymbol:'' }
export const validRef = s => typeof s === 'string' && /^[A-Za-z_][A-Za-z0-9_]*$/.test(s)
export function normalizeUrl(s) {
  if (!s) return ''
  if (typeof s !== 'string' || !/^https?:\/\//i.test(s) || /sk-[a-z0-9_-]{8,}/i.test(decodeURIComponent(s))) throw Error('url')
  const url = new URL(s)
  if (!/^https?:$/.test(url.protocol) || url.username || url.password || /[?#\\]/.test(s)) throw Error('url')
  return url.origin + url.pathname.replace(/\/+$/, '').replace(/\/(?:anthropic(?:\/v1)?|api\/v1|v1)$/i,'').replace(/\/+$/, '')
}
export function normalize(raw={}) {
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
export const Config=hostSchema()
