export function apiFor(ctx) {
  return async (method,payload={})=>{
    try {
      const r = await ctx.connection.rpc.call('/api','llm-gateway-budget/'+method,payload)
      if (r.ok) return r.value
    } catch {}
    return {status:'error',error:{code:'TRANSPORT'}}
  }
}
