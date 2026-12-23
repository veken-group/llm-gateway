<script setup lang="ts">
import { InfraError } from 'v-nuxt-ui/infra'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { ModelDTO, TeamDTO, UserDTO, VirtualKeyDTO } from '~/types/api'
import { teamLeafName, teamParentPath } from '~/utils/teamTree'

defineOptions({ name: 'LlmGatewayUsersAndKeysPage' })

interface UserKeyRow {
  id: number
  user: UserDTO
  displayName: string
  username: string
  email: string
  userActive: boolean
  effectiveTeamId: number | null
  effectiveTeamName: string
  effectiveTeamLeaf: string
  keys: VirtualKeyDTO[]
  activeKeys: VirtualKeyDTO[]
  revokedKeys: VirtualKeyDTO[]
  primaryKey: VirtualKeyDTO | null
  keyAlias: string
  keyPrefix: string
  hasActiveKey: boolean
  hasAnyKey: boolean
  hasSyncDrift: boolean
  syncStatus: string
  budgetUsd: number | null
  effectiveModelCount: number
  teamDefaultModelCount: number
  createdAt: string
}

const { text } = useLibraryLocale()
const route = useRoute()
const api = useGatewayApi()
const stepUp = useStepUpAuth()
const toast = useToast()

const keys = ref<VirtualKeyDTO[]>([])
const users = ref<UserDTO[]>([])
const teams = ref<TeamDTO[]>([])
const models = ref<ModelDTO[]>([])

const statusTab = ref<'all' | 'has_key' | 'no_key' | 'drift' | 'inactive'>('all')
const quickFacets = ref<Record<string, any>>({
  ...(route.query.teamId ? { teamId: [Number(route.query.teamId)] } : {}),
  ...(route.query.userId ? { userId: [Number(route.query.userId)] } : {})
})
const quickSearch = ref('')
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')
const expandedTabs = ref<Record<number, 'union' | 'nodes' | 'profile'>>({})
const expandedKeySelection = ref<Record<number, number>>({})

// Unified User + Virtual Key Sub-Form Slideover
const editorOpen = ref(false)
const editorMode = ref<'create' | 'edit'>('create')
const editorUserId = ref<number | null>(null)
const editorAutoIssueKey = ref(false)
const editorInitialKeyId = ref<number | null>(null)

// Step-Up Reveal Modal & Security Audit Drawer
const revealModalOpen = ref(false)
const revealTarget = ref<VirtualKeyDTO | null>(null)
const revealInitialPlaintext = ref('')
const revealingKeyId = ref<number | null>(null)
const revealAuditOpen = ref(false)

// One-time secret reveal modal
const secretModalOpen = ref(false)
const revealedSecret = ref('')
const revealedAlias = ref('')
const revealedReason = ref<'created' | 'rotated'>('created')

// Confirm Rotate / Revoke Key Modal
const confirmModalOpen = ref(false)
const confirmAction = ref<'rotate' | 'revoke'>('rotate')
const confirmTarget = ref<VirtualKeyDTO | null>(null)
const confirmingAction = ref(false)

// Confirm Delete User Modal
const deleteUserModalOpen = ref(false)
const deletingUserTarget = ref<UserKeyRow | null>(null)
const deletingUser = ref(false)

const avatarTones = [
  'bg-sky-500/[0.11] text-sky-700 dark:bg-sky-400/[0.14] dark:text-sky-300',
  'bg-violet-500/[0.11] text-violet-700 dark:bg-violet-400/[0.14] dark:text-violet-300',
  'bg-emerald-500/[0.11] text-emerald-700 dark:bg-emerald-400/[0.14] dark:text-emerald-300',
  'bg-amber-500/[0.12] text-amber-700 dark:bg-amber-400/[0.14] dark:text-amber-300',
  'bg-rose-500/[0.11] text-rose-700 dark:bg-rose-400/[0.14] dark:text-rose-300',
  'bg-slate-500/[0.12] text-slate-700 dark:bg-slate-400/[0.15] dark:text-slate-300'
] as const

function avatarClass(id: number): string {
  return avatarTones[Math.abs(id) % avatarTones.length]!
}

function userInitial(name: string): string {
  return (name || '?').trim().slice(0, 1).toUpperCase()
}

function syncBadgeColor(status: string): 'success' | 'warning' | 'error' | 'neutral' {
  if (status === 'synced') return 'success'
  if (status === 'pending' || status === 'partial_failed') return 'warning'
  if (status === 'failed' || status === 'revoked') return 'error'
  return 'neutral'
}

async function fetchAll() {
  const [kRes, uRes, tRes, mRes] = await Promise.all([
    api.listKeys(),
    api.listUsers(),
    api.listTeams(),
    api.listModels()
  ])
  keys.value = kRes.items || []
  users.value = uRes.items || []
  teams.value = tRes.items || []
  models.value = mRes.items || []
}

const teamMap = computed(() => {
  const m = new Map<number, TeamDTO>()
  for (const t of teams.value) m.set(t.id, t)
  return m
})

const mergedRows = computed<UserKeyRow[]>(() => {
  const keysByUser = new Map<number, VirtualKeyDTO[]>()
  for (const k of keys.value) {
    const list = keysByUser.get(k.userId)
    if (list) list.push(k)
    else keysByUser.set(k.userId, [k])
  }

  const rows: UserKeyRow[] = users.value.map((u) => {
    const userKeys = keysByUser.get(u.id) || []
    const activeKeys = userKeys.filter(k => !k.revokedAt)
    const revokedKeys = userKeys.filter(k => Boolean(k.revokedAt))
    const primaryKey = activeKeys[0] ?? revokedKeys[0] ?? null

    const effectiveTeamId = primaryKey?.teamId ?? u.teamId ?? null
    const effectiveTeamName = primaryKey?.teamName || u.teamName || (effectiveTeamId ? teamMap.value.get(effectiveTeamId)?.name || '' : '')
    const effectiveTeamLeaf = effectiveTeamName ? teamLeafName(effectiveTeamName) : ''
    const hasSyncDrift = activeKeys.some(k => k.syncStatus !== 'synced')

    let syncStatus = 'none'
    if (activeKeys.length > 0) {
      syncStatus = hasSyncDrift
        ? (activeKeys.find(k => k.syncStatus !== 'synced')?.syncStatus || 'pending')
        : 'synced'
    } else if (revokedKeys.length > 0) {
      syncStatus = 'revoked'
    }

    const teamObj = effectiveTeamId ? teamMap.value.get(effectiveTeamId) : undefined

    return {
      id: u.id,
      user: u,
      displayName: u.displayName,
      username: u.username,
      email: u.email,
      userActive: u.isActive,
      effectiveTeamId,
      effectiveTeamName,
      effectiveTeamLeaf,
      keys: userKeys,
      activeKeys,
      revokedKeys,
      primaryKey,
      keyAlias: primaryKey?.alias || '',
      keyPrefix: primaryKey?.keyPrefix || '',
      hasActiveKey: activeKeys.length > 0,
      hasAnyKey: userKeys.length > 0,
      hasSyncDrift,
      syncStatus,
      budgetUsd: primaryKey?.budgetUsd ?? null,
      effectiveModelCount: primaryKey && !primaryKey.revokedAt ? primaryKey.effectiveModels.length : 0,
      teamDefaultModelCount: teamObj?.inheritedModels?.length || 0,
      createdAt: u.createdAt
    }
  })

  // Pin users with active Keys to the top so existing keys are visible immediately on page 1
  rows.sort((a, b) => {
    const wa = a.hasActiveKey ? 0 : a.hasAnyKey ? 1 : 2
    const wb = b.hasActiveKey ? 0 : b.hasAnyKey ? 1 : 2
    if (wa !== wb) return wa - wb
    if (a.hasActiveKey && b.hasActiveKey) {
      return (b.primaryKey?.id || 0) - (a.primaryKey?.id || 0)
    }
    return a.id - b.id
  })

  return rows
})

const editorUser = computed<UserDTO | null>(() => {
  if (editorMode.value !== 'edit' || editorUserId.value == null) return null
  return users.value.find(u => u.id === editorUserId.value) ?? null
})

const editorUserKeys = computed<VirtualKeyDTO[]>(() => {
  if (editorMode.value !== 'edit' || editorUserId.value == null) return []
  return keys.value.filter(k => k.userId === editorUserId.value)
})

const defaultCreateTeamId = computed<number | null>(() =>
  (quickFacets.value.teamId as number[] | undefined)?.[0] ?? null
)

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  const teamIds = quickFacets.value.teamId as number[] | undefined
  const userIds = quickFacets.value.userId as number[] | undefined
  const syncStates = quickFacets.value.syncStatus as string[] | undefined

  return mergedRows.value.filter((r) => {
    if (statusTab.value === 'has_key' && !r.hasActiveKey) return false
    if (statusTab.value === 'no_key' && r.hasActiveKey) return false
    if (statusTab.value === 'drift' && !r.hasSyncDrift) return false
    if (statusTab.value === 'inactive' && r.userActive && !(r.revokedKeys.length > 0 && !r.hasActiveKey)) return false

    if (teamIds?.length) {
      const matchedTeam = (r.effectiveTeamId && teamIds.includes(r.effectiveTeamId))
        || (r.user.teamId && teamIds.includes(r.user.teamId))
        || r.keys.some(k => k.teamId && teamIds.includes(k.teamId))
      if (!matchedTeam) return false
    }
    if (userIds?.length && !userIds.includes(r.id)) return false
    if (syncStates?.length && !syncStates.includes(r.syncStatus)) return false

    if (!q) return true
    return (
      r.displayName.toLowerCase().includes(q)
      || r.username.toLowerCase().includes(q)
      || r.email.toLowerCase().includes(q)
      || r.effectiveTeamName.toLowerCase().includes(q)
      || r.effectiveTeamLeaf.toLowerCase().includes(q)
      || r.keys.some(k =>
        k.alias.toLowerCase().includes(q)
        || k.keyPrefix.toLowerCase().includes(q)
      )
    )
  })
})

const fields = [
  makeFieldMeta('displayName', 'string'),
  makeFieldMeta('username', 'string'),
  makeFieldMeta('effectiveTeamLeaf', 'string'),
  makeFieldMeta('keyAlias', 'string'),
  makeFieldMeta('keyPrefix', 'string'),
  makeFieldMeta('effectiveModelCount', 'number'),
  makeFieldMeta('budgetUsd', 'number'),
  makeFieldMeta('syncStatus', 'enum'),
  makeFieldMeta('createdAt', 'datetime')
]

const source = createGatewayLocalSource<UserKeyRow>({
  resource: 'llm-gateway-users-keys',
  rows: filteredRows,
  fields,
  onLoad: fetchAll,
  actions: { create: true, edit: true, delete: false, export: true }
})

async function reloadTable() {
  try {
    await tableRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

watch([statusTab, quickFacets, quickSearch], () => {
  void tableRef.value?.refresh()
}, { deep: true })

const statusTabs = computed(() => [
  { value: 'all', label: text('全部人员', 'All Users'), count: mergedRows.value.length },
  { value: 'has_key', label: text('已签发 Key', 'With Key'), count: mergedRows.value.filter(r => r.hasActiveKey).length },
  { value: 'no_key', label: text('未签发 Key', 'No Key'), count: mergedRows.value.filter(r => !r.hasActiveKey).length },
  { value: 'drift', label: text('同步异常', 'Sync Issues'), count: mergedRows.value.filter(r => r.hasSyncDrift).length },
  {
    value: 'inactive',
    label: text('已吊销 / 停用', 'Revoked / Off'),
    count: mergedRows.value.filter(r => !r.userActive || (r.revokedKeys.length > 0 && !r.hasActiveKey)).length
  }
])

const quickFilterFacets = computed(() => [
  {
    key: 'teamId',
    label: text('团队', 'Team'),
    icon: 'i-lucide-users',
    multiple: true,
    options: teams.value.map(t => ({
      label: teamParentPath(t.name) ? `${teamLeafName(t.name)} · ${teamParentPath(t.name)}` : teamLeafName(t.name),
      value: t.id
    }))
  },
  {
    key: 'syncStatus',
    label: text('同步态', 'Sync'),
    icon: 'i-lucide-refresh-cw',
    multiple: true,
    options: [
      { label: 'Synced', value: 'synced' },
      { label: 'Pending', value: 'pending' },
      { label: 'Partial Failed', value: 'partial_failed' },
      { label: 'Failed', value: 'failed' },
      { label: text('未签发', 'No Key'), value: 'none' },
      { label: text('已吊销', 'Revoked'), value: 'revoked' }
    ]
  }
])

const filterChoices = computed(() => ({
  syncStatus: [
    { label: 'Synced', value: 'synced' },
    { label: 'Pending', value: 'pending' },
    { label: 'Partial Failed', value: 'partial_failed' },
    { label: 'Failed', value: 'failed' },
    { label: text('未签发', 'No Key'), value: 'none' },
    { label: text('已吊销', 'Revoked'), value: 'revoked' }
  ]
}))

const columns = computed<TableColumn<UserKeyRow>[]>(() => [
  { accessorKey: 'displayName', header: text('人员 / 团队', 'User / Team'), size: 230 },
  { accessorKey: 'keyAlias', header: text('Virtual Key', 'Virtual Key'), size: 230 },
  { accessorKey: 'effectiveModelCount', header: text('生效并集（继承 + 额外）', 'Effective Union'), size: 235 },
  { accessorKey: 'budgetUsd', header: text('预算 / 限流', 'Quota / Limits'), size: 170 },
  { accessorKey: 'syncStatus', header: text('状态 / 同步', 'Status / Sync'), size: 155 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 2,
  gap: 12,
  density: 'standard',
  titleField: 'displayName',
  statusField: 'syncStatus',
  statusColor: ({ value }) => value === 'none' ? 'neutral' : syncBadgeColor(String(value)),
  fields: ['username', 'effectiveTeamLeaf', 'keyPrefix', 'budgetUsd']
}))

// --- Unified Editor Launchers ---
function openCreateUserWithKey() {
  editorMode.value = 'create'
  editorUserId.value = null
  editorAutoIssueKey.value = true
  editorInitialKeyId.value = null
  editorOpen.value = true
}

function openEditUserWithKey(row: UserKeyRow, opts: { autoIssueKey?: boolean, keyId?: number | null } = {}) {
  editorMode.value = 'edit'
  editorUserId.value = row.id
  editorAutoIssueKey.value = Boolean(opts.autoIssueKey)
  editorInitialKeyId.value = opts.keyId ?? null
  editorOpen.value = true
}

function handleKeyIssued(payload: { alias: string, plaintextKey: string, reason: 'created' | 'rotated' }) {
  revealedAlias.value = payload.alias
  revealedSecret.value = payload.plaintextKey
  revealedReason.value = payload.reason
  secretModalOpen.value = true
}

// --- User Deletion ---
function askDeleteUser(row: UserKeyRow) {
  deletingUserTarget.value = row
  deleteUserModalOpen.value = true
}

async function confirmDeleteUser() {
  if (!deletingUserTarget.value) return
  deletingUser.value = true
  try {
    await api.deleteUser(deletingUserTarget.value.id)
    deleteUserModalOpen.value = false
    toast.add({ title: text(`人员「${deletingUserTarget.value.displayName}」已删除`, 'User deleted'), color: 'success' })
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    deletingUser.value = false
  }
}

// --- Key Lifecycle & Step-Up Reveal ---
async function handleSyncKey(k: VirtualKeyDTO) {
  try {
    const res = await api.syncKey(k.id)
    toast.add({
      title: text(`Key ${k.alias} 重同步完成`, `Re-synced ${k.alias}`),
      description: `${res.syncSummary.succeeded}/${res.syncSummary.total} ${text('节点成功', 'nodes synced')}`,
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

function askKeyLifecycleAction(k: VirtualKeyDTO, action: 'rotate' | 'revoke') {
  confirmTarget.value = k
  confirmAction.value = action
  confirmModalOpen.value = true
}

async function executeLifecycleAction() {
  if (!confirmTarget.value) return
  confirmingAction.value = true
  try {
    if (confirmAction.value === 'rotate') {
      const res = await api.rotateKey(confirmTarget.value.id)
      confirmModalOpen.value = false
      handleKeyIssued({
        alias: res.key.alias,
        plaintextKey: res.plaintextKey,
        reason: 'rotated'
      })
    } else {
      await api.revokeKey(confirmTarget.value.id)
      confirmModalOpen.value = false
      toast.add({ title: text(`Key ${confirmTarget.value.alias} 已吊销`, `Key ${confirmTarget.value.alias} revoked`), color: 'success' })
    }
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    confirmingAction.value = false
  }
}

async function handleCopyMaskedKey(k: VirtualKeyDTO) {
  if (k.revokedAt) {
    toast.add({ title: text('已吊销的 Key 无法查看或复制明文', 'Revoked keys cannot be revealed'), color: 'warning' })
    return
  }
  if (!stepUp.isUnlocked.value) {
    revealTarget.value = k
    revealInitialPlaintext.value = ''
    revealModalOpen.value = true
    return
  }
  revealingKeyId.value = k.id
  try {
    const res = await api.revealKey(k.id, stepUp.token.value)
    const ok = await writeClipboardText(res.plaintextKey)
    if (ok) {
      toast.add({
        title: text(`已复制「${k.alias}」完整明文 Key`, `Copied plaintext key "${k.alias}"`),
        description: text('本次复制已记入安全审计日志。', 'Recorded in security audit log.'),
        color: 'success',
        icon: 'i-lucide-shield-check'
      })
    } else {
      revealTarget.value = k
      revealInitialPlaintext.value = res.plaintextKey
      revealModalOpen.value = true
    }
  } catch (err) {
    if (err instanceof InfraError && err.reason === 'auth.step_up_required') {
      stepUp.clearLocal()
      revealTarget.value = k
      revealInitialPlaintext.value = ''
      revealModalOpen.value = true
      return
    }
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    revealingKeyId.value = null
  }
}

async function handleLockStepUp() {
  await stepUp.lock()
  toast.add({
    title: text('已立即锁定明文密钥查看权限', 'Key reveal access locked'),
    color: 'neutral',
    icon: 'i-lucide-lock'
  })
}

function rowMenuItems(row: UserKeyRow): DropdownMenuItem[][] {
  const pk = row.primaryKey
  const groups: DropdownMenuItem[][] = []

  if (pk && !pk.revokedAt) {
    groups.push([
      {
        label: text('编辑人员与 Virtual Key', 'Edit User & Virtual Key'),
        icon: 'i-lucide-pencil',
        onSelect: () => openEditUserWithKey(row, { keyId: pk.id })
      },
      {
        label: text('鉴权并复制完整明文 Key', 'Verify & Copy Plaintext Key'),
        icon: 'i-lucide-shield-check',
        onSelect: () => { void handleCopyMaskedKey(pk) }
      },
      {
        label: text('立即重同步至 Bifrost', 'Re-sync to Bifrost'),
        icon: 'i-lucide-refresh-cw',
        onSelect: () => { void handleSyncKey(pk) }
      }
    ])
    groups.push([
      {
        label: text('为该人员再签发一个 Key', 'Issue Another Key'),
        icon: 'i-lucide-key-round',
        onSelect: () => openEditUserWithKey(row, { autoIssueKey: true })
      },
      {
        label: text('轮换密钥 (Rotate)', 'Rotate Secret'),
        icon: 'i-lucide-rotate-cw',
        onSelect: () => askKeyLifecycleAction(pk, 'rotate')
      },
      {
        label: text('吊销密钥 (Revoke)', 'Revoke Key'),
        icon: 'i-lucide-ban',
        color: 'error',
        onSelect: () => askKeyLifecycleAction(pk, 'revoke')
      }
    ])
  } else {
    groups.push([
      {
        label: text('编辑人员 / 签发 Key', 'Edit User / Issue Key'),
        icon: 'i-lucide-pencil',
        onSelect: () => openEditUserWithKey(row)
      },
      {
        label: text('立即签发 Virtual Key', 'Issue Virtual Key'),
        icon: 'i-lucide-key-round',
        onSelect: () => openEditUserWithKey(row, { autoIssueKey: true })
      }
    ])
  }

  groups.push([
    {
      label: text('删除人员', 'Delete User'),
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => askDeleteUser(row)
    }
  ])

  return groups
}

function getExpandedTab(userId: number): 'union' | 'nodes' | 'profile' {
  return expandedTabs.value[userId] ?? 'union'
}

function getSelectedExpandedKey(row: UserKeyRow): VirtualKeyDTO | null {
  if (!row.keys.length) return null
  const chosenId = expandedKeySelection.value[row.id]
  return row.keys.find(k => k.id === chosenId) ?? row.primaryKey ?? row.keys[0] ?? null
}

function expansionNav(row: UserKeyRow) {
  const cur = getExpandedTab(row.id)
  return [
    {
      label: text('并集权限拆解', 'Union Breakdown'),
      icon: 'i-lucide-layers',
      active: cur === 'union',
      onSelect: () => { expandedTabs.value[row.id] = 'union' }
    },
    {
      label: text('多节点同步绑定', 'Node Bindings'),
      icon: 'i-lucide-network',
      active: cur === 'nodes',
      onSelect: () => { expandedTabs.value[row.id] = 'nodes' }
    },
    {
      label: text('人员档案', 'User Profile'),
      icon: 'i-lucide-user-round',
      active: cur === 'profile',
      onSelect: () => { expandedTabs.value[row.id] = 'profile' }
    }
  ]
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VResourceTable
      ref="tableRef"
      :source="source"
      :columns="columns"
      :title="text('人员与 Virtual Key', 'Users & Virtual Keys')"
      settings-key="llm-gateway:users-keys"
      :card-view="cardView"
      :search-fields="['displayName', 'username', 'effectiveTeamLeaf', 'keyAlias', 'keyPrefix']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :default-page-size="20"
      expandable
      fill
      row-dblclick-action="edit"
      @create="openCreateUserWithKey"
      @edit="openEditUserWithKey"
    >
      <template #quick-filters>
        <VQuickFilterBar
          v-model:active-tab="statusTab"
          v-model:filters="quickFacets"
          v-model:search="quickSearch"
          :tabs="statusTabs"
          :facets="quickFilterFacets"
          searchable
          :search-placeholder="text('检索姓名 / 账号 / 团队 / Key 别名或前缀...', 'Search user / team / key alias or prefix...')"
        >
          <template #right>
            <div class="flex flex-wrap items-center gap-1.5">
              <div
                v-if="stepUp.isUnlocked.value"
                class="inline-flex items-center gap-1.5 rounded-md border border-success/30 bg-success/10 px-2 py-1 text-[11px] font-medium text-success"
              >
                <UIcon name="i-lucide-shield-check" class="size-3.5 shrink-0" />
                <span class="tabular-nums">{{ text('二次鉴权已解锁', 'Unlocked') }} {{ stepUp.formattedRemaining.value }}</span>
                <button
                  type="button"
                  class="ms-0.5 cursor-pointer rounded px-1 text-[11px] underline hover:bg-success/15"
                  @click="handleLockStepUp"
                >
                  {{ text('立即锁定', 'Lock') }}
                </button>
              </div>
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-shield-alert"
                :label="text('复制审计', 'Reveal Audit')"
                @click="revealAuditOpen = true"
              />
            </div>
          </template>
        </VQuickFilterBar>
      </template>

      <!-- Col 1: User (click name to open unified User + Virtual Key sub-form editor) -->
      <template #displayName-cell="{ row }">
        <div class="flex min-w-0 items-center gap-2.5" :class="!row.original.userActive && 'opacity-50'">
          <span
            class="flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-semibold"
            :class="avatarClass(row.original.id)"
          >
            {{ userInitial(row.original.displayName) }}
          </span>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5">
              <button
                type="button"
                class="cursor-pointer truncate font-medium text-highlighted hover:text-primary hover:underline"
                @click.stop="openEditUserWithKey(row.original)"
              >
                {{ row.original.displayName }}
              </button>
              <span class="truncate font-mono text-[11px] text-muted">@{{ row.original.username }}</span>
            </div>
            <div class="mt-0.5 flex items-center gap-1.5">
              <UBadge
                v-if="row.original.effectiveTeamLeaf"
                color="info"
                variant="soft"
                size="xs"
                :title="row.original.effectiveTeamName"
              >
                {{ row.original.effectiveTeamLeaf }}
              </UBadge>
              <span v-else class="text-[11px] text-dimmed">{{ text('未绑定团队', 'No team') }}</span>
            </div>
          </div>
        </div>
      </template>

      <!-- Col 2: Virtual Key + Step-Up Copy OR One-Click Issue -->
      <template #keyAlias-cell="{ row }">
        <div v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt" class="min-w-0" :class="!row.original.primaryKey.isActive && 'opacity-55'">
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              class="max-w-full cursor-pointer truncate font-semibold text-highlighted hover:text-primary hover:underline"
              @click.stop="openEditUserWithKey(row.original, { keyId: row.original.primaryKey.id })"
            >
              {{ row.original.primaryKey.alias }}
            </button>
            <UBadge
              v-if="row.original.activeKeys.length > 1"
              color="primary"
              variant="subtle"
              size="xs"
              class="shrink-0 font-mono text-[10px]"
            >
              +{{ row.original.activeKeys.length - 1 }}
            </UBadge>
          </div>
          <div class="mt-0.5 flex items-center gap-1">
            <span
              class="truncate font-mono text-[11px] text-muted"
              :title="text('脱敏前缀（点击右侧鉴权按钮复制完整明文 Key）', 'Masked prefix (click verify button to copy plaintext key)')"
            >
              {{ row.original.primaryKey.keyPrefix || '—' }}
            </span>
            <UButton
              v-if="row.original.primaryKey.keyPrefix"
              size="xs"
              :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
              variant="ghost"
              square
              :loading="revealingKeyId === row.original.primaryKey.id"
              :icon="stepUp.isUnlocked.value ? 'i-lucide-copy' : 'i-lucide-key-round'"
              :title="stepUp.isUnlocked.value
                ? text('已通过二次鉴权，点击直接复制完整明文 Key', 'Unlocked — click to copy plaintext key')
                : text('需二次鉴权后复制完整明文 Key', 'Step-up auth required to copy plaintext key')"
              class="size-5 shrink-0"
              @click.stop="handleCopyMaskedKey(row.original.primaryKey)"
            />
          </div>
        </div>

        <div v-else-if="row.original.primaryKey?.revokedAt" class="flex items-center gap-2">
          <div class="min-w-0 opacity-60">
            <div class="truncate text-xs line-through text-muted">{{ row.original.primaryKey.alias }}</div>
            <div class="truncate font-mono text-[11px] text-dimmed">{{ row.original.primaryKey.keyPrefix }}</div>
          </div>
          <UButton
            size="xs"
            color="primary"
            variant="soft"
            icon="i-lucide-key-round"
            :label="text('重签', 'Re-issue')"
            @click.stop="openEditUserWithKey(row.original, { autoIssueKey: true })"
          />
        </div>

        <div v-else>
          <UButton
            size="xs"
            color="primary"
            variant="soft"
            icon="i-lucide-key-round"
            :label="text('签发 Key', 'Issue Key')"
            @click.stop="openEditUserWithKey(row.original, { autoIssueKey: true })"
          />
        </div>
      </template>

      <!-- Col 3: Effective Model Union -->
      <template #effectiveModelCount-cell="{ row }">
        <button
          v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt"
          type="button"
          class="inline-flex cursor-pointer flex-wrap items-center gap-1 rounded-md py-0.5 text-left transition-colors hover:bg-muted/50"
          @click.stop="openEditUserWithKey(row.original, { keyId: row.original.primaryKey.id })"
        >
          <UBadge color="info" variant="subtle" size="xs" class="tabular-nums">
            {{ text('继承', 'Team') }} {{ row.original.primaryKey.inheritedModels.length }}
          </UBadge>
          <UBadge
            :color="row.original.primaryKey.extraModels.length ? 'warning' : 'neutral'"
            variant="soft"
            size="xs"
            class="tabular-nums"
          >
            +{{ row.original.primaryKey.extraModels.length }} {{ text('额外', 'extra') }}
          </UBadge>
          <span class="text-[11px] text-dimmed">=</span>
          <UBadge
            :color="row.original.primaryKey.effectiveModels.length ? 'success' : 'error'"
            variant="soft"
            size="xs"
            class="tabular-nums"
          >
            {{ row.original.primaryKey.effectiveModels.length }} {{ text('生效', 'eff') }}
          </UBadge>
        </button>
        <div v-else class="text-xs text-muted">
          <span v-if="row.original.teamDefaultModelCount > 0" class="tabular-nums">
            {{ text(`团队默认 ${row.original.teamDefaultModelCount} 模型`, `Team default: ${row.original.teamDefaultModelCount}`) }}
          </span>
          <span v-else class="text-dimmed">{{ text('未签发 / 无模型包', 'No key / packages') }}</span>
        </div>
      </template>

      <!-- Col 4: Budget / Limits -->
      <template #budgetUsd-cell="{ row }">
        <div v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt" class="text-xs tabular-nums">
          <div class="font-medium text-highlighted">
            {{ row.original.primaryKey.budgetUsd != null ? `¥${row.original.primaryKey.budgetUsd} / ${row.original.primaryKey.budgetResetDuration}` : text('预算不限', 'Unlimited') }}
          </div>
          <div class="font-mono text-[11px] text-muted">
            TPM {{ row.original.primaryKey.tpmLimit != null ? formatTokens(row.original.primaryKey.tpmLimit) : '∞' }} · RPM {{ row.original.primaryKey.rpmLimit != null ? row.original.primaryKey.rpmLimit : '∞' }}
          </div>
        </div>
        <span v-else class="text-xs text-dimmed">—</span>
      </template>

      <!-- Col 5: Status / Sync -->
      <template #syncStatus-cell="{ row }">
        <div class="flex flex-wrap items-center gap-1.5">
          <VTableCellBadge
            v-if="!row.original.userActive"
            color="neutral"
            variant="outline"
            :label="text('账号停用', 'User Off')"
          />
          <template v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt">
            <VTableCellBadge
              :color="row.original.primaryKey.isActive ? 'success' : 'neutral'"
              variant="subtle"
              :label="row.original.primaryKey.isActive ? text('启用', 'Active') : text('禁用', 'Off')"
            />
            <VTableCellBadge
              :color="syncBadgeColor(row.original.primaryKey.syncStatus)"
              variant="soft"
              :label="row.original.primaryKey.syncStatus"
            />
          </template>
          <VTableCellBadge
            v-else-if="row.original.primaryKey?.revokedAt"
            color="error"
            variant="subtle"
            :label="text('已吊销', 'Revoked')"
          />
          <VTableCellBadge
            v-else
            color="neutral"
            variant="soft"
            :label="text('未签发', 'No Key')"
          />
        </div>
      </template>

      <!-- Expandable Row: Full Key Union, Node Bindings & User Profile -->
      <template #expanded="{ row }">
        <div class="@container min-w-0 space-y-3 overflow-hidden">
          <!-- Key Selector Strip when a user owns multiple Keys -->
          <div
            v-if="row.original.keys.length > 1"
            class="flex flex-wrap items-center gap-1.5 rounded-md border border-default bg-default px-3 py-2 text-xs"
          >
            <span class="text-muted">{{ text('名下全部 Keys：', 'All keys:') }}</span>
            <UButton
              v-for="k in row.original.keys"
              :key="k.id"
              size="xs"
              :color="getSelectedExpandedKey(row.original)?.id === k.id ? 'primary' : 'neutral'"
              :variant="getSelectedExpandedKey(row.original)?.id === k.id ? 'soft' : 'ghost'"
              @click="expandedKeySelection[row.original.id] = k.id"
            >
              <span :class="k.revokedAt && 'line-through opacity-60'">{{ k.alias }}</span>
              <span class="ms-1 font-mono text-[10px] opacity-75">{{ k.keyPrefix }}</span>
            </UButton>
          </div>

          <div class="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded-md border border-default bg-muted px-2">
            <UNavigationMenu
              :items="expansionNav(row.original)"
              variant="pill"
              highlight
              class="-mb-px min-w-0 overflow-x-auto"
              :ui="{ root: 'py-1', item: 'py-0', list: 'gap-0', link: 'h-7 gap-1 px-2 py-1 text-xs after:-bottom-1', linkLeadingIcon: 'size-3.5' }"
            />
            <div class="flex shrink-0 flex-wrap items-center gap-1.5 py-1">
              <template v-if="getSelectedExpandedKey(row.original) && !getSelectedExpandedKey(row.original)!.revokedAt">
                <UButton
                  size="xs"
                  :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
                  variant="outline"
                  icon="i-lucide-shield-check"
                  :loading="revealingKeyId === getSelectedExpandedKey(row.original)!.id"
                  :label="text('鉴权复制', 'Verify & Copy')"
                  @click="handleCopyMaskedKey(getSelectedExpandedKey(row.original)!)"
                />
                <UButton
                  size="xs"
                  color="primary"
                  variant="soft"
                  icon="i-lucide-pencil"
                  :label="text('编辑人员与 Key', 'Edit User & Key')"
                  @click="openEditUserWithKey(row.original, { keyId: getSelectedExpandedKey(row.original)!.id })"
                />
                <UButton
                  size="xs"
                  color="neutral"
                  variant="outline"
                  icon="i-lucide-refresh-cw"
                  :label="text('重同步', 'Sync')"
                  @click="handleSyncKey(getSelectedExpandedKey(row.original)!)"
                />
              </template>
              <UButton
                v-else
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-key-round"
                :label="text('签发 Virtual Key', 'Issue Virtual Key')"
                @click="openEditUserWithKey(row.original, { autoIssueKey: true })"
              />
            </div>
          </div>

          <!-- Tab 1: Union Breakdown -->
          <template v-if="getExpandedTab(row.original.id) === 'union'">
            <div v-if="getSelectedExpandedKey(row.original)" class="grid gap-3 @xl:grid-cols-3">
              <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
                <header class="flex min-h-10 items-center justify-between border-b border-default px-3.5 py-2">
                  <div class="flex items-center gap-2">
                    <span class="flex size-5 items-center justify-center rounded-(--ui-radius) bg-info/10 text-info">
                      <UIcon name="i-lucide-lock" class="size-3.5" />
                    </span>
                    <h4 class="text-xs font-semibold text-highlighted">{{ text('团队继承 (只读)', 'Team Inherited') }}</h4>
                  </div>
                  <span class="font-mono text-xs text-muted tabular-nums">{{ getSelectedExpandedKey(row.original)!.inheritedModels.length }}</span>
                </header>
                <div class="p-3.5">
                  <div v-if="getSelectedExpandedKey(row.original)!.inheritedModels.length" class="flex flex-wrap gap-1">
                    <UBadge
                      v-for="m in getSelectedExpandedKey(row.original)!.inheritedModels"
                      :key="`inh-${m.id}`"
                      color="info"
                      variant="subtle"
                      size="xs"
                      class="font-mono"
                    >
                      {{ m.fullModelName }}
                    </UBadge>
                  </div>
                  <p v-else class="text-xs text-muted">{{ text('无团队继承模型', 'None') }}</p>
                </div>
              </section>

              <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
                <header class="flex min-h-10 items-center justify-between border-b border-default px-3.5 py-2">
                  <div class="flex items-center gap-2">
                    <span class="flex size-5 items-center justify-center rounded-(--ui-radius) bg-warning/10 text-warning">
                      <UIcon name="i-lucide-plus-circle" class="size-3.5" />
                    </span>
                    <h4 class="text-xs font-semibold text-highlighted">{{ text('个人额外 (独立)', 'Personal Extra') }}</h4>
                  </div>
                  <span class="font-mono text-xs text-muted tabular-nums">{{ getSelectedExpandedKey(row.original)!.extraModels.length }}</span>
                </header>
                <div class="p-3.5">
                  <div v-if="getSelectedExpandedKey(row.original)!.extraModels.length" class="flex flex-wrap gap-1">
                    <UBadge
                      v-for="m in getSelectedExpandedKey(row.original)!.extraModels"
                      :key="`ext-${m.id}`"
                      color="warning"
                      variant="soft"
                      size="xs"
                      class="font-mono"
                    >
                      +{{ m.fullModelName }}
                    </UBadge>
                  </div>
                  <p v-else class="text-xs text-muted">{{ text('未追加个人额外模型', 'None') }}</p>
                </div>
              </section>

              <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
                <header class="flex min-h-10 items-center justify-between border-b border-default px-3.5 py-2">
                  <div class="flex items-center gap-2">
                    <span class="flex size-5 items-center justify-center rounded-(--ui-radius) bg-success/10 text-success">
                      <UIcon name="i-lucide-check-circle-2" class="size-3.5" />
                    </span>
                    <h4 class="text-xs font-semibold text-highlighted">{{ text('最终生效并集', 'Effective Union') }}</h4>
                  </div>
                  <span class="font-mono text-xs text-success tabular-nums">{{ getSelectedExpandedKey(row.original)!.effectiveModels.length }}</span>
                </header>
                <div class="p-3.5">
                  <div v-if="getSelectedExpandedKey(row.original)!.effectiveModels.length" class="flex flex-wrap gap-1">
                    <UBadge
                      v-for="m in getSelectedExpandedKey(row.original)!.effectiveModels"
                      :key="`eff-${m.id}`"
                      color="success"
                      variant="soft"
                      size="xs"
                      class="font-mono"
                    >
                      {{ m.fullModelName }}
                    </UBadge>
                  </div>
                  <p v-else class="text-xs text-warning">{{ text('空并集（Bifrost 全拒绝 403）', 'Empty (403 deny all)') }}</p>
                </div>
              </section>
            </div>
            <div v-else class="flex items-center justify-between rounded-(--ui-radius) border border-dashed border-default bg-default px-4 py-4 text-xs">
              <span class="text-muted">
                {{ text('该人员尚未签发 Virtual Key；点击右侧按钮即可在人员编辑抽屉中直接签发。', 'No Virtual Key issued yet; click to open the sub-form and issue one.') }}
              </span>
              <UButton
                size="xs"
                color="primary"
                icon="i-lucide-key-round"
                :label="text('立即签发 Key', 'Issue Key')"
                @click="openEditUserWithKey(row.original, { autoIssueKey: true })"
              />
            </div>
          </template>

          <!-- Tab 2: Node Bindings -->
          <div v-else-if="getExpandedTab(row.original.id) === 'nodes'" class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <div v-if="getSelectedExpandedKey(row.original)?.nodeBindings?.length" class="divide-y divide-default text-xs">
              <div v-for="b in getSelectedExpandedKey(row.original)!.nodeBindings" :key="b.nodeId" class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5">
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span class="font-medium text-highlighted">{{ b.nodeName }}</span>
                    <UBadge :color="syncBadgeColor(b.syncStatus)" variant="subtle" size="xs">{{ b.syncStatus }}</UBadge>
                  </div>
                  <div class="mt-0.5 font-mono text-[11px] text-muted">
                    VK ID: {{ b.externalVkId || '—' }} · {{ b.syncedModels.length }} models · {{ formatTime(b.lastSyncedAt) }}
                  </div>
                  <p v-if="b.lastError" class="mt-1 text-error">{{ b.lastError }}</p>
                </div>
              </div>
            </div>
            <p v-else class="p-4 text-xs text-muted">{{ text('暂无节点同步绑定记录', 'No gateway node bindings yet') }}</p>
          </div>

          <!-- Tab 3: User Profile -->
          <div v-else class="flex flex-wrap items-center justify-between gap-3 rounded-(--ui-radius) border border-default bg-default p-4 text-xs">
            <dl class="grid flex-1 grid-cols-1 gap-3 sm:grid-cols-3">
              <div>
                <dt class="text-dimmed">{{ text('账号 / 邮箱', 'Username / Email') }}</dt>
                <dd class="mt-0.5 font-mono text-highlighted">@{{ row.original.username }} · {{ row.original.email || '—' }}</dd>
              </div>
              <div>
                <dt class="text-dimmed">{{ text('组织路径', 'Org Path') }}</dt>
                <dd class="mt-0.5 text-highlighted">{{ row.original.effectiveTeamName || text('未绑定团队', 'No team') }}</dd>
              </div>
              <div>
                <dt class="text-dimmed">{{ text('创建时间', 'Created') }}</dt>
                <dd class="mt-0.5 font-mono text-muted tabular-nums">{{ formatTime(row.original.createdAt) }}</dd>
              </div>
            </dl>
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-pencil"
              :label="text('编辑人员与 Key', 'Edit User & Key')"
              @click="openEditUserWithKey(row.original)"
            />
          </div>
        </div>
      </template>

      <!-- Card View -->
      <template #card="{ row }">
        <div class="space-y-2.5" :class="!row.original.userActive && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2.5">
              <span
                class="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold"
                :class="avatarClass(row.original.id)"
              >
                {{ userInitial(row.original.displayName) }}
              </span>
              <div class="min-w-0">
                <button
                  type="button"
                  class="cursor-pointer truncate text-sm font-semibold text-highlighted hover:text-primary"
                  @click.stop="openEditUserWithKey(row.original)"
                >
                  {{ row.original.displayName }}
                </button>
                <p class="truncate text-xs text-muted" :title="row.original.effectiveTeamName">
                  @{{ row.original.username }} · {{ row.original.effectiveTeamLeaf || text('无团队', 'No team') }}
                </p>
              </div>
            </div>
            <VTableCellBadge
              :color="row.original.syncStatus === 'none' ? 'neutral' : syncBadgeColor(row.original.syncStatus)"
              variant="soft"
              :label="row.original.syncStatus === 'none' ? text('未签发', 'No Key') : row.original.syncStatus"
            />
          </div>

          <div class="flex items-center justify-between border-t border-default pt-2 text-xs">
            <template v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt">
              <div class="flex min-w-0 items-center gap-1">
                <span class="truncate font-mono text-muted">{{ row.original.primaryKey.keyPrefix }}</span>
                <UButton
                  size="xs"
                  :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
                  variant="ghost"
                  square
                  :loading="revealingKeyId === row.original.primaryKey.id"
                  :icon="stepUp.isUnlocked.value ? 'i-lucide-copy' : 'i-lucide-key-round'"
                  class="size-5 shrink-0"
                  @click.stop="handleCopyMaskedKey(row.original.primaryKey)"
                />
              </div>
              <span class="shrink-0 font-mono text-success tabular-nums">
                {{ row.original.effectiveModelCount }} {{ text('生效模型', 'models') }}
              </span>
            </template>
            <template v-else>
              <span class="text-dimmed">{{ text('暂未签发密钥', 'No active key') }}</span>
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-key-round"
                :label="text('签发 Key', 'Issue Key')"
                @click.stop="openEditUserWithKey(row.original, { autoIssueKey: true })"
              />
            </template>
          </div>
        </div>
      </template>
    </VResourceTable>

    <!-- Unified Create / Edit User + Virtual Key Sub-Form Slideover -->
    <KeysUserWithKeysSlideover
      v-model:open="editorOpen"
      :mode="editorMode"
      :user="editorUser"
      :user-keys="editorUserKeys"
      :all-keys="keys"
      :teams="teams"
      :models="models"
      :default-team-id="defaultCreateTeamId"
      :auto-issue-key="editorAutoIssueKey"
      :initial-key-id="editorInitialKeyId"
      @saved="reloadTable"
      @issued="handleKeyIssued"
      @reveal-key="handleCopyMaskedKey"
      @sync-key="handleSyncKey"
      @rotate-key="k => askKeyLifecycleAction(k, 'rotate')"
      @revoke-key="k => askKeyLifecycleAction(k, 'revoke')"
    />

    <!-- One-Time Plaintext Secret Reveal Modal -->
    <KeysKeySecretModal
      v-model:open="secretModalOpen"
      :alias="revealedAlias"
      :plaintext-key="revealedSecret"
      :reason="revealedReason"
    />

    <!-- Step-Up Re-Auth & Plaintext Reveal Modal -->
    <KeysKeyRevealAuthModal
      v-model:open="revealModalOpen"
      :target-key="revealTarget"
      :initial-plaintext="revealInitialPlaintext"
    />

    <!-- Key Reveal Security Audit Slideover -->
    <KeysKeyRevealAuditDrawer v-model:open="revealAuditOpen" />

    <!-- Confirm Rotate / Revoke Key Modal -->
    <UModal
      v-model:open="confirmModalOpen"
      :title="confirmAction === 'rotate' ? text('确认轮换 Virtual Key 密钥？', 'Rotate Virtual Key Secret?') : text('确认吊销此 Virtual Key？', 'Revoke Virtual Key?')"
      :description="confirmAction === 'rotate'
        ? text('旧密钥将立即失效，系统将生成新的明文 Key 并仅展示一次。', 'The previous secret is immediately invalidated and a new one-time key is generated.')
        : text('吊销后此 Key 将立即被 Bifrost 节点拒绝，且无法恢复。', 'Revoking immediately blocks inference on Bifrost and cannot be undone.')"
    >
      <template #body>
        <div v-if="confirmTarget" class="rounded-lg border border-default bg-muted/25 p-3 text-xs">
          <div class="font-semibold text-highlighted">{{ confirmTarget.alias }}</div>
          <div class="mt-0.5 font-mono text-muted">{{ confirmTarget.keyPrefix }} · {{ confirmTarget.userDisplayName }}</div>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="confirmModalOpen = false" />
          <UButton
            :color="confirmAction === 'rotate' ? 'warning' : 'error'"
            :loading="confirmingAction"
            :label="confirmAction === 'rotate' ? text('确认轮换', 'Confirm Rotate') : text('确认吊销', 'Confirm Revoke')"
            @click="executeLifecycleAction"
          />
        </div>
      </template>
    </UModal>

    <!-- Confirm Delete User Modal -->
    <UModal
      v-model:open="deleteUserModalOpen"
      :title="text('确认删除该人员？', 'Delete User?')"
      :description="deletingUserTarget?.hasActiveKey
        ? text('注意：该人员名下仍有未吊销的 Virtual Key，建议先吊销 Key 再删除人员。', 'Warning: this user still owns active Virtual Keys.')
        : text('删除后无法恢复，历史审计日志仍会保留。', 'This action cannot be undone.')"
    >
      <template #body>
        <div v-if="deletingUserTarget" class="rounded-lg border border-default bg-muted/25 p-3 text-xs">
          <div class="font-semibold text-highlighted">{{ deletingUserTarget.displayName }} (@{{ deletingUserTarget.username }})</div>
          <div class="mt-0.5 text-muted">
            {{ deletingUserTarget.effectiveTeamName || text('未绑定团队', 'No team') }}
            · {{ deletingUserTarget.activeKeys.length }} {{ text('个生效 Key', 'active keys') }}
          </div>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="deleteUserModalOpen = false" />
          <UButton
            color="error"
            :loading="deletingUser"
            :label="text('确认删除', 'Confirm Delete')"
            @click="confirmDeleteUser"
          />
        </div>
      </template>
    </UModal>
  </div>
</template>
