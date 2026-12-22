<script setup lang="ts">
import type { ModelDTO, TeamDTO, UserDTO, VirtualKeyDTO } from '~/types/api'

defineOptions({ name: 'CloseAiKeysPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useCloseAiApi()
const toast = useToast()

const activeTab = ref<'keys' | 'users'>('keys')
const loading = ref(false)
const keys = ref<VirtualKeyDTO[]>([])
const users = ref<UserDTO[]>([])
const teams = ref<TeamDTO[]>([])
const models = ref<ModelDTO[]>([])

// Filters
const search = ref('')
const filterTeamId = ref<number | undefined>(
  route.query.teamId ? Number(route.query.teamId) : undefined
)
const filterSyncStatus = ref<string | undefined>(undefined)

// Secret one-time modal
const secretModalOpen = ref(false)
const revealedSecret = ref('')
const revealedAlias = ref('')
const revealedReason = ref<'created' | 'rotated'>('created')

// Create / Edit Key Modal
const keyModalOpen = ref(false)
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

// Key Union Permission & Sync Detail Slideover
const detailDrawerOpen = ref(false)
const activeKey = ref<VirtualKeyDTO | null>(null)
const extraDraftIds = ref<number[]>([])
const savingExtra = ref(false)
const actionLoadingId = ref<number | null>(null)

// User Modal
const userModalOpen = ref(false)
const editingUser = ref<UserDTO | null>(null)
const savingUser = ref(false)
const userForm = reactive({
  username: '',
  displayName: '',
  email: '',
  teamId: null as number | null,
  isActive: true
})

const tabItems = computed(() => [
  { label: text('Virtual Key 管理', 'Virtual Keys'), value: 'keys', icon: 'i-lucide-key-round' },
  { label: text('人员管理', 'Users'), value: 'users', icon: 'i-lucide-user-round' }
])

const teamOptions = computed(() => [
  { label: text('未绑定团队', 'No Team'), value: null },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
])

const teamFilterOptions = computed(() => [
  { label: text('全部团队', 'All Teams'), value: undefined },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
])

const userOptions = computed(() =>
  users.value.map(u => ({ label: `${u.displayName} (@${u.username})`, value: u.id }))
)

const filteredKeys = computed(() => {
  const q = search.value.trim().toLowerCase()
  return keys.value.filter((k) => {
    if (filterTeamId.value && k.teamId !== filterTeamId.value) return false
    if (filterSyncStatus.value && k.syncStatus !== filterSyncStatus.value) return false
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

const selectedCreateTeam = computed(() =>
  teams.value.find(t => t.id === keyForm.teamId) || null
)

// Live preview union in drawer: inherited ∪ extraDraftIds
const liveDrawerEffective = computed(() => {
  if (!activeKey.value) return []
  const inheritedSet = new Set(activeKey.value.inheritedModels.map(m => m.id))
  const extraSet = new Set(extraDraftIds.value)
  return models.value
    .filter(m => m.isActive && (inheritedSet.has(m.id) || extraSet.has(m.id)))
    .map(m => ({
      ...m,
      fromTeam: inheritedSet.has(m.id),
      fromExtra: extraSet.has(m.id)
    }))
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

function toggleId(list: number[], id: number): number[] {
  return list.includes(id) ? list.filter(x => x !== id) : [...list, id]
}

async function loadAll() {
  loading.value = true
  try {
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
      const refreshed = keys.value.find(k => k.id === activeKey.value?.id)
      if (refreshed) {
        activeKey.value = refreshed
        extraDraftIds.value = refreshed.extraModels.map(m => m.id)
      }
    }
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function openCreateKey() {
  if (!users.value.length) {
    toast.add({ title: text('请先创建人员账号', 'Please create a user first'), color: 'warning' })
    activeTab.value = 'users'
    return
  }
  editingKey.value = null
  const firstUser = users.value[0]
  Object.assign(keyForm, {
    userId: firstUser?.id || 0,
    teamId: firstUser?.teamId ?? null,
    alias: '',
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    extraModelIds: [],
    isActive: true
  })
  keyModalOpen.value = true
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
  keyModalOpen.value = true
}

watch(() => keyForm.userId, (uid) => {
  if (!editingKey.value && uid) {
    const u = users.value.find(x => x.id === uid)
    if (u && u.teamId != null) {
      keyForm.teamId = u.teamId
    }
  }
})

async function saveKey() {
  if (!keyForm.alias.trim()) {
    toast.add({ title: text('请填写 Key 别名', 'Key alias is required'), color: 'warning' })
    return
  }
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
    keyModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingKey.value = false
  }
}

function openUnionDrawer(k: VirtualKeyDTO) {
  activeKey.value = k
  extraDraftIds.value = k.extraModels.map(m => m.id)
  detailDrawerOpen.value = true
}

async function saveExtraModels() {
  if (!activeKey.value) return
  savingExtra.value = true
  try {
    const res = await api.updateKeyExtraModels(activeKey.value.id, extraDraftIds.value)
    activeKey.value = res.key
    extraDraftIds.value = res.key.extraModels.map(m => m.id)
    toast.add({
      title: text('个人额外模型已更新并同步至 Bifrost', 'Extra models updated & synced'),
      description: text(
        `当前生效模型并集共 ${res.key.effectiveModels.length} 个（不影响团队其他成员）`,
        `${res.key.effectiveModels.length} effective models active (other team members unaffected)`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingExtra.value = false
  }
}

async function handleSyncKey(k: VirtualKeyDTO) {
  actionLoadingId.value = k.id
  try {
    const res = await api.syncKey(k.id)
    toast.add({
      title: text(`Key ${k.alias} 重同步完成`, `Re-synced ${k.alias}`),
      description: `${res.syncSummary.succeeded}/${res.syncSummary.total}`,
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    actionLoadingId.value = null
  }
}

async function handleRotateKey(k: VirtualKeyDTO) {
  actionLoadingId.value = k.id
  try {
    const res = await api.rotateKey(k.id)
    revealedSecret.value = res.plaintextKey
    revealedAlias.value = res.key.alias
    revealedReason.value = 'rotated'
    secretModalOpen.value = true
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    actionLoadingId.value = null
  }
}

async function handleRevokeKey(k: VirtualKeyDTO) {
  actionLoadingId.value = k.id
  try {
    await api.revokeKey(k.id)
    toast.add({ title: text(`Key ${k.alias} 已吊销`, `Key ${k.alias} revoked`), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    actionLoadingId.value = null
  }
}

// Users CRUD
function openCreateUser() {
  editingUser.value = null
  Object.assign(userForm, {
    username: '',
    displayName: '',
    email: '',
    teamId: null,
    isActive: true
  })
  userModalOpen.value = true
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
  userModalOpen.value = true
}

async function saveUser() {
  if (!userForm.username.trim() || !userForm.displayName.trim()) {
    toast.add({ title: text('请填写用户名和姓名', 'Username and display name are required'), color: 'warning' })
    return
  }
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
      toast.add({ title: text('人员已创建', 'User created'), color: 'success' })
    }
    userModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingUser.value = false
  }
}

async function handleDeleteUser(u: UserDTO) {
  try {
    await api.deleteUser(u.id)
    toast.add({ title: text('人员已删除', 'User deleted'), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-3">
          <UIcon name="i-lucide-key-round" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('人员与 Virtual Key 治理', 'Users & Virtual Keys') }}</span>
          <UTabs v-model="activeTab" :items="tabItems" size="xs" variant="pill" :content="false" />
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :loading="loading" @click="loadAll" />
          <UButton
            v-if="activeTab === 'keys'"
            size="xs"
            color="primary"
            icon="i-lucide-plus"
            :label="text('签发 Virtual Key', 'Issue Virtual Key')"
            @click="openCreateKey"
          />
          <UButton
            v-else
            size="xs"
            color="primary"
            icon="i-lucide-user-plus"
            :label="text('新增人员', 'Add User')"
            @click="openCreateUser"
          />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <!-- Virtual Keys Tab -->
        <template v-if="activeTab === 'keys'">
          <div class="flex flex-wrap items-center gap-2">
            <UInput
              v-model="search"
              size="sm"
              icon="i-lucide-search"
              :placeholder="text('搜索 Key 别名 / 人员 / 团队 / 前缀...', 'Search alias / user / team / prefix...')"
              class="w-72"
            />
            <USelect v-model="filterTeamId" size="sm" :items="teamFilterOptions" class="w-52" />
            <USelect
              v-model="filterSyncStatus"
              size="sm"
              :items="[
                { label: text('全部同步状态', 'All Sync States'), value: undefined },
                { label: 'Synced', value: 'synced' },
                { label: 'Pending', value: 'pending' },
                { label: 'Partial Failed', value: 'partial_failed' },
                { label: 'Failed', value: 'failed' }
              ]"
              class="w-40"
            />
            <UBadge color="neutral" variant="soft" class="tabular-nums">
              {{ filteredKeys.length }} Keys
            </UBadge>
          </div>

          <UCard :ui="{ body: 'p-0' }">
            <div v-if="!filteredKeys.length && !loading" class="p-8">
              <UEmpty
                icon="i-lucide-key-round"
                :title="text('暂无 Virtual Key', 'No virtual keys found')"
                :description="text('为每位研发人员签发独立 Key 并绑定团队，默认继承团队模型包并可按需单独追加额外模型', 'Issue per-user Virtual Keys bound to teams with optional extra models')"
              >
                <template #actions>
                  <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('签发 Virtual Key', 'Issue Virtual Key')" @click="openCreateKey" />
                </template>
              </UEmpty>
            </div>
            <div v-else class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead class="border-b border-default bg-elevated/50 text-xs text-muted">
                  <tr>
                    <th class="px-4 py-2.5 font-medium">{{ text('Key 别名 & 脱敏引用', 'Key Alias & Prefix') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('人员 / 绑定团队', 'User / Team') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('模型权限（团队继承 + 个人额外 = 生效并集）', 'Model Union (Inherited + Extra = Effective)') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('预算 / 限流', 'Quota / Limits') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('状态 / 同步', 'Status / Sync') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('操作', 'Actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="k in filteredKeys" :key="k.id" class="align-top hover:bg-elevated/40">
                    <td class="px-4 py-3">
                      <div class="font-semibold">{{ k.alias }}</div>
                      <div class="mt-0.5 font-mono text-xs text-muted">{{ k.keyPrefix || '—' }}</div>
                    </td>
                    <td class="px-4 py-3 text-xs">
                      <div class="font-medium">{{ k.userDisplayName }} <span class="text-muted">(@{{ k.userName }})</span></div>
                      <div class="mt-1">
                        <UBadge v-if="k.teamName" color="info" variant="soft" size="xs">{{ k.teamName }} ({{ k.teamCode }})</UBadge>
                        <UBadge v-else color="neutral" variant="outline" size="xs">{{ text('无团队', 'No team') }}</UBadge>
                      </div>
                    </td>
                    <td class="max-w-md px-4 py-3">
                      <div class="space-y-1.5">
                        <div class="flex flex-wrap items-center gap-1">
                          <span class="text-[11px] text-muted">{{ text('继承', 'Team') }}:</span>
                          <UBadge
                            v-for="m in k.inheritedModels"
                            :key="`inh-${m.id}`"
                            color="info"
                            variant="subtle"
                            size="xs"
                            class="font-mono"
                          >
                            {{ m.modelKey }}
                          </UBadge>
                          <span v-if="!k.inheritedModels.length" class="text-[11px] text-muted">—</span>
                        </div>
                        <div class="flex flex-wrap items-center gap-1">
                          <span class="text-[11px] text-muted">{{ text('额外', 'Extra') }}:</span>
                          <UBadge
                            v-for="m in k.extraModels"
                            :key="`ext-${m.id}`"
                            color="warning"
                            variant="soft"
                            size="xs"
                            class="font-mono"
                          >
                            +{{ m.modelKey }}
                          </UBadge>
                          <span v-if="!k.extraModels.length" class="text-[11px] text-muted">—</span>
                        </div>
                        <div class="flex items-center gap-1.5 pt-0.5 text-[11px]">
                          <span class="font-medium text-success">{{ text('生效并集', 'Effective') }}: {{ k.effectiveModels.length }}</span>
                          <UButton
                            size="xs"
                            color="primary"
                            variant="link"
                            class="p-0 text-[11px]"
                            :label="text('配置额外模型 & 查看并集', 'Configure Extra & Union')"
                            @click="openUnionDrawer(k)"
                          />
                        </div>
                      </div>
                    </td>
                    <td class="px-4 py-3 text-xs tabular-nums">
                      <div>{{ k.budgetUsd != null ? `$${k.budgetUsd}/${k.budgetResetDuration}` : text('预算不限', 'No cap') }}</div>
                      <div class="text-muted">
                        TPM: {{ k.tpmLimit != null ? formatTokens(k.tpmLimit) : '∞' }} · RPM: {{ k.rpmLimit != null ? k.rpmLimit : '∞' }}
                      </div>
                    </td>
                    <td class="px-4 py-3">
                      <div class="flex flex-col items-start gap-1">
                        <UBadge :color="k.revokedAt ? 'error' : k.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                          {{ k.revokedAt ? text('已吊销', 'Revoked') : k.isActive ? text('启用', 'Active') : text('禁用', 'Disabled') }}
                        </UBadge>
                        <UBadge :color="syncBadgeColor(k.syncStatus)" variant="soft" size="xs">
                          {{ k.syncStatus }}
                        </UBadge>
                      </div>
                    </td>
                    <td class="px-4 py-3 text-right">
                      <div class="inline-flex items-center gap-1">
                        <UButton
                          size="xs"
                          color="primary"
                          variant="soft"
                          icon="i-lucide-layers"
                          :title="text('并集权限与额外模型', 'Union & Extra Models')"
                          @click="openUnionDrawer(k)"
                        />
                        <UButton
                          size="xs"
                          color="neutral"
                          variant="ghost"
                          icon="i-lucide-refresh-cw"
                          :loading="actionLoadingId === k.id"
                          :title="text('手动重同步', 'Re-sync to Bifrost')"
                          @click="handleSyncKey(k)"
                        />
                        <UButton
                          size="xs"
                          color="neutral"
                          variant="ghost"
                          icon="i-lucide-pencil"
                          :disabled="!!k.revokedAt"
                          @click="openEditKey(k)"
                        />
                        <VButtonConfirm
                          :button="{ size: 'xs', color: 'warning', variant: 'ghost', icon: 'i-lucide-rotate-cw', disabled: !!k.revokedAt }"
                          :confirm-button="{ size: 'xs', color: 'warning', label: text('确认轮换', 'Rotate') }"
                          @confirm="handleRotateKey(k)"
                        />
                        <VButtonConfirm
                          :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-ban', disabled: !!k.revokedAt }"
                          :confirm-button="{ size: 'xs', color: 'error', label: text('确认吊销', 'Revoke') }"
                          @confirm="handleRevokeKey(k)"
                        />
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </UCard>
        </template>

        <!-- Users Tab -->
        <template v-else>
          <UCard :ui="{ body: 'p-0' }">
            <div v-if="!users.length && !loading" class="p-8">
              <UEmpty
                icon="i-lucide-user-round"
                :title="text('暂无人员记录', 'No users yet')"
                :description="text('先创建人员并绑定所属团队，再为其签发专属 Virtual Key', 'Add users and bind them to teams before issuing Virtual Keys')"
              >
                <template #actions>
                  <UButton color="primary" size="sm" icon="i-lucide-user-plus" :label="text('新增人员', 'Add User')" @click="openCreateUser" />
                </template>
              </UEmpty>
            </div>
            <div v-else class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead class="border-b border-default bg-elevated/50 text-xs text-muted">
                  <tr>
                    <th class="px-4 py-2.5 font-medium">{{ text('姓名 / 用户名', 'User') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('邮箱', 'Email') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('默认团队', 'Default Team') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('Key 数量', 'Keys') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('状态', 'Status') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('操作', 'Actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="u in users" :key="u.id" class="hover:bg-elevated/40">
                    <td class="px-4 py-2.5">
                      <div class="font-medium">{{ u.displayName }}</div>
                      <div class="font-mono text-xs text-muted">@{{ u.username }}</div>
                    </td>
                    <td class="px-4 py-2.5 text-xs text-muted">{{ u.email || '—' }}</td>
                    <td class="px-4 py-2.5">
                      <UBadge v-if="u.teamName" color="info" variant="soft" size="sm">{{ u.teamName }}</UBadge>
                      <span v-else class="text-xs text-muted">—</span>
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums">{{ u.keyCount }}</td>
                    <td class="px-4 py-2.5">
                      <UBadge :color="u.isActive ? 'success' : 'neutral'" variant="subtle" size="sm">
                        {{ u.isActive ? text('正常', 'Active') : text('停用', 'Disabled') }}
                      </UBadge>
                    </td>
                    <td class="px-4 py-2.5 text-right">
                      <div class="inline-flex items-center gap-1">
                        <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEditUser(u)" />
                        <VButtonConfirm
                          :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                          :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Confirm') }"
                          @confirm="handleDeleteUser(u)"
                        />
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </UCard>
        </template>
      </div>
    </VScrollArea>

    <!-- Key Union Permission & Extra Models Slideover -->
    <USlideover
      v-model:open="detailDrawerOpen"
      :title="activeKey ? `${text('Key 模型权限并集与同步状态', 'Key Model Union & Sync')}: ${activeKey.alias}` : ''"
      :ui="{ content: 'max-w-2xl' }"
    >
      <template #body>
        <div v-if="activeKey" class="space-y-4">
          <!-- Formula Banner -->
          <div class="rounded-lg border border-default bg-elevated/50 p-3 text-xs">
            <div class="font-mono font-semibold text-primary">
              EffectiveModels(Key) = Union(TeamPackages) ∪ KeyExtraModels
            </div>
            <div class="mt-1 text-muted">
              {{ text('所属团队：', 'Team: ') }}<strong>{{ activeKey.teamName || text('无团队', 'None') }}</strong>
              · {{ text('脱敏引用：', 'Prefix: ') }}<span class="font-mono">{{ activeKey.keyPrefix }}</span>
            </div>
          </div>

          <!-- 1. Inherited Team Models (Read-Only) -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-xs font-semibold">
                <div class="flex items-center gap-1.5">
                  <UIcon name="i-lucide-lock" class="size-3.5 text-info" />
                  <span>{{ text('1. 团队默认继承模型（只读，随团队模型包自动联动）', '1. Team Inherited Models (Read-only)') }}</span>
                </div>
                <UBadge color="info" variant="soft" size="xs">{{ activeKey.inheritedModels.length }}</UBadge>
              </div>
            </template>
            <div v-if="activeKey.inheritedModels.length" class="flex flex-wrap gap-1.5">
              <UBadge
                v-for="m in activeKey.inheritedModels"
                :key="m.id"
                color="info"
                variant="subtle"
                size="sm"
                class="font-mono"
              >
                {{ m.fullModelName }}
                <span v-if="m.sourcePackageCodes?.length" class="ms-1 opacity-75">[{{ m.sourcePackageCodes.join(', ') }}]</span>
              </UBadge>
            </div>
            <p v-else class="text-xs text-muted">{{ text('当前团队尚未分配模型包或未绑定团队', 'No models inherited from team packages') }}</p>
          </UCard>

          <!-- 2. Personal Extra Models (Editable) -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-xs font-semibold">
                <div class="flex items-center gap-1.5">
                  <UIcon name="i-lucide-plus-circle" class="size-3.5 text-warning" />
                  <span>{{ text('2. 个人额外追加模型 (extra_models，独立持久化，改包永不覆盖)', '2. Personal Extra Models (Independent, preserved across package edits)') }}</span>
                </div>
                <UBadge color="warning" variant="soft" size="xs">{{ extraDraftIds.length }}</UBadge>
              </div>
            </template>
            <div class="max-h-52 space-y-1 overflow-y-auto">
              <div
                v-for="m in models"
                :key="m.id"
                class="flex cursor-pointer items-center justify-between rounded px-2 py-1.5 text-xs hover:bg-elevated"
                @click="extraDraftIds = toggleId(extraDraftIds, m.id)"
              >
                <div class="flex items-center gap-2">
                  <UCheckbox :model-value="extraDraftIds.includes(m.id)" @click.stop @update:model-value="extraDraftIds = toggleId(extraDraftIds, m.id)" />
                  <span class="font-medium">{{ m.displayName }}</span>
                  <span class="font-mono text-muted">{{ m.fullModelName }}</span>
                </div>
                <div class="flex items-center gap-1">
                  <UBadge v-if="activeKey.inheritedModels.some(x => x.id === m.id)" color="info" variant="subtle" size="xs">
                    {{ text('团队已含', 'In team') }}
                  </UBadge>
                  <UBadge v-if="extraDraftIds.includes(m.id)" color="warning" variant="soft" size="xs">
                    extra
                  </UBadge>
                </div>
              </div>
            </div>
          </UCard>

          <!-- 3. Final Effective Union -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-xs font-semibold">
                <div class="flex items-center gap-1.5">
                  <UIcon name="i-lucide-check-circle-2" class="size-3.5 text-success" />
                  <span>{{ text('3. 最终生效模型并集（实际下发至 Bifrost 节点）', '3. Final Effective Model Union (Enforced by Bifrost)') }}</span>
                </div>
                <UBadge color="success" variant="soft" size="xs">{{ liveDrawerEffective.length }}</UBadge>
              </div>
            </template>
            <div v-if="liveDrawerEffective.length" class="flex flex-wrap gap-1.5">
              <UBadge
                v-for="m in liveDrawerEffective"
                :key="m.id"
                color="success"
                variant="soft"
                size="sm"
                class="font-mono"
              >
                {{ m.fullModelName }}
                <span class="ms-1 text-[10px] opacity-75">
                  ({{ m.fromTeam && m.fromExtra ? text('团队+个人', 'team+extra') : m.fromTeam ? text('团队', 'team') : text('个人', 'extra') }})
                </span>
              </UBadge>
            </div>
            <UAlert v-else color="warning" variant="soft" :title="text('生效模型为空：Bifrost 将拦截全部推理请求 (403)', 'Empty effective set: Bifrost denies all models (403)')" />
          </UCard>

          <!-- Node Bindings Status -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-xs font-semibold">
                <span>{{ text('多节点下发绑定状态', 'Gateway Node Bindings') }}</span>
                <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :label="text('立即重同步', 'Sync Now')" @click="handleSyncKey(activeKey)" />
              </div>
            </template>
            <div v-if="activeKey.nodeBindings.length" class="space-y-2 text-xs">
              <div v-for="b in activeKey.nodeBindings" :key="b.nodeId" class="rounded-md border border-default p-2.5">
                <div class="flex items-center justify-between">
                  <span class="font-medium">{{ b.nodeName }}</span>
                  <UBadge :color="syncBadgeColor(b.syncStatus)" variant="soft" size="xs">{{ b.syncStatus }}</UBadge>
                </div>
                <div class="mt-1 font-mono text-[11px] text-muted">
                  VK ID: {{ b.externalVkId || '—' }} · {{ text('最近同步', 'Synced') }}: {{ formatTime(b.lastSyncedAt) }}
                </div>
                <div v-if="b.lastError" class="mt-1 text-error">{{ b.lastError }}</div>
              </div>
            </div>
            <p v-else class="text-xs text-muted">{{ text('暂无网关节点绑定记录', 'No node bindings yet') }}</p>
          </UCard>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('关闭', 'Close')" @click="detailDrawerOpen = false" />
          <UButton
            color="primary"
            :loading="savingExtra"
            :disabled="!!activeKey?.revokedAt"
            icon="i-lucide-save"
            :label="text('保存个人额外模型并同步', 'Save Extra Models & Sync')"
            @click="saveExtraModels"
          />
        </div>
      </template>
    </USlideover>

    <!-- One-Time Plaintext Secret Reveal Modal -->
    <UModal v-model:open="secretModalOpen" :title="revealedReason === 'rotated' ? text('Key 密钥已轮换（仅展示一次）', 'Key Rotated (Shown Once)') : text('Virtual Key 签发成功（仅展示一次）', 'Virtual Key Issued (Shown Once)')">
      <template #body>
        <div class="space-y-3">
          <UAlert
            color="warning"
            variant="soft"
            icon="i-lucide-alert-triangle"
            :title="text('请立即复制并安全保存明文 Key', 'Copy and save this key now')"
            :description="text('系统数据库仅存储 SHA-256 哈希与前缀摘要，关闭此弹窗后将无法再次查看完整明文。', 'Only the SHA-256 hash and masked prefix are stored; this plaintext secret will never be shown again.')"
          />
          <div class="rounded-lg border border-default bg-elevated p-3">
            <div class="mb-1 text-xs text-muted">{{ text('Key 别名', 'Key Alias') }}: {{ revealedAlias }}</div>
            <VCopyableText :value="revealedSecret" mono always-show-icon />
          </div>
          <div class="rounded-lg border border-default bg-elevated/40 p-3 font-mono text-[11px] text-muted">
            <div class="mb-1 font-sans text-xs font-medium text-default">{{ text('快速调用示例', 'Quick Test Example') }}</div>
            <pre class="overflow-x-auto whitespace-pre-wrap">curl -X POST /v1/chat/completions \
  -H "Authorization: Bearer {{ revealedSecret }}" \
  -H "Content-Type: application/json" \
  -d '{"model":"mock-openai/model-a","messages":[{"role":"user","content":"Hello"}]}'</pre>
          </div>
        </div>
      </template>
      <template #footer>
        <UButton color="primary" :label="text('我已妥善保存', 'I have saved this key')" @click="secretModalOpen = false" />
      </template>
    </UModal>

    <!-- Create / Edit Key Modal -->
    <UModal v-model:open="keyModalOpen" :title="editingKey ? text('编辑 Virtual Key', 'Edit Virtual Key') : text('签发新 Virtual Key', 'Issue Virtual Key')">
      <template #body>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('所属人员', 'Owner User')" required>
              <USelect v-model="keyForm.userId" :disabled="!!editingKey" :items="userOptions" class="w-full" />
            </UFormField>
            <UFormField :label="text('绑定团队（自动继承团队模型包）', 'Bind Team')">
              <USelect v-model="keyForm.teamId" :items="teamOptions" class="w-full" />
            </UFormField>
          </div>

          <div v-if="selectedCreateTeam" class="rounded-md border border-default bg-elevated/50 p-2.5 text-xs">
            <div class="text-muted">{{ text('将从团队自动继承以下模型：', 'Inherited models from team:') }}</div>
            <div v-if="selectedCreateTeam.inheritedModels.length" class="mt-1 flex flex-wrap gap-1">
              <UBadge v-for="m in selectedCreateTeam.inheritedModels" :key="m.id" color="info" variant="subtle" size="xs" class="font-mono">
                {{ m.fullModelName }}
              </UBadge>
            </div>
            <span v-else class="text-muted">{{ text('该团队暂无模型包', 'Team has no packages yet') }}</span>
          </div>

          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('Key 别名', 'Key Alias')" required>
              <UInput v-model="keyForm.alias" placeholder="e.g. zhangsan-key" class="w-full" />
            </UFormField>
            <UFormField :label="text('预算周期', 'Budget Reset')">
              <USelect
                v-model="keyForm.budgetResetDuration"
                :items="[
                  { label: '每月 (1M)', value: '1M' },
                  { label: '每周 (1w)', value: '1w' },
                  { label: '每天 (1d)', value: '1d' },
                  { label: '每小时 (1h)', value: '1h' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>
          <UFormField :label="text('描述', 'Description')">
            <UInput v-model="keyForm.description" class="w-full" />
          </UFormField>
          <div class="grid grid-cols-3 gap-3">
            <UFormField :label="text('预算上限 ($)', 'Budget USD')">
              <UInput v-model="keyForm.budgetUsd" type="number" step="1" placeholder="Optional" class="w-full" />
            </UFormField>
            <UFormField :label="text('TPM 限流', 'TPM Limit')">
              <UInput v-model="keyForm.tpmLimit" type="number" placeholder="Optional" class="w-full" />
            </UFormField>
            <UFormField :label="text('RPM 限流', 'RPM Limit')">
              <UInput v-model="keyForm.rpmLimit" type="number" placeholder="Optional" class="w-full" />
            </UFormField>
          </div>

          <div v-if="!editingKey && models.length">
            <div class="mb-1 text-xs font-medium">{{ text('可选：初始个人额外追加模型 (extra_models)', 'Optional: Initial Extra Models') }}</div>
            <div class="max-h-32 space-y-1 overflow-y-auto rounded-md border border-default p-2">
              <label v-for="m in models" :key="m.id" class="flex cursor-pointer items-center gap-2 rounded px-1.5 py-1 text-xs hover:bg-elevated">
                <UCheckbox :model-value="keyForm.extraModelIds.includes(m.id)" @update:model-value="keyForm.extraModelIds = toggleId(keyForm.extraModelIds, m.id)" />
                <span class="font-mono">{{ m.fullModelName }}</span>
              </label>
            </div>
          </div>

          <USwitch v-if="editingKey" v-model="keyForm.isActive" :label="text('启用该 Key（关闭后 Bifrost 立即拒绝请求）', 'Active')" />
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="keyModalOpen = false" />
        <UButton color="primary" :loading="savingKey" :label="editingKey ? text('保存并同步', 'Save & Sync') : text('签发并同步', 'Issue & Sync')" @click="saveKey" />
      </template>
    </UModal>

    <!-- Create / Edit User Modal -->
    <UModal v-model:open="userModalOpen" :title="editingUser ? text('编辑人员', 'Edit User') : text('新增人员', 'Add User')">
      <template #body>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('用户名 (username)', 'Username')" required>
              <UInput v-model="userForm.username" :disabled="!!editingUser" placeholder="e.g. zhangsan" class="w-full" />
            </UFormField>
            <UFormField :label="text('姓名 / 昵称', 'Display Name')" required>
              <UInput v-model="userForm.displayName" placeholder="e.g. 张三" class="w-full" />
            </UFormField>
          </div>
          <UFormField :label="text('邮箱', 'Email')">
            <UInput v-model="userForm.email" type="email" placeholder="zhangsan@company.com" class="w-full" />
          </UFormField>
          <UFormField :label="text('默认所属团队', 'Default Team')">
            <USelect v-model="userForm.teamId" :items="teamOptions" class="w-full" />
          </UFormField>
          <USwitch v-model="userForm.isActive" :label="text('启用账号', 'Active')" />
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="userModalOpen = false" />
        <UButton color="primary" :loading="savingUser" :label="text('保存', 'Save')" @click="saveUser" />
      </template>
    </UModal>
  </div>
</template>
