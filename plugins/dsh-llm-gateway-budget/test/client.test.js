import test from 'node:test'
import assert from 'node:assert/strict'
import {runInNewContext} from 'node:vm'
import {readFileSync} from 'node:fs'
import {makeStore} from '../src/client/store.js'
import {bucketTime,compactTokens,costMoney,countdown,latency,level,money,percent,sparklineGeometry,teamLeafName,tokens} from '../src/client/format.js'

function documentStub(){
  return {head:{append(){}},createElement:()=>({remove(){}}),hidden:false,
    addEventListener(k,f){this[k]=f},removeEventListener(k){delete this[k]}}
}
test('client loader, locales, slots, wide and rail, reset and disposal',async()=>{
  let registration,words,reset
  const doc=documentStub(),disposers=[],slots={},calls=[]
  const React={createElement:(type,props,...children)=>({type,props,children}),useState:v=>[v,()=>{}],
    useSyncExternalStore:(_,read)=>read(),useRef:()=>({}),useEffect(){}}
  runInNewContext(readFileSync('lib/client.js','utf8'),{window:{__ModuleLoader__:{load:r=>registration=r}},document:doc,setTimeout,clearTimeout})
  assert.equal(registration.id,'dsh-llm-gateway-budget')
  const plugin=registration.factory(name=>{
    assert(['react','react-dom'].includes(name))
    return name==='react'?React:{createPortal(){}}
  })
  assert(plugin.inject.includes('connection'))
  const t=k=>words.en[k]
  const sampleSeries=[
    {timestamp:'2026-12-23T06:00:00Z',requests:10,inputTokens:1000,cachedTokens:9000,outputTokens:500,totalTokens:10500,cacheHitRate:.9,cost:.12},
    {timestamp:'2026-12-23T07:00:00Z',requests:25,inputTokens:2000,cachedTokens:18000,outputTokens:1000,totalTokens:21000,cacheHitRate:.9,cost:.31}
  ]
  const sampleUsage={requests:3913,successRequests:3784,errorRequests:128,rateLimited429:0,inputTokens:21300000,cachedTokens:203350000,
    outputTokens:1190000,totalTokens:225830000,cacheHitRate:.905,cost:59.3218,avgLatencyMs:2480,p95LatencyMs:12950,avgRpm:2.7,avgTpm:156800,
    interval:'1h',series:sampleSeries}
  plugin.apply({connection:{rpc:{async call(channel,method,p){
    assert.equal(channel,'/api');assert.equal(method,'llm-gateway-budget/get');calls.push(p)
    return {ok:true,value:{status:'ok',config:{pollIntervalSec:0,warnThresholdPct:75,criticalThresholdPct:90},
      budget:{currencySymbol:'¥',key:{alias:'demo',keyPrefix:'sk-abc',userDisplayName:'Alex',budget:{limit:100,spent:88,remaining:12,utilization:.88,resetDuration:'1M',source:'logs'}},
        team:{name:'集团总部 / 集团职能部门 / 数字智能中心 / 数字智能中心智能部',code:'oa-d688',tpmLimit:null,rpmLimit:null,budget:{limit:null,spent:0,remaining:null,utilization:null,unlimited:true,exceeded:false,resetDuration:'1M',source:'unavailable'}},
        effective:{remaining:12,spent:88,limit:100,utilization:.88,limitingScope:'team'},
        usage:{period:sampleUsage,last24h:sampleUsage}}}}
  }}},effect:f=>disposers.push(f()),inject(){},on(k,f){assert.equal(k,'connection/reset');reset=f},
    slots:{inject:(_,f)=>f(),register:(entry,render)=>{slots[entry.name]={entry,render}}},
    locale:{bind:()=>t,register(_,d){words=d;return ()=>{}}}})
  await new Promise(resolve=>setImmediate(resolve))
  assert.equal(words.zh.title,'预算余量')
  assert.equal(slots['settings.section'].entry.label(),'llm-gateway Budget')
  const {entry,render}=slots['sidebar.footer.action']
  const flatten=node=>!node||typeof node!=='object'?node:typeof node.type==='function'?flatten(node.type(node.props)):{...node,children:node.children?.map(flatten)}
  for (const wide of [true,false]){
    const button=render({...entry.inject(),wide,t}).children[0]
    assert.match(button.props.title,/Team limited/)
    assert.equal(button.props['data-level'],'warn')
    assert.equal(button.props.className,wide?'cb wide':'cb rail')
    if (wide) assert(JSON.stringify(flatten(button)).includes('cb-sp-side'))
  }
  const pageTree=JSON.stringify(flatten(slots['settings.section'].render({...slots['settings.section'].entry.inject(),t})))
  for (const needle of ['225.83M','90.5%','203.35M','3,913','¥59.3218','P95 12.95s','Avg 2.48s','cb-sp-page-tokens','cb-sp-page-cache','cb-sp-page-requests','cb-sp-page-cost','Team · 数字智能中心智能部','track ghost']) {
    assert(pageTree.includes(needle),'missing '+needle)
  }
  assert(!pageTree.includes('"Team · 集团总部'))
  assert(pageTree.includes('"title":"集团总部 / 集团职能部门 / 数字智能中心 / 数字智能中心智能部 / oa-d688"'))
  const source={provider:'veken-gateway',displayName:'veken',baseUrl:'http://122.247.168.188:18080',apiKeyEnv:'VEKEN_GATEWAY_API_KEY'}
  for(const [code,zh,en] of [['ENDPOINT_NOT_FOUND','接口未部署','No API'],['NO_MATCHING_PROVIDER','未匹配网关','No match'],
    ['NO_KEY','未配置密钥','No key'],['HTTP_401','密钥无效','Auth error'],['HTTP_403','密钥无效','Auth error'],
    ['NETWORK','连接失败','Offline'],['TIMEOUT','连接失败','Offline'],['INVALID_RESPONSE','响应异常','Bad data']]){
    for(const [lang,label] of [['zh',zh],['en',en]]){
      const t=k=>words[lang][k],store={read:()=>({error:{code},source})}
      const button=render({wide:true,t,store}).children[0]
      assert.equal(button.children[0].children.at(-1).children[0],label)
      assert(!button.props.title.includes(code))
      const details=slots['settings.section'].render({store,t}).children[0]
      const content=JSON.stringify(details.type(details.props))
      assert(content.includes('veken (veken-gateway) · '+source.baseUrl+' · '+source.apiKeyEnv))
      assert(!content.includes(t('setup')))
      if(code==='ENDPOINT_NOT_FOUND') assert(content.includes('/api/v1/self/budget'))
    }
  }
  reset();assert.equal(calls[1].force,true)
  disposers.reverse().forEach(f=>f())
  assert(!doc.visibilitychange)
})
test('store updates, visibility, stale lifecycle and late response suppression',async t=>{
  t.mock.timers.enable({apis:['Date','setTimeout'],now:100000})
  const doc=documentStub(),pending=[]
  const store=makeStore(()=>new Promise(r=>pending.push(r)),doc)
  const changes=[]
  store.subscribe(()=>changes.push(store.read().status))
  assert.equal(store.read().status,'loading')
  const a=store.refresh(),b=store.refresh(true)
  pending.pop()({status:'ok',config:{pollIntervalSec:15}});await b
  pending.pop()({status:'error'});await a
  assert.equal(store.read().status,'ok')
  doc.hidden=true;doc.visibilitychange();t.mock.timers.tick(20000);assert.equal(pending.length,0)
  doc.hidden=false;doc.visibilitychange();assert.equal(pending.length,1)
  pending.pop()({status:'unconfigured'});await Promise.resolve()
  store.finished();store.finished();t.mock.timers.tick(5000)
  assert.equal(pending.length,1)
  pending.pop()({status:'error'});await Promise.resolve()
  assert(changes.includes('unconfigured'));assert.equal(store.read().status,'error')
  store.stop()
})
test('thresholds, exceeded zero cap and formatting',()=>{
  const c={warnThresholdPct:75,criticalThresholdPct:90}
  assert.equal(level({utilization:.75},c),'warn')
  assert.equal(level({utilization:.90},c),'critical')
  assert.equal(level({utilization:0,exceeded:true},c),'critical')
  assert.equal(level({utilization:null},c),'normal')
  assert.equal(level({utilization:.8},undefined),'warn')
  assert.equal(percent(1.25),'125%')
  assert.equal(tokens(512),'512')
  assert.equal(compactTokens(225830000),'225.83M')
  assert.equal(compactTokens(156800),'156.8K')
  assert.equal(compactTokens(1500000000),'1.50B')
  assert.equal(costMoney(59.3218,'¥'),'¥59.3218')
  assert.equal(costMoney(0.00001,'¥'),'<¥0.0001')
  assert.equal(latency(12950),'12.95s')
  assert.equal(latency(420),'420ms')
  assert.notEqual(bucketTime('2026-12-23T08:00:00Z','1h'),'—')
  assert.equal(teamLeafName('集团总部 / 集团职能部门 / 数字智能中心 / 数字智能中心智能部'),'数字智能中心智能部')
  assert.equal(teamLeafName('维科技术 / 东莞基地 / SMT（直属）'),'SMT')
  assert.equal(teamLeafName('研发部'),'研发部')
  assert.equal(teamLeafName(''),'')
  assert.match(money(1.2,'¥'),/^¥1[.,]20$/)
  assert.equal(countdown(new Date(Date.now()+61000).toISOString(),k=>k),'2minutes')
  const g0=sparklineGeometry([0,0,0],84,32)
  assert.equal(g0.pts.length,3);assert.equal(g0.last.y,29)
  const g1=sparklineGeometry([10,40,25,100],84,32)
  assert.match(g1.line,/^M 3 29 C /);assert.match(g1.area,/Z$/);assert.equal(g1.last.y,3)
  assert.equal(sparklineGeometry([],84,32).line,'')
})
