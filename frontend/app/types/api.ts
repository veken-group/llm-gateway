export interface ModelBriefDTO {
  id: number
  providerId: number
  providerName: string
  modelKey: string
  fullModelName: string
  displayName: string
  isActive: boolean
}

export interface SyncSummaryDTO {
  total: number
  succeeded: number
  failed: number
  errors?: string[]
}

export interface GatewayNodeDTO {
  id: number
  name: string
  baseUrl: string
  adminUsername: string
  hasAdminPassword: boolean
  isPrimary: boolean
  isActive: boolean
  healthStatus: 'unknown' | 'healthy' | 'unhealthy'
  version: string
  lastHealthCheckAt: string | null
  lastError: string
  syncedKeyCount: number
  failedKeyCount: number
  createdAt: string
  updatedAt: string
}

export interface ReconcileResultDTO {
  nodeId: number
  providersSynced: number
  teamsSynced: number
  keysSynced: number
  failedCount: number
  errors: string[]
}

export interface ProviderDTO {
  id: number
  name: string
  displayName: string
  providerType: 'openai' | 'anthropic' | 'custom'
  baseProviderType: 'openai' | 'anthropic' | string
  baseUrl: string
  apiKeyMasked: string
  allowPrivateNetwork: boolean
  isActive: boolean
  createdAt: string
  updatedAt: string
}

export interface ModelDTO {
  id: number
  providerId: number
  providerName: string
  providerDisplayName: string
  modelKey: string
  fullModelName: string
  displayName: string
  upstreamModel: string
  contextWindow: number
  inputPricePer1m: number
  cachedPricePer1m: number
  outputPricePer1m: number
  isActive: boolean
  createdAt: string
  updatedAt: string
}

export interface ModelPackageTeamBrief {
  id: number
  code: string
  name: string
  keyCount: number
}

export interface ModelPackageDTO {
  id: number
  code: string
  name: string
  description: string
  isActive: boolean
  models: ModelBriefDTO[]
  assignedTeams: ModelPackageTeamBrief[]
  affectedKeyCount: number
  createdAt: string
  updatedAt: string
}

export interface PackageImpactPreviewDTO {
  packageId: number
  addedModels: ModelBriefDTO[]
  removedModels: ModelBriefDTO[]
  affectedTeams: ModelPackageTeamBrief[]
  affectedKeyCount: number
  keysRetainingRemovedViaExtra: number
}

export interface TeamPackageBrief {
  id: number
  code: string
  name: string
  modelCount: number
}

export interface TeamDTO {
  id: number
  code: string
  name: string
  description: string
  budgetUsd: number | null
  budgetResetDuration: string
  tpmLimit: number | null
  rpmLimit: number | null
  isActive: boolean
  packages: TeamPackageBrief[]
  inheritedModels: ModelBriefDTO[]
  memberCount: number
  keyCount: number
  createdAt: string
  updatedAt: string
}

export interface TeamPackagePreviewDTO {
  teamId: number
  addedModels: ModelBriefDTO[]
  removedModels: ModelBriefDTO[]
  affectedKeyCount: number
  keysRetainingRemovedViaExtra: number
}

export interface UserDTO {
  id: number
  username: string
  displayName: string
  email: string
  teamId: number | null
  teamName: string | null
  isActive: boolean
  keyCount: number
  createdAt: string
  updatedAt: string
}

export interface InheritedModelDTO extends ModelBriefDTO {
  sourcePackageCodes: string[]
}

export interface EffectiveModelDTO extends ModelBriefDTO {
  sources: ('team_package' | 'key_extra')[]
}

export interface KeyNodeBindingDTO {
  nodeId: number
  nodeName: string
  externalVkId: string
  syncStatus: string
  syncedModels: string[]
  lastSyncedAt: string | null
  lastError: string
}

export interface VirtualKeyDTO {
  id: number
  userId: number
  userName: string
  userDisplayName: string
  teamId: number | null
  teamCode: string | null
  teamName: string | null
  alias: string
  description: string
  keyPrefix: string
  budgetUsd: number | null
  budgetResetDuration: string
  tpmLimit: number | null
  rpmLimit: number | null
  isActive: boolean
  revokedAt: string | null
  syncStatus: 'pending' | 'synced' | 'partial_failed' | 'failed'
  lastSyncedAt: string | null
  lastSyncError: string
  inheritedModels: InheritedModelDTO[]
  extraModels: ModelBriefDTO[]
  effectiveModels: EffectiveModelDTO[]
  nodeBindings: KeyNodeBindingDTO[]
  createdAt: string
  updatedAt: string
}

export interface KeySecretResponseDTO {
  key: VirtualKeyDTO
  plaintextKey: string
  syncSummary: SyncSummaryDTO
}

export interface KeyMutationResponseDTO {
  key: VirtualKeyDTO
  syncSummary: SyncSummaryDTO
}

export interface StepUpResponseDTO {
  stepUpToken: string
  purpose: string
  expiresAt: string
  ttlSeconds: number
}

export interface KeyRevealResponseDTO {
  keyId: number
  alias: string
  keyPrefix: string
  plaintextKey: string
}

export interface KeyRevealAuditDTO {
  id: number
  adminUserId: number
  adminUsername: string
  virtualKeyId: number | null
  virtualKeyAlias: string
  action: 'step_up_auth' | 'reveal_copy' | string
  outcome: 'succeeded' | 'denied_password' | 'denied_step_up' | 'denied_rate_limit' | 'denied_revoked' | 'denied_unavailable' | string
  clientIp: string
  userAgent: string
  reason: string
  createdAt: string
}

export interface SyncTaskDTO {
  id: number
  taskType: string
  entityType: string
  entityId: number
  gatewayNodeId: number
  nodeName?: string
  idempotencyKey: string
  status: 'pending' | 'running' | 'succeeded' | 'retrying' | 'failed'
  attempts: number
  maxAttempts: number
  nextRetryAt: string
  lastError: string
  createdAt: string
  updatedAt: string
}

export interface UsageSummaryDTO {
  totalRequests: number
  successRequests: number
  errorRequests: number
  rateLimited429Requests: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  totalCostUsd: number
  avgLatencyMs: number
  p95LatencyMs: number
  avgRpm: number
  avgTpm: number
}

export interface UsageBreakdownRowDTO {
  key: string
  label: string
  subLabel?: string
  requests: number
  successRequests: number
  errorRequests: number
  rateLimited429: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  costUsd: number
  avgLatencyMs: number
}

export interface UsageOverviewDTO {
  summary: UsageSummaryDTO
  topKeys: UsageBreakdownRowDTO[]
  modelDistribution: UsageBreakdownRowDTO[]
  teamDistribution: UsageBreakdownRowDTO[]
  nodeHealth: {
    total: number
    healthy: number
    unhealthy: number
    unknown: number
  }
}

export interface UsageTimePointDTO {
  timestamp: string
  requests: number
  successRequests: number
  errorRequests: number
  rateLimited429: number
  rpm: number
  tpm: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  costUsd: number
  avgLatencyMs: number
}

export interface UsageTimeseriesDTO {
  interval: string
  points: UsageTimePointDTO[]
}

export interface AuditLogSummaryDTO {
  id: string
  timestamp: string
  virtualKeyId: number | null
  externalVkId: string
  keyAlias: string
  userName: string
  teamId: number | null
  teamName: string
  provider: string
  model: string
  status: string
  httpStatus: number | null
  stream: boolean
  latencyMs: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  totalTokens: number
  cacheHitRate: number
  costUsd: number
  contentSummary: string
  toolCallNames: string[]
  hasError: boolean
  errorSummary: string
  messageFingerprint: string
}

export interface AuditSystemBlockDTO {
  index: number
  charLength: number
  preview: string
  content: string
}

export interface AuditMessageDTO {
  role: string
  content: string
  toolCalls?: unknown[]
  toolCallId?: string
  charLength: number
}

export interface AuditLogDetailDTO extends AuditLogSummaryDTO {
  systemBlocks: AuditSystemBlockDTO[]
  messages: AuditMessageDTO[]
  tools: unknown[]
  responseMessage: AuditMessageDTO | null
  errorDetails: unknown
  rawRequestSizeBytes: number
  rawResponseSizeBytes: number
  redacted: boolean
}

export interface ListEnvelope<T> {
  items: T[]
  total: number
  page?: number
  pageSize?: number
}
