<script setup lang="ts">
import * as z from 'zod'
import { InfraError } from 'v-nuxt-ui/infra'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { ModelDTO, TeamDTO, UserDTO, VirtualKeyDTO } from '~/types/api'
import { teamLeafName, teamParentPath } from '~/utils/teamTree'

defineOptions({ name: 'CloseAiUsersAndKeysPage' })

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
const api = useCloseAiApi()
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

// Drawers & Modals
const unionDrawerOpen = ref(false)
const activeKey = ref<VirtualKeyDTO | null>(null)
const detailOpen = ref(false)
const detailRow = ref<UserKeyRow | null>(null)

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

// Confirm Rotate / Revoke Modal
const confirmModalOpen = ref(false)
const confirmAction = ref<'rotate' | 'revoke'>('rotate')
const confirmTarget = ref<VirtualKeyDTO | null>(null)
const confirmingAction = ref(false)

// Confirm Delete User Modal
const deleteUserModalOpen = ref(false)
const deletingUserTarget = ref<UserKeyRow | null>(null)
const deletingUser = ref(false)

// Create / Edit User Slideover
const userFormOpen = ref(false)
const editingUser = ref<UserDTO | null>(null)
const savingUser = ref(false)
const userForm = reactive({
  username: '',
  displayName: '',
  email: '',
  teamId: null as number | null,
  isActive: true
})

const userSchema = computed(() =>
  z.object({
    username: z.string().trim().min(1, text('请输入用户名', 'Username is required')),
    displayName: z.string().trim().min(1, text('请输入姓名', 'Display name is required')),
    email: z.string().trim().refine(v => !v || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v), text('请输入有效邮箱', 'Invalid email'))
  })
)

// Create / Edit Key Slideover
const keyFormOpen = ref(false)
const editingKey = ref<VirtualKeyDTO | null>(null)
const savingKey = ref(false)
const keyForm = reactive({
  userId: 0,
  teamId: null as number | null,
  alias: '',
  description: '',
  budgetUsd: '',
  budgetResetDuration: '1M',
  tpmLimit: '',
  rpmLimit: '',
  extraModelIds: [] as number[],
  isActive: true
})

const keySchema = computed(() =>
  z.object({
    userId: z.number().min(1, text('请选择所属人员', 'Select owner user')),
    alias: z.string().trim().min(1, text('请输入 Key 别名', 'Key alias is required'))
  })
)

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
  if (activeKey.value) {
    const fresh = keys.value.find(k => k.id === activeKey.value?.id)
    if (fresh) activeKey.value = fresh
  }
  if (detailRow.value) {
    const freshRow = mergedRows.value.find(r => r.id === detailRow.value?.id)
    if (freshRow) detailRow.value = freshRow
  }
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

const source = createCloseAiLocalSource<UserKeyRow>({
  resource: 'closeai-users-keys',
  rows: filteredRows,
  fields,
  onLoad: fetchAll,
  actions: { create: true, edit: false, delete: false, export: true }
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

const teamSelectOptions = computed(() => [
  { label: text('未绑定团队', 'No Team'), description: '', value: null as number | null },
  ...teams.value.map(t => ({
    label: teamLeafName(t.name),
    description: teamParentPath(t.name) ? `${teamParentPath(t.name)} · ${t.code}` : t.code,
    value: t.id
  }))
])

const userSelectOptions = computed(() =>
  users.value.map(u => ({
    label: `${u.displayName} (@${u.username})`,
    description: u.teamName ? teamLeafName(u.teamName) : text('未绑定团队', 'No team'),
    value: u.id
  }))
)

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

const detailItems = computed<DescriptionItem<UserKeyRow>[]>(() => [
  { key: 'displayName', label: text('姓名', 'Display Name') },
  { key: 'username', label: text('用户名', 'Username') },
  { key: 'email', label: text('工作邮箱', 'Email'), format: v => String(v || '—') },
  { key: 'effectiveTeamLeaf', label: text('所属团队', 'Team'), format: v => String(v || text('未绑定团队', 'No team')) },
  { key: 'keyAlias', label: text('主 Key 别名', 'Primary Key Alias'), format: v => String(v || text('未签发', 'Not issued')) },
  { key: 'keyPrefix', label: text('脱敏前缀', 'Masked Prefix'), format: v => String(v || '—') },
  {
    key: 'budgetUsd',
    label: text('预算上限', 'Budget'),
    format: (_v, r) => r.primaryKey?.budgetUsd != null
      ? `¥${r.primaryKey.budgetUsd} / ${r.primaryKey.budgetResetDuration}`
      : r.primaryKey ? text('不限', 'Unlimited') : '—'
  },
  {
    key: 'syncStatus',
    label: 'TPM / RPM',
    format: (_v, r) => r.primaryKey
      ? `${r.primaryKey.tpmLimit != null ? formatTokens(r.primaryKey.tpmLimit) : '∞'} / ${r.primaryKey.rpmLimit != null ? r.primaryKey.rpmLimit : '∞'}`
      : '—'
  },
  { key: 'createdAt', label: text('人员创建时间', 'User Created'), format: v => formatTime(String(v || '')) }
])

const selectedCreateTeam = computed(() =>
  teams.value.find(t => t.id === keyForm.teamId) || null
)

const lastAutoAlias = ref('')

function defaultAliasForUser(user?: UserDTO | null): string {
  if (!user) return ''
  const raw = (user.displayName || user.username || '').trim()
  return raw.replace(/\s*[（(][\s\S]*$/, '').trim() || raw
}

watch(() => keyForm.userId, (uid) => {
  if (editingKey.value) return
  const u = users.value.find(x => x.id === uid)
  if (!u) return
  keyForm.teamId = u.teamId
  const nextAlias = defaultAliasForUser(u)
  if (!keyForm.alias.trim() || keyForm.alias === lastAutoAlias.value) {
    keyForm.alias = nextAlias
  }
  lastAutoAlias.value = nextAlias
})

function syncBadgeColor(status: string): 'success' | 'warning' | 'error' | 'neutral' {
  if (status === 'synced') return 'success'
  if (status === 'pending' || status === 'partial_failed') return 'warning'
  if (status === 'failed' || status === 'revoked') return 'error'
  return 'neutral'
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

// --- User CRUD ---
function openCreateUser() {
  editingUser.value = null
  const defaultTeam = (quickFacets.value.teamId as number[] | undefined)?.[0] ?? null
  Object.assign(userForm, {
    username: '',
    displayName: '',
    email: '',
    teamId: defaultTeam,
    isActive: true
  })
  userFormOpen.value = true
}

function openEditUser(u: UserDTO) {
  editingUser.value = u
  Object.assign(userForm, {
    username: u.username,
    displayName: u.displayName,
    email: u.email,
    teamId: u.teamId,
    isActive: u.isActive
  })
  userFormOpen.value = true
}

async function saveUser() {
  savingUser.value = true
  try {
    if (editingUser.value) {
      await api.updateUser(editingUser.value.id, {
        displayName: userForm.displayName.trim(),
        email: userForm.email.trim(),
        teamId: userForm.teamId,
        isActive: userForm.isActive
      })
      toast.add({ title: text('人员信息已更新', 'User updated'), color: 'success' })
    } else {
      await api.createUser({
        username: userForm.username.trim(),
        displayName: userForm.displayName.trim(),
        email: userForm.email.trim(),
        teamId: userForm.teamId,
        isActive: userForm.isActive
      })
      toast.add({ title: text('人员已创建，可直接为其签发 Key', 'User created'), color: 'success' })
    }
    userFormOpen.value = false
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingUser.value = false
  }
}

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

// --- Virtual Key CRUD & Governance ---
function openCreateKey(presetUser?: UserDTO | null) {
  if (!users.value.length) {
    toast.add({ title: text('请先新增一名人员后再签发 Key', 'Please add a user first'), color: 'warning' })
    openCreateUser()
    return
  }
  editingKey.value = null
  const queryUserId = route.query.userId ? Number(route.query.userId) : 0
  const targetUser = presetUser
    || users.value.find(u => u.id === queryUserId)
    || users.value[0]
  const baseAlias = defaultAliasForUser(targetUser)
  // If issuing a 2nd key for a user who already has one with that alias, append a numeric suffix
  const existingAliases = new Set(keys.value.map(k => k.alias.toLowerCase()))
  let initialAlias = baseAlias
  if (initialAlias && existingAliases.has(initialAlias.toLowerCase())) {
    let idx = 2
    while (existingAliases.has(`${baseAlias}-${idx}`.toLowerCase())) idx++
    initialAlias = `${baseAlias}-${idx}`
  }
  lastAutoAlias.value = initialAlias
  Object.assign(keyForm, {
    userId: targetUser?.id || 0,
    teamId: targetUser?.teamId ?? null,
    alias: initialAlias,
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    extraModelIds: [],
    isActive: true
  })
  keyFormOpen.value = true
}

function openEditKey(k: VirtualKeyDTO) {
  editingKey.value = k
  Object.assign(keyForm, {
    userId: k.userId,
    teamId: k.teamId,
    alias: k.alias,
    description: k.description,
    budgetUsd: k.budgetUsd != null ? String(k.budgetUsd) : '',
    budgetResetDuration: k.budgetResetDuration || '1M',
    tpmLimit: k.tpmLimit != null ? String(k.tpmLimit) : '',
    rpmLimit: k.rpmLimit != null ? String(k.rpmLimit) : '',
    extraModelIds: k.extraModels.map(m => m.id),
    isActive: k.isActive
  })
  keyFormOpen.value = true
}

function openUnionDrawer(k: VirtualKeyDTO) {
  activeKey.value = k
  unionDrawerOpen.value = true
}

function openDetail(row: UserKeyRow) {
  detailRow.value = row
  detailOpen.value = true
}

function toggleCreateExtra(modelId: number) {
  keyForm.extraModelIds = keyForm.extraModelIds.includes(modelId)
    ? keyForm.extraModelIds.filter(x => x !== modelId)
    : [...keyForm.extraModelIds, modelId]
}

async function saveKey() {
  savingKey.value = true
  try {
    const common = {
      teamId: keyForm.teamId,
      alias: keyForm.alias.trim(),
      description: keyForm.description.trim(),
      budgetUsd: parseOptionalNumber(keyForm.budgetUsd),
      budgetResetDuration: keyForm.budgetResetDuration || '1M',
      tpmLimit: parseOptionalNumber(keyForm.tpmLimit),
      rpmLimit: parseOptionalNumber(keyForm.rpmLimit)
    }
    if (editingKey.value) {
      const res = await api.updateKey(editingKey.value.id, {
        ...common,
        isActive: keyForm.isActive
      })
      toast.add({
        title: text('Virtual Key 已更新并同步', 'Virtual Key updated & synced'),
        description: `${res.syncSummary.succeeded}/${res.syncSummary.total} ${text('节点成功', 'nodes synced')}`,
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
      keyFormOpen.value = false
    } else {
      const res = await api.createKey({
        userId: Number(keyForm.userId),
        ...common,
        extraModelIds: keyForm.extraModelIds
      })
      keyFormOpen.value = false
      revealedSecret.value = res.plaintextKey
      revealedAlias.value = res.key.alias
      revealedReason.value = 'created'
      secretModalOpen.value = true
    }
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingKey.value = false
  }
}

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
      revealedSecret.value = res.plaintextKey
      revealedAlias.value = res.key.alias
      revealedReason.value = 'rotated'
      secretModalOpen.value = true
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
        label: text('鉴权并复制完整明文 Key', 'Verify & Copy Plaintext Key'),
        icon: 'i-lucide-shield-check',
        onSelect: () => { void handleCopyMaskedKey(pk) }
      },
      {
        label: text('配置个人额外模型 & 并集', 'Configure Extra & Union'),
        icon: 'i-lucide-layers',
        onSelect: () => openUnionDrawer(pk)
      },
      {
        label: text('编辑 Key 配额与绑定团队', 'Edit Key Quotas & Team'),
        icon: 'i-lucide-sliders-horizontal',
        onSelect: () => openEditKey(pk)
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
        onSelect: () => openCreateKey(row.user)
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
        label: text('签发 Virtual Key', 'Issue Virtual Key'),
        icon: 'i-lucide-key-round',
        onSelect: () => openCreateKey(row.user)
      }
    ])
  }

  groups.push([
    {
      label: text('编辑人员信息', 'Edit User Profile'),
      icon: 'i-lucide-user-pen',
      onSelect: () => openEditUser(row.user)
    },
    {
      label: text('查看详情', 'View Details'),
      icon: 'i-lucide-eye',
      onSelect: () => openDetail(row)
    },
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
      settings-key="closeai:users-keys"
      :card-view="cardView"
      :search-fields="['displayName', 'username', 'effectiveTeamLeaf', 'keyAlias', 'keyPrefix']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :default-page-size="20"
      expandable
      fill
      row-dblclick-action="detail"
      @create="openCreateKey()"
      @detail="openDetail"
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
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-user-plus"
                :label="text('新增人员', 'Add User')"
                @click="openCreateUser"
              />
            </div>
          </template>
        </VQuickFilterBar>
      </template>

      <!-- Col 1: User & Leaf Team -->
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
              <span class="truncate font-medium text-highlighted">{{ row.original.displayName }}</span>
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
              @click.stop="openUnionDrawer(row.original.primaryKey)"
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
            @click.stop="openCreateKey(row.original.user)"
          />
        </div>

        <div v-else>
          <UButton
            size="xs"
            color="primary"
            variant="soft"
            icon="i-lucide-key-round"
            :label="text('签发 Key', 'Issue Key')"
            @click.stop="openCreateKey(row.original.user)"
          />
        </div>
      </template>

      <!-- Col 3: Effective Model Union -->
      <template #effectiveModelCount-cell="{ row }">
        <button
          v-if="row.original.primaryKey && !row.original.primaryKey.revokedAt"
          type="button"
          class="inline-flex cursor-pointer flex-wrap items-center gap-1 rounded-md py-0.5 text-left transition-colors hover:bg-muted/50"
          @click.stop="openUnionDrawer(row.original.primaryKey)"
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
                  icon="i-lucide-layers"
                  :label="text('调整个人额外模型', 'Edit Extra Models')"
                  @click="openUnionDrawer(getSelectedExpandedKey(row.original)!)"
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
                @click="openCreateKey(row.original.user)"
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
                {{ text('该人员尚未签发 Virtual Key；签发后将自动继承所属团队的模型包，并支持独立追加个人模型。', 'No Virtual Key issued yet; issuing one automatically inherits team packages.') }}
              </span>
              <UButton
                size="xs"
                color="primary"
                icon="i-lucide-key-round"
                :label="text('立即签发 Key', 'Issue Key')"
                @click="openCreateKey(row.original.user)"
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
              icon="i-lucide-user-pen"
              :label="text('编辑人员', 'Edit User')"
              @click="openEditUser(row.original.user)"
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
                <p class="truncate text-sm font-semibold text-highlighted">{{ row.original.displayName }}</p>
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
                @click.stop="openCreateKey(row.original.user)"
              />
            </template>
          </div>
        </div>
      </template>
    </VResourceTable>

    <!-- Key Union & Extra Models Slideover -->
    <KeysKeyUnionDrawer
      v-model:open="unionDrawerOpen"
      :virtual-key="activeKey"
      :models="models"
      @updated="reloadTable"
      @sync="handleSyncKey"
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

    <!-- Unified Detail Drawer -->
    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? `${detailRow.displayName} (@${detailRow.username})` : text('人员与 Key 详情', 'Details')"
      :description="detailRow?.keyPrefix || detailRow?.effectiveTeamName"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full flex-wrap justify-end gap-2">
          <UButton
            v-if="detailRow"
            color="neutral"
            variant="outline"
            icon="i-lucide-user-pen"
            :label="text('编辑人员', 'Edit User')"
            @click="() => { detailOpen = false; openEditUser(detailRow!.user) }"
          />
          <template v-if="detailRow?.primaryKey && !detailRow.primaryKey.revokedAt">
            <UButton
              :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
              variant="outline"
              icon="i-lucide-shield-check"
              :loading="revealingKeyId === detailRow.primaryKey.id"
              :label="text('鉴权复制明文', 'Verify & Copy')"
              @click="() => { if (detailRow?.primaryKey) void handleCopyMaskedKey(detailRow.primaryKey) }"
            />
            <UButton
              color="neutral"
              variant="outline"
              icon="i-lucide-layers"
              :label="text('并集与额外模型', 'Union & Extra')"
              @click="() => { detailOpen = false; openUnionDrawer(detailRow!.primaryKey!) }"
            />
            <UButton
              color="primary"
              icon="i-lucide-pencil"
              :label="text('编辑 Key', 'Edit Key')"
              @click="() => { detailOpen = false; openEditKey(detailRow!.primaryKey!) }"
            />
          </template>
          <UButton
            v-else-if="detailRow"
            color="primary"
            icon="i-lucide-key-round"
            :label="text('签发 Virtual Key', 'Issue Key')"
            @click="() => { detailOpen = false; openCreateKey(detailRow!.user) }"
          />
        </div>
      </template>
    </VDetailDrawer>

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

    <!-- Create / Edit User Slideover -->
    <USlideover
      v-model:open="userFormOpen"
      :title="editingUser ? text('编辑人员信息', 'Edit User') : text('新增人员', 'Add User')"
      :ui="{ content: 'w-full max-w-md' }"
    >
      <template #body>
        <UForm
          id="user-form"
          :schema="userSchema"
          :state="userForm"
          class="space-y-4"
          @submit="saveUser"
        >
          <UFormField name="username" :label="text('用户名 (username)', 'Username')" required>
            <UInput v-model="userForm.username" :disabled="!!editingUser" placeholder="e.g. zhangsan" class="w-full font-mono" />
          </UFormField>
          <UFormField name="displayName" :label="text('姓名 / 昵称', 'Display Name')" required>
            <UInput v-model="userForm.displayName" placeholder="e.g. 张三" class="w-full" />
          </UFormField>
          <UFormField name="email" :label="text('工作邮箱', 'Email')">
            <UInput v-model="userForm.email" type="email" placeholder="zhangsan@company.com" class="w-full" />
          </UFormField>
          <UFormField name="teamId" :label="text('默认所属团队', 'Default Team')">
            <USelectMenu
              v-model="userForm.teamId"
              value-key="value"
              virtualize
              :items="teamSelectOptions"
              :placeholder="text('搜索并选择团队...', 'Search & select team...')"
              class="w-full"
            />
          </UFormField>
          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="userForm.isActive" :label="text('启用账号', 'Active')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="userFormOpen = false" />
          <UButton type="submit" form="user-form" color="primary" :loading="savingUser" :label="text('保存', 'Save')" />
        </div>
      </template>
    </USlideover>

    <!-- Create / Edit Key Slideover -->
    <USlideover
      v-model:open="keyFormOpen"
      :title="editingKey ? text('编辑 Virtual Key', 'Edit Virtual Key') : text('签发新 Virtual Key', 'Issue Virtual Key')"
      :description="editingKey
        ? text('切换所属团队仅更新团队继承部分，绝不清空已配置的个人额外模型。', 'Changing teams updates inherited models only; extra_models are preserved.')
        : text('明文密钥仅在签发完成时展示一次，请即时妥善保存。', 'The plaintext key is shown once upon issuance.')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="key-form"
          :schema="keySchema"
          :state="keyForm"
          class="space-y-4"
          @submit="saveKey"
        >
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="userId" :label="text('所属人员', 'Owner User')" required>
              <USelectMenu
                v-model="keyForm.userId"
                value-key="value"
                virtualize
                :disabled="!!editingKey"
                :items="userSelectOptions"
                :placeholder="text('搜索并选择人员...', 'Search & select user...')"
                class="w-full"
              />
            </UFormField>
            <UFormField name="teamId" :label="text('绑定团队（自动继承模型包）', 'Bind Team')">
              <USelectMenu
                v-model="keyForm.teamId"
                value-key="value"
                virtualize
                :items="teamSelectOptions"
                :placeholder="text('搜索并选择团队...', 'Search & select team...')"
                class="w-full"
              />
            </UFormField>
          </div>

          <div v-if="selectedCreateTeam" class="rounded-lg border border-default bg-muted/25 p-3 text-xs">
            <div class="text-muted">
              {{ text('将从团队自动继承以下模型：', 'Models automatically inherited from team:') }}
              <span class="font-medium text-highlighted">{{ teamLeafName(selectedCreateTeam.name) }}</span>
            </div>
            <div v-if="selectedCreateTeam.inheritedModels.length" class="mt-1.5 flex flex-wrap gap-1">
              <UBadge
                v-for="m in selectedCreateTeam.inheritedModels"
                :key="m.id"
                color="info"
                variant="subtle"
                size="xs"
                class="font-mono"
              >
                {{ m.fullModelName }}
              </UBadge>
            </div>
            <span v-else class="mt-1 inline-block text-dimmed">{{ text('该团队暂未分配模型包', 'Team has no packages yet') }}</span>
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="alias" :label="text('Key 别名', 'Key Alias')" required>
              <UInput v-model="keyForm.alias" placeholder="e.g. 张三" class="w-full font-mono" />
            </UFormField>
            <UFormField name="budgetResetDuration" :label="text('预算重置周期', 'Budget Reset')">
              <USelect
                v-model="keyForm.budgetResetDuration"
                :items="[
                  { label: text('每月 (1M)', 'Monthly (1M)'), value: '1M' },
                  { label: text('每周 (1w)', 'Weekly (1w)'), value: '1w' },
                  { label: text('每天 (1d)', 'Daily (1d)'), value: '1d' },
                  { label: text('每小时 (1h)', 'Hourly (1h)'), value: '1h' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>

          <UFormField name="description" :label="text('用途备注', 'Description')">
            <UInput v-model="keyForm.description" :placeholder="text('如 Claude Code / 本地 IDE 专用', 'e.g. Claude Code / IDE')" class="w-full" />
          </UFormField>

          <div class="grid grid-cols-3 gap-3">
            <UFormField name="budgetUsd" :label="text('预算 (¥)', 'Budget (¥)')">
              <UInput v-model="keyForm.budgetUsd" type="number" step="1" placeholder="Optional" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="tpmLimit" :label="text('TPM 限流', 'TPM Limit')">
              <UInput v-model="keyForm.tpmLimit" type="number" placeholder="Optional" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="rpmLimit" :label="text('RPM 限流', 'RPM Limit')">
              <UInput v-model="keyForm.rpmLimit" type="number" placeholder="Optional" class="w-full tabular-nums" />
            </UFormField>
          </div>

          <div v-if="!editingKey && models.length" class="space-y-2">
            <div class="flex items-center justify-between text-xs font-medium text-highlighted">
              <span>{{ text('可选：初始个人额外追加模型 (extra_models)', 'Optional: Initial Extra Models') }}</span>
              <span class="text-muted tabular-nums">{{ keyForm.extraModelIds.length }}</span>
            </div>
            <div class="max-h-40 space-y-1 overflow-y-auto rounded-lg border border-default p-2">
              <label v-for="m in models" :key="m.id" class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1 text-xs hover:bg-muted/50">
                <UCheckbox :model-value="keyForm.extraModelIds.includes(m.id)" @update:model-value="toggleCreateExtra(m.id)" />
                <span class="font-mono text-highlighted">{{ m.fullModelName }}</span>
              </label>
            </div>
          </div>

          <div v-if="editingKey" class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="keyForm.isActive" :label="text('启用该 Key（关闭后 Bifrost 立即拒绝推理）', 'Active (disabling immediately blocks inference)')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="keyFormOpen = false" />
          <UButton
            type="submit"
            form="key-form"
            color="primary"
            :loading="savingKey"
            :label="editingKey ? text('保存并同步', 'Save & Sync') : text('签发并同步', 'Issue & Sync')"
          />
        </div>
      </template>
    </USlideover>
  </div>
</template>
