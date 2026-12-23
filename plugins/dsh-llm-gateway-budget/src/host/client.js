// Project only the Phase 1 fields. Never forward upstream bodies or exception text.
export function project(raw,secret) {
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

export async function probe(baseUrl,key,timeout=5000) {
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
