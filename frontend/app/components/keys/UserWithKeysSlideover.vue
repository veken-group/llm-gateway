<script setup lang="ts">
import type { ModelDTO, TeamDTO, UserDTO, VirtualKeyDTO } from '~/types/api'
import { teamLeafName, teamParentPath } from '~/utils/teamTree'

const props = defineProps<{
  mode: 'create' | 'edit'
  user: UserDTO | null
  userKeys: VirtualKeyDTO[]
  allKeys: VirtualKeyDTO[]
  teams: TeamDTO[]
  models: ModelDTO[]
  defaultTeamId?: number | null
  autoIssueKey?: boolean
  initialKeyId?: number | null
}>()

const emit = defineEmits<{
  saved: []
  issued: [payload: { alias: string, plaintextKey: string, reason: 'created' | 'rotated' }]
  revealKey: [key: VirtualKeyDTO]
  syncKey: [key: VirtualKeyDTO]
  rotateKey: [key: VirtualKeyDTO]
  revokeKey: [key: VirtualKeyDTO]
}>()

const open = defineModel<boolean>('open', { required: true })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const stepUp = useStepUpAuth()
const toast = useToast()

// Internal mode can transition from 'create' -> 'edit' if user creation succeeded but key issuance failed.
const effectiveMode = ref<'create' | 'edit'>('create')
const effectiveUser = ref<UserDTO | null>(null)

const saving = ref(false)
const formError = ref('')

// Section 1: User Profile Form
const userForm = reactive({
  username: '',
  displayName: '',
  email: '',
  teamId: null as number | null,
  isActive: true
})

// Section 2: Virtual Key Sub-Form
// 'existing' = editing an existing key of this user
// 'new'      = issuing a new key (during user creation or adding a key to an existing user)
// 'none'     = user has no keys and admin opted not to issue one right now
const subFormMode = ref<'existing' | 'new' | 'none'>('new')
const selectedKeyId = ref<number | null>(null)
const modelSearch = ref('')

const keyForm = reactive({
  alias: '',
  teamId: null as number | null,
  description: '',
  budgetUsd: '',
  budgetResetDuration: '1M',
  tpmLimit: '',
  rpmLimit: '',
  extraModelIds: [] as number[],
  isActive: true
})

const lastAutoAlias = ref('')
const keyTeamManuallyEdited = ref(false)

function pureNameForAlias(displayName?: string | null, username?: string | null): string {
  const raw = (displayName || username || '').trim()
  return raw.replace(/\s*[（(][\s\S]*$/, '').trim() || raw
}

function uniqueAliasForUser(displayName?: string | null, username?: string | null): string {
  const base = pureNameForAlias(displayName, username)
  if (!base) return ''
  const existing = new Set(props.allKeys.map(k => k.alias.toLowerCase()))
  if (!existing.has(base.toLowerCase())) return base
  let idx = 2
  while (existing.has(`${base}-${idx}`.toLowerCase())) idx++
  return `${base}-${idx}`
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

function syncBadgeColor(status: string): 'success' | 'warning' | 'error' | 'neutral' {
  if (status === 'synced') return 'success'
  if (status === 'pending' || status === 'partial_failed') return 'warning'
  if (status === 'failed' || status === 'revoked') return 'error'
  return 'neutral'
}

const currentKeys = computed<VirtualKeyDTO[]>(() => {
  if (effectiveMode.value === 'create') return []
  return props.userKeys
})

const selectedExistingKey = computed<VirtualKeyDTO | null>(() => {
  if (subFormMode.value !== 'existing' || selectedKeyId.value == null) return null
  return currentKeys.value.find(k => k.id === selectedKeyId.value) ?? null
})

const isSelectedKeyRevoked = computed(() => Boolean(selectedExistingKey.value?.revokedAt))

const teamSelectOptions = computed(() => [
  { label: text('未绑定团队', 'No Team'), description: '', value: null as number | null },
  ...props.teams.map(t => ({
    label: teamLeafName(t.name),
    description: teamParentPath(t.name) ? `${teamParentPath(t.name)} · ${t.code}` : t.code,
    value: t.id
  }))
])

const selectedKeyTeam = computed<TeamDTO | null>(() =>
  keyForm.teamId != null ? (props.teams.find(t => t.id === keyForm.teamId) ?? null) : null
)

// Live inherited models from the currently selected key team (updates immediately when switching teams!)
const liveInheritedModels = computed(() => {
  if (selectedKeyTeam.value) {
    return selectedKeyTeam.value.inheritedModels || []
  }
  return []
})

const inheritedIdSet = computed(() => new Set(liveInheritedModels.value.map(m => m.id)))

const liveEffectiveModels = computed(() => {
  const extraSet = new Set(keyForm.extraModelIds)
  return props.models
    .filter(m => m.isActive && (inheritedIdSet.value.has(m.id) || extraSet.has(m.id)))
    .map(m => ({
      ...m,
      fromTeam: inheritedIdSet.value.has(m.id),
      fromExtra: extraSet.has(m.id)
    }))
})

const filteredModels = computed(() => {
  const q = modelSearch.value.trim().toLowerCase()
  if (!q) return props.models
  return props.models.filter(m =>
    m.displayName.toLowerCase().includes(q)
    || m.modelKey.toLowerCase().includes(q)
    || m.fullModelName.toLowerCase().includes(q)
    || m.providerName.toLowerCase().includes(q)
  )
})

function loadKeyIntoSubForm(k: VirtualKeyDTO) {
  selectedKeyId.value = k.id
  subFormMode.value = 'existing'
  modelSearch.value = ''
  keyTeamManuallyEdited.value = true
  Object.assign(keyForm, {
    alias: k.alias,
    teamId: k.teamId,
    description: k.description || '',
    budgetUsd: k.budgetUsd != null ? String(k.budgetUsd) : '',
    budgetResetDuration: k.budgetResetDuration || '1M',
    tpmLimit: k.tpmLimit != null ? String(k.tpmLimit) : '',
    rpmLimit: k.rpmLimit != null ? String(k.rpmLimit) : '',
    extraModelIds: k.extraModels.map(m => m.id),
    isActive: k.isActive
  })
}

function initNewKeySubForm() {
  selectedKeyId.value = null
  subFormMode.value = 'new'
  modelSearch.value = ''
  keyTeamManuallyEdited.value = false
  const autoAlias = uniqueAliasForUser(userForm.displayName, userForm.username)
  lastAutoAlias.value = autoAlias
  Object.assign(keyForm, {
    alias: autoAlias,
    teamId: userForm.teamId,
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    extraModelIds: [],
    isActive: true
  })
}

function hydrateFromProps() {
  formError.value = ''
  modelSearch.value = ''
  effectiveMode.value = props.mode
  effectiveUser.value = props.user

  if (props.mode === 'create' || !props.user) {
    Object.assign(userForm, {
      username: '',
      displayName: '',
      email: '',
      teamId: props.defaultTeamId ?? null,
      isActive: true
    })
    // When creating a user, default to issuing a Virtual Key together (1-click toggleable).
    initNewKeySubForm()
    return
  }

  // Edit mode
  Object.assign(userForm, {
    username: props.user.username,
    displayName: props.user.displayName,
    email: props.user.email || '',
    teamId: props.user.teamId,
    isActive: props.user.isActive
  })

  if (props.autoIssueKey) {
    initNewKeySubForm()
    return
  }

  const keys = props.userKeys
  if (keys.length > 0) {
    const preferred = (props.initialKeyId ? keys.find(k => k.id === props.initialKeyId) : null)
      || keys.find(k => !k.revokedAt)
      || keys[0]!
    loadKeyIntoSubForm(preferred)
  } else {
    selectedKeyId.value = null
    subFormMode.value = 'none'
  }
}

watch(open, (isOpen) => {
  if (isOpen) {
    hydrateFromProps()
  }
})

// Keep selection valid if keys list updates after sync / rotate / revoke while drawer stays open
watch(() => props.userKeys, (nextKeys) => {
  if (!open.value || subFormMode.value !== 'existing' || selectedKeyId.value == null) return
  const fresh = nextKeys.find(k => k.id === selectedKeyId.value)
  if (!fresh) {
    if (nextKeys.length > 0) {
      loadKeyIntoSubForm(nextKeys.find(k => !k.revokedAt) || nextKeys[0]!)
    } else {
      selectedKeyId.value = null
      subFormMode.value = 'none'
    }
  }
})

// Auto-sync new key alias from user displayName until manually edited
watch(() => [userForm.displayName, userForm.username] as const, ([disp, uname]) => {
  if (subFormMode.value !== 'new') return
  const nextAuto = uniqueAliasForUser(disp, uname)
  if (!keyForm.alias.trim() || keyForm.alias === lastAutoAlias.value) {
    keyForm.alias = nextAuto
  }
  lastAutoAlias.value = nextAuto
})

// Auto-sync new key bound team from user's default team until manually overridden
watch(() => userForm.teamId, (nextTeamId) => {
  if (subFormMode.value === 'new' && !keyTeamManuallyEdited.value) {
    keyForm.teamId = nextTeamId
  }
})

const issueKeySwitch = computed({
  get: () => subFormMode.value === 'new',
  set: (val: boolean) => {
    if (val) {
      initNewKeySubForm()
    } else if (currentKeys.value.length > 0) {
      const fallback = currentKeys.value.find(k => !k.revokedAt) || currentKeys.value[0]!
      loadKeyIntoSubForm(fallback)
    } else {
      selectedKeyId.value = null
      subFormMode.value = 'none'
    }
  }
})

function toggleExtraModel(modelId: number) {
  if (isSelectedKeyRevoked.value) return
  keyForm.extraModelIds = keyForm.extraModelIds.includes(modelId)
    ? keyForm.extraModelIds.filter(x => x !== modelId)
    : [...keyForm.extraModelIds, modelId]
}

function userProfileDirty(): boolean {
  const u = effectiveUser.value
  if (!u) return true
  return (
    userForm.displayName.trim() !== u.displayName
    || userForm.email.trim() !== (u.email || '')
    || userForm.teamId !== u.teamId
    || userForm.isActive !== u.isActive
  )
}

function existingKeyMetaDirty(k: VirtualKeyDTO): boolean {
  const budget = parseOptionalNumber(keyForm.budgetUsd)
  const tpm = parseOptionalNumber(keyForm.tpmLimit)
  const rpm = parseOptionalNumber(keyForm.rpmLimit)
  return (
    keyForm.alias.trim() !== k.alias
    || keyForm.description.trim() !== (k.description || '')
    || keyForm.teamId !== k.teamId
    || budget !== (k.budgetUsd ?? null)
    || (keyForm.budgetResetDuration || '1M') !== (k.budgetResetDuration || '1M')
    || tpm !== (k.tpmLimit ?? null)
    || rpm !== (k.rpmLimit ?? null)
    || keyForm.isActive !== k.isActive
  )
}

function existingKeyExtrasDirty(k: VirtualKeyDTO): boolean {
  const oldSet = new Set(k.extraModels.map(m => m.id))
  if (oldSet.size !== keyForm.extraModelIds.length) return true
  return keyForm.extraModelIds.some(id => !oldSet.has(id))
}

const submitLabel = computed(() => {
  if (effectiveMode.value === 'create') {
    return subFormMode.value === 'new'
      ? text('创建人员并签发 Key', 'Create User & Issue Key')
      : text('创建人员', 'Create User')
  }
  if (subFormMode.value === 'new') {
    return text('保存并签发新 Key', 'Save & Issue Key')
  }
  if (subFormMode.value === 'existing' && !isSelectedKeyRevoked.value) {
    return text('保存人员与 Key 配置', 'Save User & Key')
  }
  return text('保存人员信息', 'Save User')
})

async function handleSubmit() {
  formError.value = ''

  // 1. Validate User fields
  if (effectiveMode.value === 'create' && !userForm.username.trim()) {
    formError.value = text('请输入用户名 (username)', 'Username is required')
    return
  }
  if (!userForm.displayName.trim()) {
    formError.value = text('请输入人员姓名 / 昵称', 'Display name is required')
    return
  }
  const emailTrimmed = userForm.email.trim()
  if (emailTrimmed && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(emailTrimmed)) {
    formError.value = text('请输入有效的工作邮箱', 'Invalid email address')
    return
  }

  // 2. Validate Key sub-form fields when active & editable
  const willSaveKey = subFormMode.value === 'new' || (subFormMode.value === 'existing' && !isSelectedKeyRevoked.value)
  if (willSaveKey && !keyForm.alias.trim()) {
    formError.value = text('请输入 Virtual Key 别名', 'Key alias is required')
    return
  }

  saving.value = true
  try {
    let targetUser = effectiveUser.value

    // Step A: Create or Update User
    if (effectiveMode.value === 'create') {
      targetUser = await api.createUser({
        username: userForm.username.trim(),
        displayName: userForm.displayName.trim(),
        email: emailTrimmed,
        teamId: userForm.teamId,
        isActive: userForm.isActive
      })
      effectiveUser.value = targetUser
      effectiveMode.value = 'edit'
    } else if (targetUser && userProfileDirty()) {
      targetUser = await api.updateUser(targetUser.id, {
        displayName: userForm.displayName.trim(),
        email: emailTrimmed,
        teamId: userForm.teamId,
        isActive: userForm.isActive
      })
      effectiveUser.value = targetUser
    }

    if (!targetUser) {
      throw new Error(text('未找到目标人员', 'Target user missing'))
    }

    // Step B: Create or Update Virtual Key Sub-Form
    const keyCommon = {
      teamId: keyForm.teamId,
      alias: keyForm.alias.trim(),
      description: keyForm.description.trim(),
      budgetUsd: parseOptionalNumber(keyForm.budgetUsd),
      budgetResetDuration: keyForm.budgetResetDuration || '1M',
      tpmLimit: parseOptionalNumber(keyForm.tpmLimit),
      rpmLimit: parseOptionalNumber(keyForm.rpmLimit)
    }

    if (subFormMode.value === 'new') {
      try {
        const res = await api.createKey({
          userId: targetUser.id,
          ...keyCommon,
          extraModelIds: keyForm.extraModelIds
        })
        open.value = false
        emit('saved')
        emit('issued', {
          alias: res.key.alias,
          plaintextKey: res.plaintextKey,
          reason: 'created'
        })
        return
      } catch (keyErr) {
        // User has already been persisted; refresh parent list and keep slideover in edit mode so retry won't duplicate user.
        emit('saved')
        formError.value = text(
          `人员已保存，但签发 Virtual Key 失败：${extractErrorMessage(keyErr)}（可直接调整下方 Key 信息后重试）`,
          `User saved, but issuing key failed: ${extractErrorMessage(keyErr)}`
        )
        return
      }
    }

    if (subFormMode.value === 'existing' && selectedExistingKey.value && !selectedExistingKey.value.revokedAt) {
      const k = selectedExistingKey.value
      let syncNote = ''
      let hasWarning = false

      if (existingKeyMetaDirty(k)) {
        const res = await api.updateKey(k.id, {
          ...keyCommon,
          isActive: keyForm.isActive
        })
        syncNote = `${res.syncSummary.succeeded}/${res.syncSummary.total} ${text('节点成功', 'nodes synced')}`
        if (res.syncSummary.failed > 0) hasWarning = true
      }

      if (existingKeyExtrasDirty(k)) {
        const res = await api.updateKeyExtraModels(k.id, keyForm.extraModelIds)
        syncNote = text(
          `生效并集共 ${res.key.effectiveModels.length} 模型（节点 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
          `${res.key.effectiveModels.length} effective models (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
        )
        if (res.syncSummary.failed > 0) hasWarning = true
      }

      toast.add({
        title: text('人员与 Virtual Key 配置已保存', 'User & Virtual Key saved'),
        description: syncNote || undefined,
        color: hasWarning ? 'warning' : 'success'
      })
    } else {
      toast.add({
        title: text('人员信息已保存', 'User saved'),
        color: 'success'
      })
    }

    open.value = false
    emit('saved')
  } catch (err) {
    formError.value = extractErrorMessage(err, text('保存失败，请检查表单输入', 'Save failed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="effectiveMode === 'create'
      ? text('新建人员与 Virtual Key', 'New User & Virtual Key')
      : `${text('编辑人员与 Virtual Key', 'Edit User & Virtual Key')} · ${userForm.displayName || userForm.username}`"
    :description="text('人员台账与名下 Virtual Key 统一在一个抽屉内维护；新建人员时可同步签发密钥。', 'Manage user profile and bound Virtual Keys in one place; optionally issue a key immediately on creation.')"
    :ui="{ content: 'w-full max-w-2xl' }"
  >
    <template #body>
      <form id="user-with-keys-form" class="space-y-5" @submit.prevent="handleSubmit">
        <UAlert
          v-if="formError"
          color="error"
          variant="soft"
          icon="i-lucide-circle-alert"
          :title="formError"
        />

        <!-- ================================================================ -->
        <!-- Section 1: 人员基本信息 (User Profile)                             -->
        <!-- ================================================================ -->
        <section class="overflow-hidden rounded-xl border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-4 py-2.5">
            <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
              <span class="flex size-5 items-center justify-center rounded-md bg-primary/10 text-primary">
                <UIcon name="i-lucide-user-round" class="size-3.5" />
              </span>
              <span>{{ text('1. 人员基本信息', '1. User Profile') }}</span>
            </div>
            <USwitch
              v-model="userForm.isActive"
              size="xs"
              :label="text('启用账号', 'Active')"
            />
          </header>

          <div class="space-y-3.5 p-4">
            <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
              <UFormField :label="text('用户名 (username)', 'Username')" required>
                <UInput
                  v-model="userForm.username"
                  :disabled="effectiveMode === 'edit'"
                  placeholder="e.g. zhangsan"
                  class="w-full font-mono"
                />
              </UFormField>
              <UFormField :label="text('姓名 / 昵称', 'Display Name')" required>
                <UInput
                  v-model="userForm.displayName"
                  placeholder="e.g. 张三"
                  class="w-full"
                />
              </UFormField>
            </div>

            <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
              <UFormField :label="text('默认所属团队', 'Default Team')">
                <USelectMenu
                  v-model="userForm.teamId"
                  value-key="value"
                  virtualize
                  :items="teamSelectOptions"
                  :placeholder="text('搜索并选择团队...', 'Search & select team...')"
                  class="w-full"
                />
              </UFormField>
              <UFormField :label="text('工作邮箱（选填）', 'Email (optional)')">
                <UInput
                  v-model="userForm.email"
                  type="email"
                  placeholder="zhangsan@company.com"
                  class="w-full"
                />
              </UFormField>
            </div>
          </div>
        </section>

        <!-- ================================================================ -->
        <!-- Section 2: 名下 Virtual Key 子表单 (Virtual Key Sub-Form)          -->
        <!-- ================================================================ -->
        <section class="overflow-hidden rounded-xl border border-default bg-default">
          <header class="flex flex-wrap items-center justify-between gap-2 border-b border-default bg-muted/20 px-4 py-2.5">
            <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
              <span class="flex size-5 items-center justify-center rounded-md bg-success/10 text-success">
                <UIcon name="i-lucide-key-round" class="size-3.5" />
              </span>
              <span>{{ text('2. Virtual Key 子表单', '2. Virtual Key Sub-Form') }}</span>
              <UBadge
                v-if="effectiveMode === 'edit'"
                :color="currentKeys.some(k => !k.revokedAt) ? 'success' : 'neutral'"
                variant="subtle"
                size="xs"
                class="tabular-nums"
              >
                {{ currentKeys.filter(k => !k.revokedAt).length }} {{ text('生效', 'active') }}
              </UBadge>
            </div>

            <!-- Create mode OR edit user with 0 keys: toggle switch to issue key -->
            <USwitch
              v-if="effectiveMode === 'create' || currentKeys.length === 0"
              v-model="issueKeySwitch"
              size="xs"
              :label="effectiveMode === 'create'
                ? text('同时签发 Virtual Key', 'Issue Virtual Key now')
                : text('为此人员签发 Virtual Key', 'Issue Virtual Key')"
            />

            <!-- Edit mode with existing keys: toggle to add another key -->
            <div v-else class="flex items-center gap-1.5">
              <UButton
                v-if="subFormMode !== 'new'"
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-plus"
                :label="text('再签发一个 Key', 'Add Key')"
                @click="initNewKeySubForm"
              />
              <UButton
                v-else
                size="xs"
                color="neutral"
                variant="ghost"
                icon="i-lucide-arrow-left"
                :label="text('返回已有 Key', 'Back to Existing')"
                @click="issueKeySwitch = false"
              />
            </div>
          </header>

          <!-- Key Switcher Tabs (Edit mode when user has existing keys) -->
          <div
            v-if="effectiveMode === 'edit' && currentKeys.length > 0"
            class="flex flex-wrap items-center gap-1.5 border-b border-default bg-muted/10 px-4 py-2 text-xs"
          >
            <button
              v-for="k in currentKeys"
              :key="k.id"
              type="button"
              class="inline-flex cursor-pointer items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs transition-colors"
              :class="[
                subFormMode === 'existing' && selectedKeyId === k.id
                  ? 'border-primary/40 bg-primary/10 font-semibold text-primary'
                  : 'border-default bg-default text-muted hover:bg-muted/50 hover:text-highlighted',
                k.revokedAt && 'opacity-60'
              ]"
              @click="loadKeyIntoSubForm(k)"
            >
              <span :class="k.revokedAt && 'line-through'">{{ k.alias }}</span>
              <span class="font-mono text-[10px] opacity-75">{{ k.keyPrefix }}</span>
              <UBadge v-if="k.revokedAt" color="error" variant="subtle" size="xs">{{ text('已吊销', 'Revoked') }}</UBadge>
            </button>

            <span
              v-if="subFormMode === 'new'"
              class="inline-flex items-center gap-1 rounded-md border border-primary/40 bg-primary/10 px-2.5 py-1 text-xs font-semibold text-primary"
            >
              <UIcon name="i-lucide-plus" class="size-3" />
              {{ text('新签发 Key', 'New Key') }}
            </span>
          </div>

          <!-- Sub-Form Disabled State (User has no key & switch OFF) -->
          <div v-if="subFormMode === 'none'" class="flex items-center justify-between gap-3 p-4 text-xs">
            <p class="text-muted">
              {{ effectiveMode === 'create'
                ? text('仅创建人员账号，暂不签发密钥；后续可随时打开该人员补充签发。', 'Create user only without issuing a key; you can issue one anytime later.')
                : text('该人员尚未签发 Virtual Key，开启右上角开关即可直接为其签发并配置权限。', 'No Virtual Key issued yet; enable the switch above to issue one.') }}
            </p>
            <UButton
              size="xs"
              color="primary"
              variant="soft"
              icon="i-lucide-key-round"
              :label="text('签发 Key', 'Issue Key')"
              @click="initNewKeySubForm"
            />
          </div>

          <!-- Active Key Sub-Form (New Key OR Editing Existing Key) -->
          <div v-else class="space-y-4 p-4">
            <!-- Existing Key Quick Status & Lifecycle Action Bar -->
            <div
              v-if="subFormMode === 'existing' && selectedExistingKey"
              class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-default bg-muted/20 px-3 py-2 text-xs"
            >
              <div class="flex flex-wrap items-center gap-2">
                <span class="font-mono text-highlighted">{{ selectedExistingKey.keyPrefix }}</span>
                <UBadge
                  :color="selectedExistingKey.revokedAt ? 'error' : selectedExistingKey.isActive ? 'success' : 'neutral'"
                  variant="subtle"
                  size="xs"
                >
                  {{ selectedExistingKey.revokedAt ? text('已吊销', 'Revoked') : selectedExistingKey.isActive ? text('启用', 'Active') : text('禁用', 'Off') }}
                </UBadge>
                <UBadge :color="syncBadgeColor(selectedExistingKey.syncStatus)" variant="soft" size="xs">
                  {{ selectedExistingKey.syncStatus }}
                </UBadge>
              </div>

              <div v-if="!selectedExistingKey.revokedAt" class="flex flex-wrap items-center gap-1">
                <UButton
                  size="xs"
                  :color="stepUp.isUnlocked.value ? 'success' : 'neutral'"
                  variant="outline"
                  icon="i-lucide-shield-check"
                  :label="text('鉴权复制', 'Copy')"
                  @click="emit('revealKey', selectedExistingKey)"
                />
                <UButton
                  size="xs"
                  color="neutral"
                  variant="ghost"
                  icon="i-lucide-refresh-cw"
                  :title="text('立即重同步至 Bifrost', 'Re-sync')"
                  @click="emit('syncKey', selectedExistingKey)"
                />
                <UButton
                  size="xs"
                  color="warning"
                  variant="ghost"
                  icon="i-lucide-rotate-cw"
                  :label="text('轮换', 'Rotate')"
                  @click="emit('rotateKey', selectedExistingKey)"
                />
                <UButton
                  size="xs"
                  color="error"
                  variant="ghost"
                  icon="i-lucide-ban"
                  :label="text('吊销', 'Revoke')"
                  @click="emit('revokeKey', selectedExistingKey)"
                />
              </div>
            </div>

            <UAlert
              v-if="isSelectedKeyRevoked"
              color="warning"
              variant="soft"
              icon="i-lucide-ban"
              :title="text('该 Key 已被吊销，仅供只读查看；点击右上角「再签发一个 Key」可为其重新签发新密钥。', 'This key is revoked (read-only). Click Add Key above to issue a replacement.')"
            />

            <!-- Key Core Fields -->
            <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
              <UFormField :label="text('Key 别名', 'Key Alias')" required>
                <UInput
                  v-model="keyForm.alias"
                  :disabled="isSelectedKeyRevoked"
                  placeholder="e.g. 张三"
                  class="w-full font-mono"
                />
              </UFormField>
              <UFormField :label="text('绑定团队（自动继承模型包）', 'Bind Team')">
                <USelectMenu
                  v-model="keyForm.teamId"
                  value-key="value"
                  virtualize
                  :disabled="isSelectedKeyRevoked"
                  :items="teamSelectOptions"
                  :placeholder="text('搜索并选择团队...', 'Search & select team...')"
                  class="w-full"
                  @update:model-value="keyTeamManuallyEdited = true"
                />
              </UFormField>
            </div>

            <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2">
              <UFormField :label="text('用途备注', 'Description')">
                <UInput
                  v-model="keyForm.description"
                  :disabled="isSelectedKeyRevoked"
                  :placeholder="text('如 Claude Code / 本地 IDE 专用', 'e.g. Claude Code / IDE')"
                  class="w-full"
                />
              </UFormField>
              <UFormField :label="text('预算重置周期', 'Budget Reset')">
                <USelect
                  v-model="keyForm.budgetResetDuration"
                  :disabled="isSelectedKeyRevoked"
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

            <div class="grid grid-cols-3 gap-3">
              <UFormField :label="text('预算 (¥)', 'Budget (¥)')">
                <UInput
                  v-model="keyForm.budgetUsd"
                  :disabled="isSelectedKeyRevoked"
                  type="number"
                  step="1"
                  placeholder="Optional"
                  class="w-full tabular-nums"
                />
              </UFormField>
              <UFormField :label="text('TPM 限流', 'TPM Limit')">
                <UInput
                  v-model="keyForm.tpmLimit"
                  :disabled="isSelectedKeyRevoked"
                  type="number"
                  placeholder="Optional"
                  class="w-full tabular-nums"
                />
              </UFormField>
              <UFormField :label="text('RPM 限流', 'RPM Limit')">
                <UInput
                  v-model="keyForm.rpmLimit"
                  :disabled="isSelectedKeyRevoked"
                  type="number"
                  placeholder="Optional"
                  class="w-full tabular-nums"
                />
              </UFormField>
            </div>

            <div
              v-if="subFormMode === 'existing' && !isSelectedKeyRevoked"
              class="rounded-lg border border-default bg-muted/20 px-3.5 py-2.5"
            >
              <USwitch
                v-model="keyForm.isActive"
                size="sm"
                :label="text('启用该 Key（关闭后 Bifrost 立即拒绝推理）', 'Active (disabling immediately blocks inference)')"
              />
            </div>

            <!-- Inline Model Union Governance: Union(TeamPackages) ∪ KeyExtraModels -->
            <div class="space-y-3 rounded-lg border border-default bg-muted/15 p-3.5 text-xs">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="font-semibold text-highlighted">
                  {{ text('模型权限并集 = 团队继承 ∪ 个人额外', 'Model Permission Union = Team ∪ Extra') }}
                </span>
                <div class="flex items-center gap-1.5 tabular-nums">
                  <UBadge color="info" variant="subtle" size="xs">
                    {{ text('继承', 'Team') }} {{ liveInheritedModels.length }}
                  </UBadge>
                  <UBadge :color="keyForm.extraModelIds.length ? 'warning' : 'neutral'" variant="soft" size="xs">
                    +{{ keyForm.extraModelIds.length }} {{ text('额外', 'extra') }}
                  </UBadge>
                  <span class="text-dimmed">=</span>
                  <UBadge :color="liveEffectiveModels.length ? 'success' : 'error'" variant="soft" size="xs">
                    {{ liveEffectiveModels.length }} {{ text('生效', 'eff') }}
                  </UBadge>
                </div>
              </div>

              <!-- Team Inherited (Read-only) -->
              <div class="space-y-1.5">
                <div class="flex items-center justify-between text-[11px] text-muted">
                  <span>{{ text('团队默认继承（只读，随团队模型包自动更新）', 'Team Inherited (read-only)') }}</span>
                  <span v-if="selectedKeyTeam" class="font-medium text-highlighted">{{ teamLeafName(selectedKeyTeam.name) }}</span>
                </div>
                <div v-if="liveInheritedModels.length" class="flex flex-wrap gap-1">
                  <UBadge
                    v-for="m in liveInheritedModels"
                    :key="`inh-${m.id}`"
                    color="info"
                    variant="subtle"
                    size="xs"
                    class="font-mono"
                  >
                    {{ m.fullModelName }}
                  </UBadge>
                </div>
                <p v-else class="text-[11px] text-dimmed">
                  {{ text('当前绑定团队暂未分配模型包（或未绑定团队）。', 'No inherited models from team packages.') }}
                </p>
              </div>

              <!-- Personal Extra Models (Editable & Orthogonal) -->
              <div v-if="models.length" class="space-y-1.5">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-[11px] text-muted">
                    {{ text('个人额外追加模型（改包/换团永不丢失）', 'Personal Extra Models (preserved on team/pkg changes)') }}
                  </span>
                  <UInput
                    v-model="modelSearch"
                    size="xs"
                    icon="i-lucide-search"
                    :placeholder="text('过滤模型...', 'Filter...')"
                    class="w-36"
                  />
                </div>
                <div class="max-h-36 space-y-0.5 overflow-y-auto rounded-md border border-default bg-default p-1.5">
                  <div
                    v-for="m in filteredModels"
                    :key="m.id"
                    role="button"
                    tabindex="0"
                    class="flex items-center justify-between gap-2 rounded px-2 py-1 transition-colors"
                    :class="[
                      isSelectedKeyRevoked ? 'cursor-not-allowed opacity-60' : 'cursor-pointer hover:bg-muted/50',
                      !m.isActive && 'opacity-50'
                    ]"
                    @click="toggleExtraModel(m.id)"
                    @keydown.enter.prevent="toggleExtraModel(m.id)"
                  >
                    <div class="flex min-w-0 items-center gap-2">
                      <UCheckbox
                        :model-value="keyForm.extraModelIds.includes(m.id)"
                        :disabled="isSelectedKeyRevoked"
                        @click.stop
                        @update:model-value="toggleExtraModel(m.id)"
                      />
                      <span class="truncate font-mono text-highlighted">{{ m.fullModelName }}</span>
                    </div>
                    <div class="flex shrink-0 items-center gap-1">
                      <UBadge v-if="inheritedIdSet.has(m.id)" color="info" variant="subtle" size="xs">
                        {{ text('团队已含', 'In team') }}
                      </UBadge>
                      <UBadge v-if="keyForm.extraModelIds.includes(m.id)" color="warning" variant="soft" size="xs">
                        extra
                      </UBadge>
                    </div>
                  </div>
                </div>
              </div>

              <!-- Live Final Effective Preview -->
              <div v-if="liveEffectiveModels.length" class="flex flex-wrap items-center gap-1 border-t border-default/70 pt-2">
                <span class="me-1 text-[11px] font-medium text-success">{{ text('最终放行：', 'Effective:') }}</span>
                <UBadge
                  v-for="m in liveEffectiveModels"
                  :key="`eff-${m.id}`"
                  color="success"
                  variant="soft"
                  size="xs"
                  class="font-mono"
                >
                  {{ m.fullModelName }}
                </UBadge>
              </div>
              <p v-else class="border-t border-default/70 pt-2 text-[11px] text-warning">
                {{ text('当前生效并集为空：Bifrost 将按默认拒绝策略返回 HTTP 403。', 'Empty union: Bifrost will deny all models with HTTP 403.') }}
              </p>
            </div>
          </div>
        </section>
      </form>
    </template>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-2">
        <span class="text-xs text-muted">
          {{ subFormMode === 'new'
            ? text('签发后明文密钥仅展示一次，后续可经二次鉴权复制。', 'Plaintext key is shown once upon issuance.')
            : text('保存后将自动计算并集并同步至活跃 Bifrost 节点。', 'Changes sync automatically to active Bifrost nodes.') }}
        </span>
        <div class="flex shrink-0 items-center gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="open = false" />
          <UButton
            type="submit"
            form="user-with-keys-form"
            color="primary"
            :loading="saving"
            :label="submitLabel"
          />
        </div>
      </div>
    </template>
  </USlideover>
</template>
