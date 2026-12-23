import test from 'node:test'
import assert from 'node:assert/strict'
import {runInNewContext} from 'node:vm'
import {readFileSync} from 'node:fs'
import {makeStore} from '../src/client/store.js'
import {countdown,level,money,percent,tokens} from '../src/client/format.js'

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
  assert.equal(registration.id,'dsh-closeai-budget')
  const plugin=registration.factory(name=>{
    assert(['react','react-dom'].includes(name))
    return name==='react'?React:{createPortal(){}}
  })
  assert(plugin.inject.includes('connection'))
  const t=k=>words.en[k]
  plugin.apply({connection:{rpc:{async call(channel,method,p){
    assert.equal(channel,'/api');assert.equal(method,'closeai-budget/get');calls.push(p)
    return {ok:true,value:{status:'ok',config:{pollIntervalSec:0,warnThresholdPct:75,criticalThresholdPct:90},
      budget:{effective:{remaining:12,spent:88,limit:100,utilization:.88,limitingScope:'team'}}}}
  }}},effect:f=>disposers.push(f()),inject(){},on(k,f){assert.equal(k,'connection/reset');reset=f},
    slots:{inject:(_,f)=>f(),register:(entry,render)=>{slots[entry.name]={entry,render}}},
    locale:{bind:()=>t,register(_,d){words=d;return ()=>{}}}})
  await new Promise(resolve=>setImmediate(resolve))
  assert.equal(words.zh.title,'预算余量')
  assert.equal(slots['settings.section'].entry.label(),'CloseAI Budget')
  const {entry,render}=slots['sidebar.footer.action']
  for (const wide of [true,false]){
    const button=render({...entry.inject(),wide,t}).children[0]
    assert.match(button.props.title,/Team limited/)
    assert.equal(button.props['data-level'],'warn')
    assert.equal(button.props.className,wide?'cb wide':'cb rail')
  }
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
  assert.match(money(1.2,'¥'),/^¥1[.,]20$/)
  assert.equal(countdown(new Date(Date.now()+61000).toISOString(),k=>k),'2minutes')
})
