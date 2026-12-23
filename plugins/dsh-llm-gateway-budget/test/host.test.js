import test from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'node:http'
import {normalize,normalizeUrl} from '../src/host/config.js'
import {probe} from '../src/host/client.js'
import {createService} from '../src/host/service.js'
import {apply} from '../lib/index.js'

const secret='sk-synthetic-123456789'
const now=new Date().toISOString()
const q={limit:100,spent:12,remaining:88,utilization:.12,exceeded:false,unlimited:false,resetDuration:'1M',windowStart:now,nextResetAt:now,source:'logs'}
const entity={id:2,tpmLimit:null,rpmLimit:10,budget:q}
const pt={timestamp:now,requests:2,inputTokens:10,cachedTokens:5,outputTokens:8,totalTokens:23,cacheHitRate:1/3,cost:.04}
const u={requests:2,inputTokens:10,cachedTokens:5,outputTokens:8,totalTokens:23,cacheHitRate:1/3,cost:.04}
const rich={...u,successRequests:1,errorRequests:1,rateLimited429:0,avgLatencyMs:2480,p95LatencyMs:12950,avgRpm:2.7,avgTpm:156800,interval:'1h',series:[pt,pt]}
const response={asOf:now,currency:'CNY',currencySymbol:'¥',
  key:{...entity,alias:'demo',keyPrefix:'sk-abc-***',isActive:true,userName:'demo',userDisplayName:'Alex',key_hash:secret},
  team:{...entity,name:'test',code:'T'},effective:{...q,limitingScope:'team'},
  usage:{period:rich,last24h:u},extra:secret}
function clean(r){assert.doesNotMatch(JSON.stringify(r),/sk-synthetic|key_hash/);return r}
test('URL suffixes, invalid URLs, config bounds',()=>{
  for(const s of ['','/','/v1/','/anthropic/v1','/anthropic','/api/v1///']) assert.equal(normalizeUrl('https://demo/path'+s),'https://demo/path')
  for(const s of ['bad','file:///foo','https://x:y@demo','https://demo?token=1','https://demo/#x']) assert.throws(()=>normalizeUrl(s))
  for(const [n,want] of [[0,0],[2,15],[9000,3600]]) assert.equal(normalize({pollIntervalSec:n}).pollIntervalSec,want)
  assert.equal(normalize({warnThresholdPct:123}).warnThresholdPct,99)
})
test('real HTTP envelope, fallback, failures, timeout, redirects and malicious response',async t=>{
  const hits=[]
  const server=createServer((req,res)=>{
    hits.push(req.url)
    assert.equal(req.headers.authorization,'Bearer '+secret)
    assert.equal(req.headers.accept,'application/json')
    const mode=req.url.split('/')[1]
    if(mode==='spa' && req.url.includes('/api/')) return res.writeHead(200,{'Content-Type':'text/html'}).end('<html>')
    if(mode==='large') return res.writeHead(200,{'Content-Type':'application/json'}).end(JSON.stringify({data:response,padding:'界'.repeat(23000)}))
    if(mode==='slow') return
    if(mode==='redirect') return res.writeHead(302,{location:'/escape'}).end()
    if(mode==='bare' && req.url.includes('/api/')) return res.writeHead(404).end()
    if(Number(mode)) return res.writeHead(Number(mode)).end(secret)
    res.setHeader('content-type','application/json')
    res.end(JSON.stringify(mode==='bare'?response:mode==='bad'?{key:{alias:secret}}:{data:response}))
  })
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve))
  t.after(()=>{server.closeAllConnections();server.close()})
  const call=async mode=>clean(await probe('http://127.0.0.1:'+server.address().port+'/'+mode,secret,mode==='slow'?50:2000))
  for(const mode of ['portal','bare']) {
    const out = await call(mode)
    assert.equal(out.budget.effective.limitingScope,'team')
    assert.equal(out.budget.key.keyPrefix,'sk-abc-***')
    assert.equal(out.budget.usage.period.p95LatencyMs,12950)
    assert.equal(out.budget.usage.period.interval,'1h')
    assert.equal(out.budget.usage.period.series.length,2)
    assert.equal(out.budget.usage.last24h.p95LatencyMs,null)
    assert.deepEqual(out.budget.usage.last24h.series,[])
  }
  assert.deepEqual(hits,['/portal/api/v1/self/budget','/bare/api/v1/self/budget','/bare/v1/self/budget'])
  assert.equal((await call('spa')).budget.key.alias,'demo')
  assert.equal((await call('large')).error.code,'INVALID_RESPONSE')
  for(const mode of [401,500]) assert.equal((await call(mode)).error.code,'HTTP_'+mode)
  assert.equal((await call(404)).error.code,'ENDPOINT_NOT_FOUND')
  assert.equal((await call('slow')).error.code,'TIMEOUT')
  assert.equal((await call('bad')).error.code,'INVALID_RESPONSE')
  assert.equal((await call('redirect')).error.code,'NETWORK')
  assert(!hits.includes('/escape'))
})
test('priority discovery, credential record, negative cache, forced retry, stale and writes',async()=>{
  const rows=[{ns:'agent-default-model',value:{provider:'first'}},{ns:'llm-pi-ai',value:{providers:{
    second:{baseURL:'https://second/v1'},first:{baseURL:'https://first',apiKeyEnv:'FIRST_KEY'},bad:{baseURL:'file:///no'}}}}]
  const calls=[]
  let fail=false
  const ctx={credentials:{resolve:async name=>({value:secret}),readRecord:async id=>{
    assert.equal(id,'llm-pi-ai/second');return {kind:'api-key',key:secret}},
    describe:()=>({writable:true}),set:(ref,key)=>{assert.equal(key,secret)}},
    settings:{describe:opts=>{assert(opts.redactSecrets);return rows},writable:true,update:(ns,value)=>rows.push({ns,value})}}
  const service=createService(ctx,{matchBaseUrl:''},async(url,key)=>{
    assert.equal(key,secret);calls.push(url)
    return fail || url.endsWith('first')?{error:{code:'HTTP_500'}}:{budget:{demo:true}}
  })
  const rpc=async(name,p)=>clean(await service('llm-gateway-budget/'+name,p))
  assert.equal((await rpc('sources')).candidates[0].provider,'first')
  assert.equal((await rpc('get')).source.provider,'second')
  await rpc('get')
  assert.deepEqual(calls,['https://first','https://second'])
  await rpc('get',{force:true})
  assert.equal(calls.length,4)
  assert.equal((await rpc('test',{provider:'first'})).ok,false)
  assert.equal(calls.length,5)
  fail=true
  assert.equal((await rpc('get',{force:true})).stale,true)
  assert.equal((await rpc('test',{baseUrl:'https://other',apiKeyEnv:'FIRST_KEY'})).error.code,'UNTRUSTED_SOURCE')
  assert.equal((await rpc('set-credential',{apiKeyEnv:'BAD-NAME',apiKey:secret})).ok,false)
  assert.equal((await rpc('set-credential',{apiKeyEnv:'TEST',apiKey:secret,baseUrl:'ftp://bad'})).error.code,'INVALID_CONFIG')
  assert.equal((await rpc('set-credential',{apiKeyEnv:'TEST',apiKey:secret})).ok,true)
  fail=false
  assert.equal((await rpc('save-config',{provider:'second',pollIntervalSec:1,apiKey:secret})).config.pollIntervalSec,15)
  clean(rows)
  ctx.settings.writable=false
  assert.equal((await rpc('save-config',{})).error.code,'READ_ONLY')
  ctx.credentials.set=()=>{throw Error(secret)}
  assert.equal((await rpc('set-credential',{apiKeyEnv:'TEST',apiKey:secret})).ok,false)
})
test('only matched providers resolve keys, default priority, override and clear',async()=>{
  const origin='http://122.247.168.188:18080'
  assert.equal(normalize().matchBaseUrl,origin)
  const selected={provider:'xiaomi'}, providers={
    xiaomi:{baseURL:'https://xiaomi',apiKeyEnv:'X'},other:{baseURL:'https://other'},
    'veken-gateway':{baseURL:origin+'/v1',apiKeyEnv:'VEKEN_GATEWAY_API_KEY'},backup:{baseURL:origin+'/anthropic/v1',apiKeyEnv:'BACKUP'}}
  const keys=[],urls=[]
  const service=createService({settings:{describe:()=>[{ns:'agent-default-model',value:selected},{ns:'llm-pi-ai',value:{providers}}]},
    credentials:{resolve:name=>{keys.push(name);return {value:secret}}}}, {},async url=>{urls.push(url);return {budget:{}}})
  const rpc=async(method,p)=>clean(await service('llm-gateway-budget/'+method,p))
  assert.deepEqual((await rpc('sources')).candidates.map(x=>x.matched),[false,false,true,true])
  assert.equal((await rpc('get')).source.provider,'veken-gateway')
  selected.provider='backup'
  assert.equal((await rpc('get')).source.provider,'backup')
  delete providers.backup
  delete providers['veken-gateway']
  const miss=await rpc('get')
  assert.equal(miss.status,'unconfigured')
  assert.equal(miss.error.code,'NO_MATCHING_PROVIDER')
  assert.deepEqual(keys,['VEKEN_GATEWAY_API_KEY','BACKUP'])
  assert.deepEqual(urls,[origin,origin])
  assert.equal((await rpc('get',{provider:'xiaomi'})).source.matched,false)
  assert.equal((await rpc('test',{matchBaseUrl:''})).source.matched,true)
  assert.deepEqual(urls.slice(2),['https://xiaomi','https://xiaomi'])
})
test('Desktop SPA fallback, auth and missing key preserve matched source',async t=>{
  const origin='http://122.247.168.188:18080', paths=[]
  let primary=404, fallback='text/html', key=secret
  t.mock.method(globalThis,'fetch',async(url,options)=>{
    paths.push(url)
    const status=url.includes('/api/')?primary:200
    return new Response(' <!doctype html>'+secret,{status,headers:{'content-type':fallback}})
  })
  const service=createService({settings:{describe:()=>[{ns:'llm-pi-ai',value:{providers:{
    gateway:{baseURL:origin+'/api/v1',apiKeyEnv:'SYNTHETIC_DSH_REF'}}}}]},credentials:{resolve:()=>({value:key})}}, {})
  async function check(code){
    const r=clean(await service('llm-gateway-budget/get',{force:true}))
    assert.equal(r.status,'error')
    assert.equal(r.source.provider,'gateway')
    assert.equal(r.source.matched,true)
    assert.equal(r.error.code,code)
  }
  await check('ENDPOINT_NOT_FOUND')
  assert.deepEqual(paths,[origin+'/api/v1/self/budget',origin+'/v1/self/budget'])
  primary=200
  fallback='application/json'
  await check('ENDPOINT_NOT_FOUND')
  primary=401
  await check('HTTP_401')
  key=''
  await check('NO_KEY')
  assert.equal(paths.length,5)
})
test('interceptor fallback with no optional services',async()=>{
  let call
  apply({inject(){},connection:{rpc:{intercept(channel,match,handler){
    assert.equal(channel,'/api');assert(match('llm-gateway-budget/get'));assert(!match('other'));call=handler
  }}}},{})
  assert.equal((await call('llm-gateway-budget/get',{})).value.status,'unconfigured')
})

test('manual host reference, redaction, destination binding and request coalescing',async t=>{
  const keyName='DSH_LLM_GATEWAY_SYNTHETIC_FIXTURE'
  const prev=process.env[keyName]
  process.env[keyName]=secret
  t.after(()=>{if(prev===undefined) delete process.env[keyName];else process.env[keyName]=prev})
  let hits=0
  const server=createServer((req,res)=>{
    assert.equal(req.headers.authorization,'Bearer '+secret)
    hits++
    res.setHeader('content-type','application/json')
    res.end(JSON.stringify({...response,key:{...response.key,keyPrefix:secret,userName:secret}}))
  })
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve))
  t.after(()=>{server.closeAllConnections();server.close()})
  const baseUrl='http://127.0.0.1:'+server.address().port
  const rpc=createService({},{baseUrl,apiKeyEnv:keyName})
  const answers=clean(await Promise.all([rpc('llm-gateway-budget/get'),rpc('llm-gateway-budget/get')]))
  assert.equal(answers[0].budget.key.alias,'demo')
  assert.equal(answers[0].budget.key.keyPrefix,'')
  assert.equal(hits,1)
  assert.equal(clean(await rpc('llm-gateway-budget/test',{baseUrl:baseUrl+'/elsewhere'})).error.code,'UNTRUSTED_SOURCE')
  assert.equal(hits,1)
  assert.equal(clean(await rpc('llm-gateway-budget/test',{})).ok,true)
  assert.equal(hits,2)
})
