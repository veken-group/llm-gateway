import { InfraError, useInfraSession } from 'v-nuxt-ui/infra'
import type {
  AuditLogDetailDTO,
  AuditLogSummaryDTO,
  GatewayNodeDTO,
  KeyMutationResponseDTO,
  KeyRevealAuditDTO,
  KeyRevealResponseDTO,
  KeySecretResponseDTO,
  ListEnvelope,
  ModelDTO,
  ModelPackageDTO,
  PackageImpactPreviewDTO,
  ProviderDTO,
  ReconcileResultDTO,
  StepUpResponseDTO,
  SyncSummaryDTO,
  SyncTaskDTO,
  TeamDTO,
  TeamPackagePreviewDTO,
  UsageBreakdownRowDTO,
  UsageOverviewDTO,
  UsageTimeseriesDTO,
  UserDTO,
  VirtualKeyDTO
} from '~/types/api'

type SessionInstance = ReturnType<typeof useInfraSession>
let sharedSession: SessionInstance | null = null

const SESSION_STORAGE_KEY = 'llm-gateway-admin-session'
const LEGACY_SESSION_STORAGE_KEY = 'closeai-admin-session'

function migrateLegacySessionStorage() {
  if (!import.meta.client) return
  try {
    if (!window.localStorage.getItem(SESSION_STORAGE_KEY)) {
      const legacy = window.localStorage.getItem(LEGACY_SESSION_STORAGE_KEY)
      if (legacy) {
        window.localStorage.setItem(SESSION_STORAGE_KEY, legacy)
        window.localStorage.removeItem(LEGACY_SESSION_STORAGE_KEY)
      }
    }
  } catch {
    // ignore storage access issues
  }
}

export function useGatewaySession(): SessionInstance {
  if (!sharedSession) {
    migrateLegacySessionStorage()
    const config = useRuntimeConfig()
    sharedSession = useInfraSession({
      baseURL: config.public.apiBase || '/api/v1',
      storageKey: SESSION_STORAGE_KEY
    })
  }
  return sharedSession
}

function buildQuery(params?: Record<string, string | number | boolean | null | undefined>): string {
  if (!params) return ''
  const sp = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== '') {
      sp.set(k, String(v))
    }
  }
  const qs = sp.toString()
  return qs ? `?${qs}` : ''
}

export function extractErrorMessage(err: unknown, fallback = 'Request failed'): string {
  if (err instanceof InfraError) {
    return err.failure?.error?.message || err.message || fallback
  }
  if (err instanceof Error) return err.message || fallback
  return fallback
}

export function useGatewayApi() {
  const session = useGatewaySession()
  const req = session.client.request

  const getAccessToken = (): string => {
    if (!import.meta.client) return ''
    try {
      const raw = window.localStorage.getItem('llm-gateway-admin-session')
      if (!raw) return ''
      const parsed = JSON.parse(raw) as {
        accessToken?: string
        tokens?: { accessToken?: string }
      }
      return parsed?.tokens?.accessToken || parsed?.accessToken || ''
    } catch {
      return ''
    }
  }

  // v-nuxt-ui's createInfraClient skips auto-refresh for /auth/* paths and raw fetch calls.
  // Triggering a lightweight non-/auth/ request runs useInfraSession's locked refresh flow.
  const refreshSessionAccessToken = async (): Promise<boolean> => {
    if (!session.authenticated.value) return false
    try {
      await req('/nodes', 'GET')
      return Boolean(getAccessToken())
    } catch {
      return false
    }
  }

  const requestAuthEndpointWithRefresh = async <T>(path: string, method: string, body?: unknown): Promise<T> => {
    try {
      return await req<T>(path, method, body)
    } catch (err) {
      if (err instanceof InfraError && err.status === 401 && err.reason === 'auth.access_token_invalid') {
        const refreshed = await refreshSessionAccessToken()
        if (refreshed) {
          return await req<T>(path, method, body)
        }
      }
      throw err
    }
  }

  return {
    session,

    // Gateway Nodes
    listNodes: () => req<ListEnvelope<GatewayNodeDTO>>('/nodes', 'GET'),
    createNode: (body: {
      name: string
      baseUrl: string
      adminUsername?: string
      adminPassword?: string
      isPrimary?: boolean
      isActive?: boolean
    }) => req<GatewayNodeDTO>('/nodes', 'POST', body),
    updateNode: (id: number, body: {
      name?: string
      baseUrl?: string
      adminUsername?: string
      adminPassword?: string
      isPrimary?: boolean
      isActive?: boolean
    }) => req<GatewayNodeDTO>(`/nodes/${id}`, 'PUT', body),
    deleteNode: (id: number) => req<{ deleted: boolean }>(`/nodes/${id}`, 'DELETE'),
    healthCheckNode: (id: number) => req<GatewayNodeDTO>(`/nodes/${id}/health-check`, 'POST'),
    reconcileNode: (id: number) => req<ReconcileResultDTO>(`/nodes/${id}/reconcile`, 'POST'),

    // Providers
    listProviders: () => req<ListEnvelope<ProviderDTO>>('/providers', 'GET'),
    createProvider: (body: {
      name: string
      displayName: string
      providerType: 'openai' | 'anthropic' | 'custom'
      baseProviderType?: string
      baseUrl?: string
      apiKey: string
      allowPrivateNetwork?: boolean
      isActive?: boolean
    }) => req<{ provider: ProviderDTO, syncSummary: SyncSummaryDTO }>('/providers', 'POST', body),
    updateProvider: (id: number, body: {
      displayName?: string
      providerType?: 'openai' | 'anthropic' | 'custom'
      baseProviderType?: string
      baseUrl?: string
      apiKey?: string
      allowPrivateNetwork?: boolean
      isActive?: boolean
    }) => req<{ provider: ProviderDTO, syncSummary: SyncSummaryDTO }>(`/providers/${id}`, 'PUT', body),
    deleteProvider: (id: number) => req<{ deleted: boolean }>(`/providers/${id}`, 'DELETE'),
    syncProvider: (id: number) => req<SyncSummaryDTO>(`/providers/${id}/sync`, 'POST'),

    // Models
    listModels: (params?: { providerId?: number, active?: boolean, search?: string }) =>
      req<ListEnvelope<ModelDTO>>(`/models${buildQuery(params)}`, 'GET'),
    createModel: (body: {
      providerId: number
      modelKey: string
      displayName: string
      upstreamModel?: string
      contextWindow?: number
      inputPricePer1m?: number
      cachedPricePer1m?: number
      outputPricePer1m?: number
      isActive?: boolean
    }) => req<ModelDTO>('/models', 'POST', body),
    updateModel: (id: number, body: {
      displayName?: string
      upstreamModel?: string
      contextWindow?: number
      inputPricePer1m?: number
      cachedPricePer1m?: number
      outputPricePer1m?: number
      isActive?: boolean
    }) => req<ModelDTO>(`/models/${id}`, 'PUT', body),
    deleteModel: (id: number) => req<{ deleted: boolean }>(`/models/${id}`, 'DELETE'),

    // Model Packages
    listPackages: () => req<ListEnvelope<ModelPackageDTO>>('/packages', 'GET'),
    createPackage: (body: {
      code: string
      name: string
      description?: string
      modelIds: number[]
      isActive?: boolean
    }) => req<ModelPackageDTO>('/packages', 'POST', body),
    updatePackage: (id: number, body: {
      name?: string
      description?: string
      isActive?: boolean
    }) => req<{ package: ModelPackageDTO, affectedKeyCount: number, syncSummary: SyncSummaryDTO }>(`/packages/${id}`, 'PUT', body),
    updatePackageModels: (id: number, modelIds: number[]) =>
      req<{ package: ModelPackageDTO, affectedTeamCount: number, affectedKeyCount: number, syncSummary: SyncSummaryDTO }>(
        `/packages/${id}/models`,
        'PUT',
        { modelIds }
      ),
    previewPackageImpact: (id: number, modelIds: number[]) =>
      req<PackageImpactPreviewDTO>(`/packages/${id}/preview-impact`, 'POST', { modelIds }),
    deletePackage: (id: number) => req<{ deleted: boolean }>(`/packages/${id}`, 'DELETE'),

    // Teams
    listTeams: () => req<ListEnvelope<TeamDTO>>('/teams', 'GET'),
    createTeam: (body: {
      code: string
      name: string
      description?: string
      budgetUsd?: number | null
      budgetResetDuration?: string
      tpmLimit?: number | null
      rpmLimit?: number | null
      packageIds?: number[]
      isActive?: boolean
    }) => req<{ team: TeamDTO, syncSummary: SyncSummaryDTO }>('/teams', 'POST', body),
    updateTeam: (id: number, body: {
      name?: string
      description?: string
      budgetUsd?: number | null
      budgetResetDuration?: string
      tpmLimit?: number | null
      rpmLimit?: number | null
      isActive?: boolean
    }) => req<{ team: TeamDTO, syncSummary: SyncSummaryDTO }>(`/teams/${id}`, 'PUT', body),
    updateTeamPackages: (id: number, packageIds: number[]) =>
      req<{ team: TeamDTO, affectedKeyCount: number, syncSummary: SyncSummaryDTO }>(`/teams/${id}/packages`, 'PUT', { packageIds }),
    previewTeamPackages: (id: number, packageIds: number[]) =>
      req<TeamPackagePreviewDTO>(`/teams/${id}/preview-packages`, 'POST', { packageIds }),
    deleteTeam: (id: number) => req<{ deleted: boolean }>(`/teams/${id}`, 'DELETE'),

    // Users
    listUsers: (params?: { teamId?: number, search?: string }) =>
      req<ListEnvelope<UserDTO>>(`/users${buildQuery(params)}`, 'GET'),
    createUser: (body: {
      username: string
      displayName: string
      email?: string
      teamId?: number | null
      isActive?: boolean
    }) => req<UserDTO>('/users', 'POST', body),
    updateUser: (id: number, body: {
      displayName?: string
      email?: string
      teamId?: number | null
      isActive?: boolean
    }) => req<UserDTO>(`/users/${id}`, 'PUT', body),
    deleteUser: (id: number) => req<{ deleted: boolean }>(`/users/${id}`, 'DELETE'),

    // Virtual Keys
    listKeys: (params?: { teamId?: number, userId?: number, active?: boolean, syncStatus?: string, search?: string }) =>
      req<ListEnvelope<VirtualKeyDTO>>(`/keys${buildQuery(params)}`, 'GET'),
    getKey: (id: number) => req<VirtualKeyDTO>(`/keys/${id}`, 'GET'),
    createKey: (body: {
      userId: number
      teamId?: number | null
      alias: string
      description?: string
      budgetUsd?: number | null
      budgetResetDuration?: string
      tpmLimit?: number | null
      rpmLimit?: number | null
      extraModelIds?: number[]
    }) => req<KeySecretResponseDTO>('/keys', 'POST', body),
    updateKey: (id: number, body: {
      alias?: string
      description?: string
      teamId?: number | null
      budgetUsd?: number | null
      budgetResetDuration?: string
      tpmLimit?: number | null
      rpmLimit?: number | null
      isActive?: boolean
    }) => req<KeyMutationResponseDTO>(`/keys/${id}`, 'PUT', body),
    updateKeyExtraModels: (id: number, modelIds: number[]) =>
      req<KeyMutationResponseDTO>(`/keys/${id}/extra-models`, 'PUT', { modelIds }),
    addKeyExtraModel: (id: number, modelId: number) =>
      req<KeyMutationResponseDTO>(`/keys/${id}/extra-models/${modelId}`, 'POST'),
    removeKeyExtraModel: (id: number, modelId: number) =>
      req<KeyMutationResponseDTO>(`/keys/${id}/extra-models/${modelId}`, 'DELETE'),
    rotateKey: (id: number) => req<KeySecretResponseDTO>(`/keys/${id}/rotate`, 'POST'),
    revokeKey: (id: number) => req<KeyMutationResponseDTO>(`/keys/${id}/revoke`, 'POST'),
    syncKey: (id: number) => req<KeyMutationResponseDTO>(`/keys/${id}/sync`, 'POST'),

    // Step-Up Authentication & Privileged Key Reveal
    verifyStepUp: (password: string, purpose: 'key_reveal' = 'key_reveal') =>
      requestAuthEndpointWithRefresh<StepUpResponseDTO>('/auth/step-up', 'POST', { password, purpose }),
    revokeStepUp: () => requestAuthEndpointWithRefresh<{ revoked: boolean }>('/auth/step-up/revoke', 'POST', {}),
    async revealKey(id: number, stepUpToken: string, reason = ''): Promise<KeyRevealResponseDTO> {
      const config = useRuntimeConfig()
      const base = (config.public.apiBase || '/api/v1').replace(/\/$/, '')
      const execute = async () => {
        const accessToken = getAccessToken()
        const resp = await fetch(`${base}/keys/${id}/reveal`, {
          method: 'POST',
          cache: 'no-store',
          headers: {
            'Content-Type': 'application/json',
            ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
            ...(stepUpToken ? { 'X-LLM-Gateway-Step-Up-Token': stepUpToken } : {})
          },
          body: JSON.stringify({ reason })
        })
        const payload = await resp.json().catch(() => null) as Record<string, any> | null
        if (!resp.ok || payload?.success === false) {
          const failure = payload && typeof payload === 'object' && payload.error
            ? payload
            : {
                success: false,
                error: {
                  kind: resp.status === 403 ? 'permission_denied' : resp.status === 429 ? 'rate_limited' : 'unknown',
                  reason: payload?.reason || 'key.reveal_failed',
                  message: payload?.message || `Reveal failed (${resp.status})`
                }
              }
          throw new InfraError(resp.status, failure as any)
        }
        return payload?.data as KeyRevealResponseDTO
      }
      try {
        return await execute()
      } catch (err) {
        if (err instanceof InfraError && err.status === 401 && err.reason === 'auth.access_token_invalid') {
          const refreshed = await refreshSessionAccessToken()
          if (refreshed) {
            return await execute()
          }
        }
        throw err
      }
    },
    listKeyRevealAudits: (params?: { page?: number, pageSize?: number, keyId?: number, outcome?: string, action?: string }) =>
      req<ListEnvelope<KeyRevealAuditDTO>>(`/audit/key-reveals${buildQuery(params)}`, 'GET'),

    // Sync Tasks
    listSyncTasks: (params?: { page?: number, pageSize?: number, status?: string, entityType?: string, nodeId?: number }) =>
      req<ListEnvelope<SyncTaskDTO>>(`/sync-tasks${buildQuery(params)}`, 'GET'),
    retrySyncTask: (id: number) => req<SyncTaskDTO>(`/sync-tasks/${id}/retry`, 'POST'),

    // Usage Analytics
    getUsageOverview: (params?: { startTime?: string, endTime?: string, teamId?: number, keyId?: number, model?: string }) =>
      req<UsageOverviewDTO>(`/usage/overview${buildQuery(params)}`, 'GET'),
    getUsageTimeseries: (params?: {
      startTime?: string
      endTime?: string
      interval?: '1m' | '5m' | '15m' | '1h' | '1d'
      teamId?: number
      keyId?: number
      model?: string
    }) => req<UsageTimeseriesDTO>(`/usage/timeseries${buildQuery(params)}`, 'GET'),
    getUsageBreakdown: (params: {
      groupBy: 'key' | 'team' | 'model'
      startTime?: string
      endTime?: string
      teamId?: number
      keyId?: number
      model?: string
      limit?: number
    }) => req<{ groupBy: string, items: UsageBreakdownRowDTO[] }>(`/usage/breakdown${buildQuery(params)}`, 'GET'),

    // Audit Logs
    listLogs: (params?: {
      page?: number
      pageSize?: number
      startTime?: string
      endTime?: string
      keyId?: number
      teamId?: number
      model?: string
      status?: string
      search?: string
    }) => req<ListEnvelope<AuditLogSummaryDTO>>(`/logs${buildQuery(params)}`, 'GET'),
    getLogDetail: (id: string, redact = true) =>
      req<AuditLogDetailDTO>(`/logs/${encodeURIComponent(id)}${buildQuery({ redact })}`, 'GET'),
    async downloadLogsExport(params: {
      format: 'ndjson' | 'csv'
      startTime?: string
      endTime?: string
      keyId?: number
      teamId?: number
      model?: string
      status?: string
    }) {
      const config = useRuntimeConfig()
      const base = (config.public.apiBase || '/api/v1').replace(/\/$/, '')
      const url = `${base}/logs/export${buildQuery(params)}`
      const fetchExport = async () => {
        const token = getAccessToken()
        return await fetch(url, {
          headers: token ? { Authorization: `Bearer ${token}` } : {}
        })
      }
      let resp = await fetchExport()
      if (resp.status === 401) {
        const refreshed = await refreshSessionAccessToken()
        if (refreshed) {
          resp = await fetchExport()
        }
      }
      if (!resp.ok) {
        throw new Error(`Export failed (${resp.status})`)
      }
      const blob = await resp.blob()
      const dlUrl = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = dlUrl
      a.download = `llm-gateway-audit-logs.${params.format}`
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
      URL.revokeObjectURL(dlUrl)
    }
  }
}

export function formatTokens(n: number | null | undefined): string {
  const val = Number(n || 0)
  if (val >= 1_000_000_000) return `${(val / 1_000_000_000).toFixed(2)}B`
  if (val >= 1_000_000) return `${(val / 1_000_000).toFixed(2)}M`
  if (val >= 1_000) return `${(val / 1_000).toFixed(1)}K`
  return val.toLocaleString()
}

export function formatUsd(n: number | null | undefined): string {
  const val = Number(n || 0)
  if (val > 0 && val < 0.0001) return '<¥0.0001'
  return `¥${val.toFixed(4)}`
}

export function formatPercent(rate: number | null | undefined): string {
  const val = Number(rate || 0)
  return `${(val * 100).toFixed(1)}%`
}

export function formatLatency(ms: number | null | undefined): string {
  const val = Number(ms || 0)
  if (val >= 1000) return `${(val / 1000).toFixed(2)}s`
  return `${Math.round(val)}ms`
}

export function formatTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString()
}
