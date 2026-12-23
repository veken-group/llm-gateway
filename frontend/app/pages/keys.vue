<script setup lang="ts">
import * as z from 'zod'
import { InfraError } from 'v-nuxt-ui/infra'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { ModelDTO, TeamDTO, UserDTO, VirtualKeyDTO } from '~/types/api'

defineOptions({ name: 'CloseAiKeysPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useCloseAiApi()
const stepUp = useStepUpAuth()
const toast = useToast()

const keys = ref<VirtualKeyDTO[]>([])
const users = ref<UserDTO[]>([])
const teams = ref<TeamDTO[]>([])
const models = ref<ModelDTO[]>([])

const statusTab = ref<'all' | 'active' | 'drift' | 'revoked'>('all')
const quickFacets = ref<Record<string, any>>({
  ...(route.query.teamId ? { teamId: [Number(route.query.teamId)] } : {}),
  ...(route.query.userId ? { userId: [Number(route.query.userId)] } : {})
})
const quickSearch = ref('')
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')
const expandedTabs = ref<Record<number, 'union' | 'nodes'>>({})

// Drawers & Modals
const unionDrawerOpen = ref(false)
const activeKey = ref<VirtualKeyDTO | null>(null)
const detailOpen = ref(false)
const detailRow = ref<VirtualKeyDTO | null>(null)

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

// Create / Edit Key Slideover
const formOpen = ref(false)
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
}

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  const teamIds = quickFacets.value.teamId as number[] | undefined
  const userIds = quickFacets.value.userId as number[] | undefined
  const syncStates = quickFacets.value.syncStatus as string[] | undefined
  return keys.value.filter((k) => {
    if (statusTab.value === 'active' && (!k.isActive || k.revokedAt)) return false
    if (statusTab.value === 'drift' && (k.syncStatus === 'synced' || k.revokedAt)) return false
    if (statusTab.value === 'revoked' && !k.revokedAt) return false
    if (teamIds?.length && (!k.teamId || !teamIds.includes(k.teamId))) return false
    if (userIds?.length && !userIds.includes(k.userId)) return false
    if (syncStates?.length && !syncStates.includes(k.syncStatus)) return false
    if (!q) return true
    return (
      k.alias.toLowerCase().includes(q)
      || k.userName.toLowerCase().includes(q)
      || k.userDisplayName.toLowerCase().includes(q)
      || (k.teamName || '').toLowerCase().includes(q)
      || k.keyPrefix.toLowerCase().includes(q)
    )
  })
})

const fields = [
  makeFieldMeta('alias', 'string'),
  makeFieldMeta('keyPrefix', 'string'),
  makeFieldMeta('userDisplayName', 'string'),
  makeFieldMeta('teamName', 'enum'),
  makeFieldMeta('budgetUsd', 'number'),
  makeFieldMeta('syncStatus', 'enum'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('updatedAt', 'datetime')
]

const source = createCloseAiLocalSource<VirtualKeyDTO>({
  resource: 'closeai-keys',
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
  { value: 'all', label: text('全部', 'All'), count: keys.value.length },
  { value: 'active', label: text('生效中', 'Active'), count: keys.value.filter(k => k.isActive && !k.revokedAt).length },
  { value: 'drift', label: text('同步异常', 'Sync Issues'), count: keys.value.filter(k => !k.revokedAt && k.syncStatus !== 'synced').length },
  { value: 'revoked', label: text('已吊销', 'Revoked'), count: keys.value.filter(k => Boolean(k.revokedAt)).length }
])

const quickFilterFacets = computed(() => [
  {
    key: 'teamId',
    label: text('团队', 'Team'),
    icon: 'i-lucide-users',
    multiple: true,
    options: teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
  },
  {
    key: 'userId',
    label: text('人员', 'User'),
    icon: 'i-lucide-user-round',
    multiple: true,
    options: users.value.map(u => ({ label: `${u.displayName} (@${u.username})`, value: u.id }))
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
      { label: 'Failed', value: 'failed' }
    ]
  }
])

const filterChoices = computed(() => ({
  teamName: teams.value.map(t => ({ label: t.name, value: t.name })),
  syncStatus: [
    { label: 'Synced', value: 'synced' },
    { label: 'Pending', value: 'pending' },
    { label: 'Partial Failed', value: 'partial_failed' },
    { label: 'Failed', value: 'failed' }
  ],
  isActive: [
    { label: text('启用', 'Active'), value: true },
    { label: text('禁用', 'Disabled'), value: false }
  ]
}))

const columns = computed<TableColumn<VirtualKeyDTO>[]>(() => [
  { accessorKey: 'alias', header: text('Key 别名 & 前缀', 'Key Alias & Prefix'), size: 220 },
  { accessorKey: 'userDisplayName', header: text('人员 / 团队', 'Owner / Team'), size: 190 },
  { accessorKey: 'effectiveModels', header: text('生效并集（继承 + 额外）', 'Effective Union'), size: 250 },
  { accessorKey: 'budgetUsd', header: text('预算 / 限流', 'Quota / Limits'), size: 180 },
  { accessorKey: 'syncStatus', header: text('状态 / 同步', 'Status / Sync'), size: 150 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 2,
  gap: 12,
  density: 'standard',
  titleField: 'alias',
  statusField: 'syncStatus',
  statusColor: ({ value }) => syncBadgeColor(String(value)),
  fields: ['keyPrefix', 'userDisplayName', 'teamName', 'budgetUsd']
}))

const detailItems = computed<DescriptionItem<VirtualKeyDTO>[]>(() => [
  { key: 'alias', label: text('Key 别名', 'Alias') },
  { key: 'keyPrefix', label: text('脱敏前缀', 'Masked Prefix') },
  { key: 'userDisplayName', label: text('所属人员', 'User') },
  { key: 'teamName', label: text('绑定团队', 'Team'), format: v => String(v || text('无团队', 'No team')) },
  { key: 'budgetUsd', label: text('预算上限', 'Budget'), format: (v, r) => v != null ? `¥${v} / ${r.budgetResetDuration}` : text('不限', 'Unlimited') },
  { key: 'tpmLimit', label: 'TPM / RPM', format: (_v, r) => `${r.tpmLimit != null ? formatTokens(r.tpmLimit) : '∞'} / ${r.rpmLimit != null ? r.rpmLimit : '∞'}` },
  { key: 'syncStatus', label: text('同步状态', 'Sync Status') },
  { key: 'lastSyncedAt', label: text('上次同步', 'Last Synced'), format: v => formatTime(String(v || '')) },
  { key: 'description', label: text('描述', 'Description'), span: 2 }
])

const teamOptions = computed(() => [
  { label: text('未绑定团队', 'No Team'), value: null },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
])

const userOptions = computed(() =>
  users.value.map(u => ({ label: `${u.displayName} (@${u.username})`, value: u.id }))
)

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
  if (!editingKey.value && uid) {
    const u = users.value.find(x => x.id === uid)
    if (u) {
      if (u.teamId != null) {
        keyForm.teamId = u.teamId
      }
      const nextAlias = defaultAliasForUser(u)
      if (!keyForm.alias.trim() || keyForm.alias.trim() === lastAutoAlias.value) {
        keyForm.alias = nextAlias
        lastAutoAlias.value = nextAlias
      }
    }
  }
})

function syncBadgeColor(status: string): 'success' | 'warning' | 'error' | 'neutral' {
  if (status === 'synced') return 'success'
  if (status === 'partial_failed' || status === 'pending') return 'warning'
  if (status === 'failed') return 'error'
  return 'neutral'
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

function toggleCreateExtra(id: number) {
  keyForm.extraModelIds = keyForm.extraModelIds.includes(id)
    ? keyForm.extraModelIds.filter(x => x !== id)
    : [...keyForm.extraModelIds, id]
}

function openCreate() {
  if (!users.value.length) {
    toast.add({ title: text('请先在人员台账中创建人员', 'Please create a user first'), color: 'warning' })
    void navigateTo('/users')
    return
  }
  editingKey.value = null
  const scopedUserIds = quickFacets.value.userId as number[] | undefined
  const initialUser = (scopedUserIds?.length ? users.value.find(u => u.id === scopedUserIds[0]) : null) || users.value[0]
  const autoAlias = defaultAliasForUser(initialUser)
  lastAutoAlias.value = autoAlias
  Object.assign(keyForm, {
    userId: initialUser?.id || 0,
    teamId: initialUser?.teamId ?? null,
    alias: autoAlias,
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    extraModelIds: [],
    isActive: true
  })
  formOpen.value = true
}

function openEdit(k: VirtualKeyDTO) {
  if (k.revokedAt) {
    toast.add({ title: text('已吊销的 Key 不可编辑', 'Revoked keys cannot be edited'), color: 'warning' })
    return
  }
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
  formOpen.value = true
}

function openUnionDrawer(k: VirtualKeyDTO) {
  activeKey.value = k
  unionDrawerOpen.value = true
}

function openDetail(k: VirtualKeyDTO) {
  detailRow.value = k
  detailOpen.value = true
}

async function saveKey() {
  savingKey.value = true
  try {
    if (editingKey.value) {
      const res = await api.updateKey(editingKey.value.id, {
        alias: keyForm.alias.trim(),
        description: keyForm.description.trim(),
        teamId: keyForm.teamId,
        budgetUsd: parseOptionalNumber(keyForm.budgetUsd),
        budgetResetDuration: keyForm.budgetResetDuration || '1M',
        tpmLimit: parseOptionalNumber(keyForm.tpmLimit),
        rpmLimit: parseOptionalNumber(keyForm.rpmLimit),
        isActive: keyForm.isActive
      })
      toast.add({
        title: text('Virtual Key 已更新并同步', 'Virtual Key updated & synced'),
        description: `${res.syncSummary.succeeded}/${res.syncSummary.total} ${text('节点成功', 'nodes synced')}`,
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
    } else {
      const res = await api.createKey({
        userId: Number(keyForm.userId),
        teamId: keyForm.teamId,
        alias: keyForm.alias.trim(),
        description: keyForm.description.trim(),
        budgetUsd: parseOptionalNumber(keyForm.budgetUsd),
        budgetResetDuration: keyForm.budgetResetDuration || '1M',
        tpmLimit: parseOptionalNumber(keyForm.tpmLimit),
        rpmLimit: parseOptionalNumber(keyForm.rpmLimit),
        extraModelIds: keyForm.extraModelIds
      })
      revealedSecret.value = res.plaintextKey
      revealedAlias.value = res.key.alias
      revealedReason.value = 'created'
      secretModalOpen.value = true
    }
    formOpen.value = false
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

async function handleCopyMaskedKey(row: VirtualKeyDTO) {
  if (row.revokedAt) {
    toast.add({ title: text('已吊销的 Key 无法查看或复制明文', 'Revoked keys cannot be revealed'), color: 'warning' })
    return
  }
  if (!stepUp.isUnlocked.value) {
    revealTarget.value = row
    revealInitialPlaintext.value = ''
    revealModalOpen.value = true
    return
  }
  revealingKeyId.value = row.id
  try {
    const res = await api.revealKey(row.id, stepUp.token.value)
    const ok = await writeClipboardText(res.plaintextKey)
    if (ok) {
      toast.add({
        title: text(`已复制「${row.alias}」完整明文 Key`, `Copied plaintext key "${row.alias}"`),
        description: text('本次复制已记入安全审计日志。', 'Recorded in security audit log.'),
        color: 'success',
        icon: 'i-lucide-shield-check'
      })
    } else {
      revealTarget.value = row
      revealInitialPlaintext.value = res.plaintextKey
      revealModalOpen.value = true
    }
  } catch (err) {
    if (err instanceof InfraError && err.reason === 'auth.step_up_required') {
      stepUp.clearLocal()
      revealTarget.value = row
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

function rowMenuItems(row: VirtualKeyDTO): DropdownMenuItem[][] {
  return [
    [
      {
        label: text('鉴权并复制完整明文 Key', 'Verify & Copy Plaintext Key'),
        icon: 'i-lucide-shield-check',
        disabled: Boolean(row.revokedAt),
        onSelect: () => {
          void handleCopyMaskedKey(row)
        }
      },
      {
        label: text('配置个人额外模型 & 并集', 'Configure Extra & Union'),
        icon: 'i-lucide-layers',
        onSelect: () => openUnionDrawer(row)
      },
      {
        label: text('立即重同步至 Bifrost', 'Re-sync to Bifrost'),
        icon: 'i-lucide-refresh-cw',
        onSelect: () => {
          void handleSyncKey(row)
        }
      }
    ],
    [
      {
        label: text('轮换密钥 (Rotate)', 'Rotate secret'),
        icon: 'i-lucide-rotate-cw',
        disabled: Boolean(row.revokedAt),
        onSelect: () => askKeyLifecycleAction(row, 'rotate')
      },
      {
        label: text('吊销密钥 (Revoke)', 'Revoke key'),
        icon: 'i-lucide-ban',
        color: 'error',
        disabled: Boolean(row.revokedAt),
        onSelect: () => askKeyLifecycleAction(row, 'revoke')
      }
    ]
  ]
}

function getExpandedTab(id: number): 'union' | 'nodes' {
  return expandedTabs.value[id] ?? 'union'
}

function expansionNav(id: number) {
  const cur = getExpandedTab(id)
  return [
    {
      label: text('并集权限拆解', 'Union Breakdown'),
      icon: 'i-lucide-layers',
      active: cur === 'union',
      onSelect: () => {
        expandedTabs.value[id] = 'union'
      }
    },
    {
      label: text('多节点同步绑定', 'Node Bindings'),
      icon: 'i-lucide-network',
      active: cur === 'nodes',
      onSelect: () => {
        expandedTabs.value[id] = 'nodes'
      }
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
      :title="text('Virtual Key 治理', 'Virtual Keys')"
      settings-key="closeai:keys"
      :card-view="cardView"
      :search-fields="['alias', 'keyPrefix', 'userDisplayName', 'teamName']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :default-page-size="20"
      expandable
      fill
      row-dblclick-action="detail"
      @create="openCreate"
      @edit="openEdit"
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
          :search-placeholder="text('检索别名 / 人员 / 团队 / 前缀...', 'Search alias / user / team / prefix...')"
        >
          <template #right>
            <div class="flex items-center gap-1.5">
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
                to="/users"
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-user-round"
                :label="text('人员台账', 'Users')"
              />
            </div>
          </template>
        </VQuickFilterBar>
      </template>

      <template #alias-cell="{ row }">
        <div class="min-w-0" :class="(row.original.revokedAt || !row.original.isActive) && 'opacity-50'">
          <button
            type="button"
            class="block max-w-full cursor-pointer truncate font-semibold text-highlighted hover:text-primary hover:underline"
            @click.stop="openUnionDrawer(row.original)"
          >
            {{ row.original.alias }}
          </button>
          <div class="mt-0.5 flex items-center gap-1">
            <span
              class="truncate font-mono text-[11px] text-muted"
              :title="text('脱敏前缀（点击右侧鉴权按钮复制完整明文 Key）', 'Masked prefix (click verify button to copy plaintext key)')"
            >
              {{ row.original.keyPrefix || '—' }}
            </span>
            <UButton
              v-if="!row.original.revokedAt && row.original.keyPrefix"
              size="xs"
              :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
              variant="ghost"
              square
              :loading="revealingKeyId === row.original.id"
              :icon="stepUp.isUnlocked.value ? 'i-lucide-copy' : 'i-lucide-key-round'"
              :title="stepUp.isUnlocked.value
                ? text('已通过二次鉴权，点击直接复制完整明文 Key', 'Unlocked — click to copy plaintext key')
                : text('需二次鉴权后复制完整明文 Key', 'Step-up auth required to copy plaintext key')"
              class="size-5 shrink-0"
              @click.stop="handleCopyMaskedKey(row.original)"
            />
          </div>
        </div>
      </template>

      <template #userDisplayName-cell="{ row }">
        <div class="min-w-0 text-xs" :class="(row.original.revokedAt || !row.original.isActive) && 'opacity-50'">
          <div class="truncate font-medium text-highlighted">
            {{ row.original.userDisplayName }}
            <span class="font-mono font-normal text-muted">@{{ row.original.userName }}</span>
          </div>
          <div class="mt-0.5">
            <UBadge v-if="row.original.teamName" color="info" variant="soft" size="xs">
              {{ row.original.teamName }}
            </UBadge>
            <span v-else class="text-[11px] text-dimmed">{{ text('无团队', 'No team') }}</span>
          </div>
        </div>
      </template>

      <template #effectiveModels-cell="{ row }">
        <button
          type="button"
          class="inline-flex cursor-pointer flex-wrap items-center gap-1 rounded-md py-0.5 text-left transition-colors hover:bg-muted/50"
          @click.stop="openUnionDrawer(row.original)"
        >
          <UBadge color="info" variant="subtle" size="xs" class="tabular-nums">
            {{ text('继承', 'Team') }} {{ row.original.inheritedModels.length }}
          </UBadge>
          <UBadge
            :color="row.original.extraModels.length ? 'warning' : 'neutral'"
            variant="soft"
            size="xs"
            class="tabular-nums"
          >
            +{{ row.original.extraModels.length }} {{ text('额外', 'extra') }}
          </UBadge>
          <span class="text-[11px] text-dimmed">=</span>
          <UBadge
            :color="row.original.effectiveModels.length ? 'success' : 'error'"
            variant="soft"
            size="xs"
            class="tabular-nums"
          >
            {{ row.original.effectiveModels.length }} {{ text('生效', 'eff') }}
          </UBadge>
        </button>
      </template>

      <template #budgetUsd-cell="{ row }">
        <div class="text-xs tabular-nums">
          <div class="font-medium text-highlighted">
            {{ row.original.budgetUsd != null ? `¥${row.original.budgetUsd} / ${row.original.budgetResetDuration}` : text('预算不限', 'Unlimited') }}
          </div>
          <div class="font-mono text-[11px] text-muted">
            TPM {{ row.original.tpmLimit != null ? formatTokens(row.original.tpmLimit) : '∞' }} · RPM {{ row.original.rpmLimit != null ? row.original.rpmLimit : '∞' }}
          </div>
        </div>
      </template>

      <template #syncStatus-cell="{ row }">
        <div class="flex flex-wrap items-center gap-1.5">
          <VTableCellBadge
            :color="row.original.revokedAt ? 'error' : row.original.isActive ? 'success' : 'neutral'"
            variant="subtle"
            :label="row.original.revokedAt ? text('已吊销', 'Revoked') : row.original.isActive ? text('启用', 'Active') : text('禁用', 'Off')"
          />
          <VTableCellBadge
            :color="syncBadgeColor(row.original.syncStatus)"
            variant="soft"
            :label="row.original.syncStatus"
          />
        </div>
      </template>

      <!-- Rich Expandable Row (v-nuxt-ui standard Expansion layout) -->
      <template #expanded="{ row }">
        <div class="@container min-w-0 space-y-3 overflow-hidden">
          <div class="flex min-w-0 items-center justify-between gap-2 rounded-md border border-default bg-muted px-2">
            <UNavigationMenu
              :items="expansionNav(row.original.id)"
              variant="pill"
              highlight
              class="-mb-px min-w-0 overflow-x-auto"
              :ui="{ root: 'py-1', item: 'py-0', list: 'gap-0', link: 'h-7 gap-1 px-2 py-1 text-xs after:-bottom-1', linkLeadingIcon: 'size-3.5' }"
            />
            <div class="flex shrink-0 items-center gap-1.5 py-1">
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-layers"
                :label="text('调整个人额外模型', 'Edit Extra Models')"
                @click="openUnionDrawer(row.original)"
              />
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-refresh-cw"
                :label="text('重同步', 'Sync')"
                @click="handleSyncKey(row.original)"
              />
            </div>
          </div>

          <div v-if="getExpandedTab(row.original.id) === 'union'" class="grid gap-3 @xl:grid-cols-3">
            <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
              <header class="flex min-h-10 items-center justify-between border-b border-default px-3.5 py-2">
                <div class="flex items-center gap-2">
                  <span class="flex size-5 items-center justify-center rounded-(--ui-radius) bg-info/10 text-info">
                    <UIcon name="i-lucide-lock" class="size-3.5" />
                  </span>
                  <h4 class="text-xs font-semibold text-highlighted">{{ text('团队继承 (只读)', 'Team Inherited') }}</h4>
                </div>
                <span class="font-mono text-xs text-muted tabular-nums">{{ row.original.inheritedModels.length }}</span>
              </header>
              <div class="p-3.5">
                <div v-if="row.original.inheritedModels.length" class="flex flex-wrap gap-1">
                  <UBadge
                    v-for="m in row.original.inheritedModels"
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
                <span class="font-mono text-xs text-muted tabular-nums">{{ row.original.extraModels.length }}</span>
              </header>
              <div class="p-3.5">
                <div v-if="row.original.extraModels.length" class="flex flex-wrap gap-1">
                  <UBadge
                    v-for="m in row.original.extraModels"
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
                <span class="font-mono text-xs text-success tabular-nums">{{ row.original.effectiveModels.length }}</span>
              </header>
              <div class="p-3.5">
                <div v-if="row.original.effectiveModels.length" class="flex flex-wrap gap-1">
                  <UBadge
                    v-for="m in row.original.effectiveModels"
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

          <div v-else class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <div v-if="row.original.nodeBindings.length" class="divide-y divide-default text-xs">
              <div v-for="b in row.original.nodeBindings" :key="b.nodeId" class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5">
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
        </div>
      </template>

      <template #card="{ row }">
        <div class="space-y-2.5" :class="(row.original.revokedAt || !row.original.isActive) && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0">
              <button
                type="button"
                class="cursor-pointer truncate text-sm font-semibold text-highlighted hover:text-primary"
                @click.stop="openUnionDrawer(row.original)"
              >
                {{ row.original.alias }}
              </button>
              <div class="mt-0.5 flex items-center gap-1">
                <p class="truncate font-mono text-xs text-muted">{{ row.original.keyPrefix || '—' }}</p>
                <UButton
                  v-if="!row.original.revokedAt && row.original.keyPrefix"
                  size="xs"
                  :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
                  variant="ghost"
                  square
                  :loading="revealingKeyId === row.original.id"
                  :icon="stepUp.isUnlocked.value ? 'i-lucide-copy' : 'i-lucide-key-round'"
                  :title="text('鉴权并复制完整明文 Key', 'Verify & copy plaintext key')"
                  class="size-5 shrink-0"
                  @click.stop="handleCopyMaskedKey(row.original)"
                />
              </div>
            </div>
            <VTableCellBadge :color="syncBadgeColor(row.original.syncStatus)" variant="soft" :label="row.original.syncStatus" />
          </div>
          <div class="flex items-center justify-between text-xs text-muted">
            <span class="truncate">{{ row.original.userDisplayName }} · {{ row.original.teamName || text('无团队', 'No team') }}</span>
            <span class="shrink-0 font-mono text-success tabular-nums">
              {{ row.original.effectiveModels.length }} {{ text('生效模型', 'models') }}
            </span>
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

    <!-- Detail Drawer -->
    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? detailRow.alias : text('Key 详情', 'Key Details')"
      :description="detailRow?.keyPrefix"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton
            v-if="detailRow && !detailRow.revokedAt"
            :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
            variant="outline"
            icon="i-lucide-shield-check"
            :loading="revealingKeyId === detailRow.id"
            :label="text('鉴权复制明文', 'Verify & Copy')"
            @click="() => { if (detailRow) void handleCopyMaskedKey(detailRow) }"
          />
          <UButton
            v-if="detailRow"
            color="neutral"
            variant="outline"
            icon="i-lucide-layers"
            :label="text('并集与额外模型', 'Union & Extra')"
            @click="() => { detailOpen = false; openUnionDrawer(detailRow!) }"
          />
          <UButton
            v-if="detailRow && !detailRow.revokedAt"
            color="primary"
            icon="i-lucide-pencil"
            :label="text('编辑配额', 'Edit')"
            @click="() => { detailOpen = false; openEdit(detailRow!) }"
          />
        </div>
      </template>
    </VDetailDrawer>

    <!-- Confirm Rotate / Revoke Modal -->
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

    <!-- Create / Edit Key Slideover -->
    <USlideover
      v-model:open="formOpen"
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
                :items="userOptions"
                :placeholder="text('搜索并选择人员...', 'Search & select user...')"
                class="w-full"
              />
            </UFormField>
            <UFormField name="teamId" :label="text('绑定团队（自动继承模型包）', 'Bind Team')">
              <USelectMenu
                v-model="keyForm.teamId"
                value-key="value"
                virtualize
                :items="teamOptions"
                :placeholder="text('搜索并选择团队...', 'Search & select team...')"
                class="w-full"
              />
            </UFormField>
          </div>

          <div v-if="selectedCreateTeam" class="rounded-lg border border-default bg-muted/25 p-3 text-xs">
            <div class="text-muted">
              {{ text('将从团队自动继承以下模型：', 'Models automatically inherited from team:') }}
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
              <UInput v-model="keyForm.alias" placeholder="e.g. zhangsan-key" class="w-full font-mono" />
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
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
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
