import { apiFor } from './api.js'
import { dictionaries } from './i18n.js'
import { css } from './styles.js'
import { makeStore } from './store.js'
import { SidebarWidget } from './SidebarWidget.js'
import { SettingsSection } from './SettingsSection.js'

export const inject=['connection','locale','slots']
export function apply(ctx) {
  const ns='llm-gateway-budget', api=apiFor(ctx)
  ctx.effect(()=>ctx.locale.register(ns,dictionaries))
  const t=ctx.locale.bind(ns)
  const store=makeStore(api)
  ctx.effect(()=>{
    const style=document.createElement('style')
    style.textContent=css
    document.head.append(style)
    return ()=>{store.stop();style.remove()}
  })
  function register(name,Component,options) {
    ctx.slots.inject(name,()=>ctx.slots.register({name,id:ns,locale:ns,
      inject:()=>({store,api}),...options},Component))
  }
  register('sidebar.footer.action',SidebarWidget,{})
  register('settings.section',SettingsSection,{order:45,label:()=>t('nav')})
  ctx.on('connection/reset',()=>store.refresh(true))
  ctx.inject(['remote'],child=>{
    child.effect(()=>child.remote.$on('api-session/status',(_,running)=>{if (!running) store.finished()}))
  })
  store.refresh()
}
