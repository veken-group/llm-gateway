import { normalizeUrl, validRef } from './config.js'

export function discover(rows,matchBaseUrl) {
  const value = ns => rows.find(row => row.ns === ns)?.value
  const selected = value('agent-default-model')?.provider
  const defaultProvider = typeof selected==='string' && !/sk-/i.test(selected) ? selected : undefined
  const candidates = []
  for (const [provider,p] of Object.entries(value('llm-pi-ai')?.providers ?? {})) {
    try {
      if (!p.baseURL || /sk-/i.test(provider)) continue
      const baseUrl = normalizeUrl(p.baseURL)
      candidates.push({kind:'provider',provider,baseUrl,matched:!matchBaseUrl || baseUrl===matchBaseUrl,
        displayName:typeof p.displayName === 'string' && !/sk-|bearer /i.test(p.displayName) ? p.displayName : provider,
        apiKeyEnv:validRef(p.apiKeyEnv) ? p.apiKeyEnv : undefined})
    } catch { /* Skip non-HTTP or credential-bearing URLs. */ }
  }
  candidates.sort((a,b)=> Number(b.provider===defaultProvider)-Number(a.provider===defaultProvider))
  return {defaultProvider,candidates}
}

// DSH's credentialRef and credentialKey are runtime identity brands with these grammars.
export async function resolveKey(credentials,source) {
  const ref = source.apiKeyEnv
  if (validRef(ref)) {
    let resolved
    try { resolved = await credentials?.resolve(ref) } catch {}
    const key = resolved?.value || (Object.hasOwn(process.env,ref) && process.env[ref])
    if (key) return key
  }
  if (source.provider && /^[a-z][a-z0-9-]*$/.test(source.provider)) {
    const r = await credentials?.readRecord?.('llm-pi-ai/'+source.provider)
    if (r?.kind === 'api-key' || !r?.kind) return r?.key || r?.apiKey || r?.value
  }
}
