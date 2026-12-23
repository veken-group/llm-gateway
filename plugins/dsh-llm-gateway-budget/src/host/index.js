import { Config } from './config.js'
import { createService } from './service.js'
export const name = 'llm-gateway-budget'
export const inject = ['connection']
export { Config }
export function apply(ctx,config) {
  ctx.inject(['settings'],child=> {
    child.effect(()=>child.settings.configure({auto:false},ctx.fiber))
  })
  const dispatch = createService(ctx,config)
  const handle = async (method,payload)=>({ok:true,value:await dispatch(method,payload)})
  // DSH 0.1.7 allows only one /api interceptor (owned by api-gateway).
  // Exact routes take precedence on the same authenticated Web/Desktop dispatcher.
  if (!ctx.connection.fetch?.register) {
    ctx.connection.rpc.intercept('/api',method=>method.startsWith(name+'/'),handle)
    return
  }
  for (const action of ['get','sources','test','save-config','set-credential']) {
    const method=name+'/'+action
    ctx.connection.fetch.register({path:'/api/'+method,methods:['POST'],requestBody:'buffered',
      async fetch(req) {
        let body
        try { body=await req.json() } catch {}
        if (body?.type!=='client-request' || body.method!==method || typeof body.rpcId!=='string')
          return new Response(null,{status:400})
        return Response.json({type:'server-response',rpcId:body.rpcId,result:await handle(method,body.payload)})
      }})
  }
}
