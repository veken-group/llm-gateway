import { errorText } from './i18n.js'
import React from 'react'
import { createPortal } from 'react-dom'
import { money, tokens, percent, level, countdown, dateText } from './format.js'

export const h=React.createElement
export const box=(className,...children)=>h('div',{className},...children)
export const btn=(text,onClick,disabled=false,className='')=>h('button',{type:'button',onClick,disabled,className},text)
const row=(label,value)=>box('row',h('span',null,label),h('b',null,value))
const bar=b=>b?.utilization==null?null:h('span',{className:'track'},h('i',{style:{width:Math.min(100,Math.max(0,b.utilization*100))+'%'}}))
const icon=()=>h('svg',{width:18,height:18,viewBox:'0 0 24 24',fill:'none',stroke:'currentColor',strokeWidth:1.7,strokeLinejoin:'round','aria-hidden':true},
  h('path',{d:'M3 7V5l14-3v5M3 7h18v14H3zM21 12h-5a2 2 0 0 0 0 4h5'}))
export function amount(state,t) {
  const symbol=state.config?.currencySymbol || state.budget?.currencySymbol || '¥'
  return n=>n===null?t('unlimited'):money(n,symbol)
}
export function selector(candidates,value,onChange,t) {
  return h('select',{'aria-label':t('provider'),value,onChange:e=>onChange(e.target.value)},
    h('option',{value:''},t('auto')),...candidates.map(x=>h('option',{key:x.provider,value:x.provider},(x.matched?'✓ ':'')+x.displayName+' · '+x.provider)))
}
export function sourceText(x) {
  const name=x.displayName && x.displayName!==x.provider ? x.displayName+' ('+x.provider+')' : x.provider
  return [name,x.baseUrl,x.apiKeyEnv || (x.provider && 'llm-pi-ai/'+x.provider)].filter(Boolean).join(' · ')
}
export function Details({state:s,t,store,close}) {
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
export function SidebarWidget({wide,t,store}) {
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
