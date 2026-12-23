export function makeStore(api,doc=document) {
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
