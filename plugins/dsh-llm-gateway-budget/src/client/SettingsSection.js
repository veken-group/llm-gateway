import { errorText } from './i18n.js'
import React from 'react'
import { h,box,btn,selector,Details,amount,sourceText } from './SidebarWidget.js'

function editable(config) {
  return config?.matchBaseUrl==='http://122.247.168.188:18080'
    ? {...config,matchBaseUrl:config.matchBaseUrl+'/v1'} : config
}
export function SettingsSection({t,store,api}) {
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
