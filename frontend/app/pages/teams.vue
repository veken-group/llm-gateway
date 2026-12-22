<script setup lang="ts">
import * as z from 'zod'
import type { ModelPackageDTO, TeamDTO, TeamPackagePreviewDTO } from '~/types/api'

defineOptions({ name: 'CloseAiTeamsPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useCloseAiApi()
const toast = useToast()
const { setTabDirty } = useLayoutTabs()

const teams = ref<TeamDTO[]>([])
const allPackages = ref<ModelPackageDTO[]>([])
const loading = ref(false)
const statusFilter = ref<'all' | 'active' | 'disabled'>('all')
const mobileListOpen = ref(false)
const selectedTeamId = ref<number | undefined>(
  route.query.teamId ? Number(route.query.teamId) : undefined
)
const listRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('listRef')

// Inline Package Assignment + Live Preview
const draftPackageIds = ref<number[]>([])
const previewData = ref<TeamPackagePreviewDTO | null>(null)
const loadingPreview = ref(false)
const savingPackages = ref(false)

// Create / Edit Team Slideover
const formOpen = ref(false)
const editingTeam = ref<TeamDTO | null>(null)
const savingTeam = ref(false)
const teamForm = reactive({
  code: '',
  name: '',
  description: '',
  budgetUsd: '',
  budgetResetDuration: '1M',
  tpmLimit: '',
  rpmLimit: '',
  packageIds: [] as number[],
  isActive: true
})

const teamSchema = computed(() =>
  z.object({
    code: z.string().trim().min(1, text('请输入团队编码', 'Team code is required')),
    name: z.string().trim().min(1, text('请输入团队名称', 'Team name is required'))
  })
)

const activeTeam = computed<TeamDTO | null>(() =>
  teams.value.find(t => t.id === selectedTeamId.value) ?? teams.value[0] ?? null
)

const filteredTeams = computed(() =>
  teams.value.filter((t) => {
    if (statusFilter.value === 'active') return t.isActive
    if (statusFilter.value === 'disabled') return !t.isActive
    return true
  })
)

const fields = [
  makeFieldMeta('name', 'string'),
  makeFieldMeta('code', 'string'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('keyCount', 'number')
]

async function loadAll() {
  loading.value = true
  try {
    const [tRes, pRes] = await Promise.all([api.listTeams(), api.listPackages()])
    teams.value = tRes.items || []
    allPackages.value = pRes.items || []
    if (!selectedTeamId.value || !teams.value.some(t => t.id === selectedTeamId.value)) {
      selectedTeamId.value = teams.value[0]?.id
    }
    syncDraftFromActive()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

const teamSource = createCloseAiLocalSource<TeamDTO>({
  resource: 'closeai-teams',
  rows: filteredTeams,
  fields,
  onLoad: loadAll,
  actions: { create: false, edit: false, delete: false, export: false }
})

watch(statusFilter, () => {
  void listRef.value?.refresh()
})

function syncDraftFromActive() {
  const team = activeTeam.value
  draftPackageIds.value = team ? team.packages.map(p => p.id) : []
  previewData.value = null
}

watch(activeTeam, (next, prev) => {
  if (next?.id !== prev?.id) {
    syncDraftFromActive()
  }
})

const savedPackageIdSet = computed(() => new Set((activeTeam.value?.packages || []).map(p => p.id)))

const diffCount = computed(() => {
  const draftSet = new Set(draftPackageIds.value)
  let count = 0
  for (const id of draftSet) {
    if (!savedPackageIdSet.value.has(id)) count++
  }
  for (const id of savedPackageIdSet.value) {
    if (!draftSet.has(id)) count++
  }
  return count
})

const isPackagesDirty = computed(() => Boolean(activeTeam.value) && diffCount.value > 0)

watch(isPackagesDirty, dirty => setTabDirty(dirty, route.path))
onBeforeUnmount(() => setTabDirty(false, route.path))

// Live computed inherited model union from draftPackageIds
const draftInheritedModels = computed(() => {
  const modelMap = new Map<number, { id: number, fullModelName: string, displayName: string, sources: string[] }>()
  for (const pkg of allPackages.value) {
    if (!draftPackageIds.value.includes(pkg.id) || !pkg.isActive) continue
    for (const m of pkg.models) {
      if (!m.isActive) continue
      const existing = modelMap.get(m.id)
      if (existing) {
        existing.sources.push(pkg.code)
      } else {
        modelMap.set(m.id, {
          id: m.id,
          fullModelName: m.fullModelName,
          displayName: m.displayName,
          sources: [pkg.code]
        })
      }
    }
  }
  return [...modelMap.values()]
})

let previewToken = 0
async function refreshPreview() {
  if (!activeTeam.value || !isPackagesDirty.value) {
    previewData.value = null
    return
  }
  const current = ++previewToken
  loadingPreview.value = true
  try {
    const res = await api.previewTeamPackages(activeTeam.value.id, draftPackageIds.value)
    if (current === previewToken) previewData.value = res
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    if (current === previewToken) loadingPreview.value = false
  }
}

function toggleDraftPackage(id: number) {
  draftPackageIds.value = draftPackageIds.value.includes(id)
    ? draftPackageIds.value.filter(x => x !== id)
    : [...draftPackageIds.value, id]
  void refreshPreview()
}

async function saveTeamPackages() {
  if (!activeTeam.value) return
  savingPackages.value = true
  try {
    const res = await api.updateTeamPackages(activeTeam.value.id, draftPackageIds.value)
    toast.add({
      title: text('团队模型包已更新并自动同步成员 Key', 'Team packages updated & member keys synced'),
      description: text(
        `同步 ${res.affectedKeyCount} 个成员 Key（节点 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
        `Synced ${res.affectedKeyCount} member keys (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await listRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingPackages.value = false
  }
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

function openCreate() {
  editingTeam.value = null
  Object.assign(teamForm, {
    code: '',
    name: '',
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    packageIds: [],
    isActive: true
  })
  formOpen.value = true
}

function openEdit(t: TeamDTO) {
  editingTeam.value = t
  Object.assign(teamForm, {
    code: t.code,
    name: t.name,
    description: t.description,
    budgetUsd: t.budgetUsd != null ? String(t.budgetUsd) : '',
    budgetResetDuration: t.budgetResetDuration || '1M',
    tpmLimit: t.tpmLimit != null ? String(t.tpmLimit) : '',
    rpmLimit: t.rpmLimit != null ? String(t.rpmLimit) : '',
    packageIds: t.packages.map(p => p.id),
    isActive: t.isActive
  })
  formOpen.value = true
}

function toggleCreatePkg(id: number) {
  teamForm.packageIds = teamForm.packageIds.includes(id)
    ? teamForm.packageIds.filter(x => x !== id)
    : [...teamForm.packageIds, id]
}

async function saveTeamMeta() {
  savingTeam.value = true
  try {
    const payload = {
      name: teamForm.name.trim(),
      description: teamForm.description.trim(),
      budgetUsd: parseOptionalNumber(teamForm.budgetUsd),
      budgetResetDuration: teamForm.budgetResetDuration || '1M',
      tpmLimit: parseOptionalNumber(teamForm.tpmLimit),
      rpmLimit: parseOptionalNumber(teamForm.rpmLimit),
      isActive: teamForm.isActive
    }
    if (editingTeam.value) {
      await api.updateTeam(editingTeam.value.id, payload)
      toast.add({ title: text('团队配额与信息已更新', 'Team updated'), color: 'success' })
    } else {
      const res = await api.createTeam({
        code: teamForm.code.trim(),
        packageIds: teamForm.packageIds,
        ...payload
      })
      selectedTeamId.value = res.team.id
      toast.add({ title: text('团队已创建并同步至网关', 'Team created & synced'), color: 'success' })
    }
    formOpen.value = false
    await listRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingTeam.value = false
  }
}

async function handleDelete(t: TeamDTO) {
  try {
    await api.deleteTeam(t.id)
    toast.add({ title: text('团队已删除', 'Team deleted'), color: 'success' })
    if (selectedTeamId.value === t.id) selectedTeamId.value = undefined
    await listRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

async function refreshAll() {
  await loadAll()
  await listRef.value?.refresh(true)
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VSplitWorkspace
      v-model:mobile-list-open="mobileListOpen"
      :default-size="30"
      :min-size="24"
      :max-size="40"
      :mobile-title="text('团队列表', 'Teams')"
      :mobile-trigger-label="text('切换团队', 'Switch team')"
    >
      <template #mobile-bar>
        <div v-if="activeTeam" class="flex items-center gap-1.5 text-xs text-muted">
          <span class="font-medium text-highlighted">{{ activeTeam.name }}</span>
          <span class="font-mono text-[11px]">({{ activeTeam.code }})</span>
        </div>
      </template>

      <template #list>
        <VResourceList
          ref="listRef"
          v-model="selectedTeamId"
          :source="teamSource"
          settings-key="closeai:teams-list"
          :title="text('团队管理', 'Teams')"
          :search-fields="['name', 'code']"
          :placeholder="text('搜索团队名称或编码...', 'Search teams...')"
          surface-class="border-0 bg-muted/20 dark:bg-muted/15"
          list-class="!grid-cols-1 !gap-0 !p-0 divide-y divide-default/70"
          hide-filter
          hide-sort
          hide-pagination-when-single-page
          compact-pagination
          auto-select-first
          fill
          @select="mobileListOpen = false"
        >
          <template #title>
            <div class="flex min-w-0 items-center gap-1.5">
              <span class="truncate text-sm font-semibold text-highlighted">{{ text('团队列表', 'Teams') }}</span>
              <span class="text-[11px] font-normal text-dimmed tabular-nums">{{ teams.length }}</span>
            </div>
          </template>

          <template #toolbar-actions>
            <UButton
              size="xs"
              color="neutral"
              variant="ghost"
              square
              icon="i-lucide-refresh-cw"
              :loading="loading"
              :aria-label="text('刷新', 'Refresh')"
              @click="refreshAll"
            />
            <UButton
              size="xs"
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              :label="text('新建', 'New')"
              @click="openCreate"
            />
          </template>

          <template #subheader>
            <div class="flex shrink-0 items-center gap-1 border-b border-default bg-muted/20 px-3 py-1.5">
              <UButton
                v-for="item in [
                  { value: 'all' as const, label: text('全部', 'All'), count: teams.length },
                  { value: 'active' as const, label: text('启用', 'Active'), count: teams.filter(t => t.isActive).length },
                  { value: 'disabled' as const, label: text('停用', 'Off'), count: teams.filter(t => !t.isActive).length }
                ]"
                :key="item.value"
                size="xs"
                :color="statusFilter === item.value ? 'primary' : 'neutral'"
                :variant="statusFilter === item.value ? 'soft' : 'ghost'"
                @click="statusFilter = item.value"
              >
                <span>{{ item.label }}</span>
                <span class="ms-1 text-[11px] opacity-70 tabular-nums">{{ item.count }}</span>
              </UButton>
            </div>
          </template>

          <template #card="{ item, active, select, onKeydown }">
            <div
              role="button"
              tabindex="0"
              :aria-pressed="active"
              class="group relative flex cursor-pointer flex-col gap-1.5 border-s-2 px-3.5 py-3 transition-colors outline-none focus-visible:bg-muted/45"
              :class="[
                active
                  ? 'border-primary bg-primary/[0.055] dark:bg-primary/[0.09]'
                  : 'border-transparent hover:bg-muted/35',
                !item.isActive && 'opacity-55'
              ]"
              @click="select"
              @keydown="onKeydown"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex min-w-0 items-center gap-1.5">
                  <span class="size-1.5 shrink-0 rounded-full" :class="item.isActive ? 'bg-success' : 'bg-dimmed'" />
                  <p class="truncate text-[13px] leading-5 text-highlighted" :class="active ? 'font-semibold' : 'font-medium'">
                    {{ item.name }}
                  </p>
                </div>
                <span class="w-16 shrink-0 text-right font-mono text-[11px] text-muted tabular-nums">
                  {{ item.keyCount }} Keys
                </span>
              </div>

              <div class="flex items-center justify-between gap-2 ps-3 text-xs">
                <span class="truncate font-mono text-[11px] text-dimmed">{{ item.code }}</span>
                <span class="shrink-0 text-[11px] text-muted tabular-nums">
                  {{ item.packages.length }} {{ text('模型包', 'pkgs') }} · {{ item.memberCount }} {{ text('人', 'users') }}
                </span>
              </div>
            </div>
          </template>
        </VResourceList>
      </template>

      <template #detail>
        <div v-if="activeTeam" class="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
          <!-- 44px Action Header -->
          <header class="flex h-11 shrink-0 items-center justify-between gap-3 border-b border-default bg-default px-4 sm:px-6">
            <div class="flex min-w-0 items-center gap-2">
              <span class="truncate text-sm font-semibold text-highlighted">{{ activeTeam.name }}</span>
              <VCopyableText :value="activeTeam.code" mono always-show-icon class="text-xs text-muted" />
              <UBadge :color="activeTeam.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                {{ activeTeam.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
              </UBadge>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <UButton
                :to="`/keys?teamId=${activeTeam.id}`"
                size="xs"
                color="neutral"
                variant="ghost"
                icon="i-lucide-key-round"
                :label="text('成员 Keys', 'Member Keys')"
              />
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-pencil"
                :label="text('编辑配额', 'Edit quotas')"
                @click="openEdit(activeTeam)"
              />
              <VButtonConfirm
                :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Delete') }"
                @confirm="handleDelete(activeTeam)"
              />
            </div>
          </header>

          <!-- Main Governance Canvas -->
          <VScrollArea class="min-h-0 flex-1" viewport-class="px-5 py-6 pb-24 sm:px-8" :enable-horizontal="false">
            <div class="mx-auto max-w-4xl space-y-6">
              <p v-if="activeTeam.description" class="text-xs leading-5 text-muted">
                {{ activeTeam.description }}
              </p>

              <!-- 4-Column Hairline Quota Strip -->
              <dl class="grid grid-cols-2 divide-y divide-default overflow-hidden rounded-lg border border-default bg-muted/20 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('团队预算上限', 'Budget Cap') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.budgetUsd != null ? `$${activeTeam.budgetUsd} / ${activeTeam.budgetResetDuration}` : text('不限', 'Unlimited') }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">TPM {{ text('限流', 'Limit') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.tpmLimit != null ? formatTokens(activeTeam.tpmLimit) : '∞' }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">RPM {{ text('限流', 'Limit') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.rpmLimit != null ? activeTeam.rpmLimit.toLocaleString() : '∞' }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('成员 / Virtual Keys', 'Users / Keys') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold tabular-nums">
                    <NuxtLink :to="`/keys?teamId=${activeTeam.id}`" class="text-primary hover:underline">
                      {{ activeTeam.memberCount }} / {{ activeTeam.keyCount }}
                    </NuxtLink>
                  </dd>
                </div>
              </dl>

              <!-- Live Package Swap Impact Preview -->
              <section
                v-if="isPackagesDirty"
                class="overflow-hidden rounded-xl border border-primary/35 bg-primary/[0.035]"
              >
                <header class="flex items-center justify-between gap-2 border-b border-primary/20 px-4 py-2.5">
                  <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
                    <UIcon name="i-lucide-radar" class="size-4 text-primary" />
                    <span>{{ text('团队换包影响预览（绝不覆盖成员个人额外模型）', 'Package Swap Impact Preview (Extra Models Preserved)') }}</span>
                  </div>
                  <UIcon v-if="loadingPreview" name="i-lucide-loader-circle" class="size-3.5 animate-spin text-primary" />
                </header>
                <div v-if="previewData" class="space-y-3 p-4 text-xs">
                  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('待自动同步成员 Key', 'Member Keys to Sync') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-primary tabular-nums">
                        {{ previewData.affectedKeyCount }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('个人额外模型保留', 'Retained via Extra') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-success tabular-nums">
                        {{ previewData.keysRetainingRemovedViaExtra }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('调整后继承模型数', 'Resulting Inherited') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-highlighted tabular-nums">
                        {{ draftInheritedModels.length }}
                      </div>
                    </div>
                  </div>
                  <div v-if="previewData.addedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-success">{{ text('新增继承：', 'Added:') }}</span>
                    <UBadge v-for="m in previewData.addedModels" :key="`add-${m.id}`" color="success" variant="soft" size="xs" class="font-mono">
                      + {{ m.fullModelName }}
                    </UBadge>
                  </div>
                  <div v-if="previewData.removedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-error">{{ text('移除继承：', 'Removed:') }}</span>
                    <UBadge v-for="m in previewData.removedModels" :key="`rm-${m.id}`" color="error" variant="soft" size="xs" class="font-mono">
                      - {{ m.fullModelName }}
                    </UBadge>
                  </div>
                </div>
              </section>

              <!-- Interactive Model Package Assignment Grid -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('分配模型包', 'Assigned Model Packages') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('勾选此团队绑定的模型包，团队成员 Virtual Key 将自动获得全部所选包的模型并集。', 'Select packages bound to this team; member keys automatically inherit their union.') }}
                    </p>
                  </div>
                  <UButton to="/packages" size="xs" color="neutral" variant="ghost" trailing-icon="i-lucide-arrow-up-right" :label="text('管理模型包', 'Packages')" />
                </header>

                <div v-if="allPackages.length" class="grid gap-2.5 p-4 sm:grid-cols-2">
                  <div
                    v-for="pkg in allPackages"
                    :key="pkg.id"
                    role="button"
                    tabindex="0"
                    class="flex cursor-pointer flex-col gap-2 rounded-lg border p-3 text-xs transition-colors"
                    :class="[
                      draftPackageIds.includes(pkg.id)
                        ? 'border-primary/40 bg-primary/[0.04] text-highlighted'
                        : 'border-default/80 bg-default text-muted',
                      !pkg.isActive && 'opacity-55'
                    ]"
                    @click="toggleDraftPackage(pkg.id)"
                    @keydown.enter.prevent="toggleDraftPackage(pkg.id)"
                    @keydown.space.prevent="toggleDraftPackage(pkg.id)"
                  >
                    <div class="flex items-start justify-between gap-2">
                      <div class="flex min-w-0 items-center gap-2">
                        <UCheckbox
                          :model-value="draftPackageIds.includes(pkg.id)"
                          @click.stop
                          @update:model-value="toggleDraftPackage(pkg.id)"
                        />
                        <div class="min-w-0">
                          <span class="font-semibold text-highlighted">{{ pkg.name }}</span>
                          <span class="ms-1.5 font-mono text-[11px] text-muted">{{ pkg.code }}</span>
                        </div>
                      </div>
                      <UBadge :color="pkg.isActive ? 'primary' : 'neutral'" variant="subtle" size="xs" class="tabular-nums">
                        {{ pkg.models.length }} {{ text('模型', 'models') }}
                      </UBadge>
                    </div>
                    <div v-if="pkg.models.length" class="flex flex-wrap gap-1 ps-6">
                      <UBadge
                        v-for="m in pkg.models.slice(0, 6)"
                        :key="m.id"
                        color="neutral"
                        variant="outline"
                        size="xs"
                        class="font-mono"
                      >
                        {{ m.modelKey }}
                      </UBadge>
                      <UBadge v-if="pkg.models.length > 6" color="neutral" variant="soft" size="xs">
                        +{{ pkg.models.length - 6 }}
                      </UBadge>
                    </div>
                    <p v-else class="ps-6 text-[11px] text-dimmed">{{ text('包内暂无模型', 'No models in package') }}</p>
                  </div>
                </div>
                <div v-else class="p-8">
                  <UEmpty
                    icon="i-lucide-package"
                    :title="text('尚未创建模型包', 'No model packages created')"
                    :description="text('先在模型包治理中创建模型包，再分配给团队。', 'Create model packages first before assigning them to teams.')"
                  />
                </div>
              </section>

              <!-- Resulting Inherited Models Union -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('团队默认继承模型并集 (Union(TeamPackages))', 'Team Inherited Models Union') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('已自动去重并过滤停用模型；每位成员的最终可用模型为「团队继承 ∪ 个人额外」。', 'Deduplicated active models inherited by every member key in this team.') }}
                    </p>
                  </div>
                  <UBadge color="info" variant="soft" size="xs" class="tabular-nums">
                    {{ draftInheritedModels.length }}
                  </UBadge>
                </header>
                <div class="p-4">
                  <div v-if="draftInheritedModels.length" class="flex flex-wrap gap-1.5">
                    <UBadge
                      v-for="m in draftInheritedModels"
                      :key="m.id"
                      color="info"
                      variant="subtle"
                      size="sm"
                      class="font-mono"
                    >
                      {{ m.fullModelName }}
                      <span class="ms-1 text-[10px] opacity-70">[{{ m.sources.join(', ') }}]</span>
                    </UBadge>
                  </div>
                  <p v-else class="text-xs text-muted">
                    {{ text('当前无默认继承模型（未分配有效模型包）。', 'No inherited models (no active packages selected).') }}
                  </p>
                </div>
              </section>
            </div>
          </VScrollArea>

          <VUnsavedBar
            position="sticky"
            :dirty="isPackagesDirty"
            :saving="savingPackages"
            :change-count="diffCount"
            :message="text('团队模型包绑定已修改，保存后将重算并同步全部成员 Key', 'Team package bindings changed — save to recompute & sync member keys')"
            @discard="syncDraftFromActive"
            @save="saveTeamPackages"
          />
        </div>

        <div v-else class="flex flex-1 items-center justify-center p-8">
          <UEmpty
            icon="i-lucide-users"
            :title="text('暂无团队', 'No teams yet')"
            :description="text('创建团队并设置预算上限、TPM/RPM 限流与默认模型包。', 'Create teams with budgets, rate limits, and model packages.')"
          >
            <template #actions>
              <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新建团队', 'New Team')" @click="openCreate" />
            </template>
          </UEmpty>
        </div>
      </template>
    </VSplitWorkspace>

    <!-- Create / Edit Team Slideover -->
    <USlideover
      v-model:open="formOpen"
      :title="editingTeam ? text('编辑团队配额与信息', 'Edit Team') : text('新建团队', 'Create Team')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="team-meta-form"
          :schema="teamSchema"
          :state="teamForm"
          class="space-y-4"
          @submit="saveTeamMeta"
        >
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="code" :label="text('团队编码 (code)', 'Team Code')" required>
              <UInput v-model="teamForm.code" :disabled="!!editingTeam" placeholder="e.g. team-rd" class="w-full font-mono" />
            </UFormField>
            <UFormField name="name" :label="text('团队名称', 'Team Name')" required>
              <UInput v-model="teamForm.name" placeholder="e.g. 研发中心" class="w-full" />
            </UFormField>
          </div>
          <UFormField name="description" :label="text('描述', 'Description')">
            <UTextarea v-model="teamForm.description" :rows="2" class="w-full" />
          </UFormField>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="budgetUsd" :label="text('预算上限 (USD，留空不限)', 'Budget USD')">
              <UInput v-model="teamForm.budgetUsd" type="number" step="1" placeholder="e.g. 500" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="budgetResetDuration" :label="text('预算重置周期', 'Reset Duration')">
              <USelect
                v-model="teamForm.budgetResetDuration"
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

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="tpmLimit" :label="text('TPM 限流（留空不限）', 'TPM Limit')">
              <UInput v-model="teamForm.tpmLimit" type="number" placeholder="e.g. 2000000" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="rpmLimit" :label="text('RPM 限流（留空不限）', 'RPM Limit')">
              <UInput v-model="teamForm.rpmLimit" type="number" placeholder="e.g. 600" class="w-full tabular-nums" />
            </UFormField>
          </div>

          <div v-if="!editingTeam && allPackages.length" class="space-y-2">
            <div class="text-xs font-medium text-highlighted">{{ text('初始分配模型包', 'Initial Model Packages') }}</div>
            <div class="max-h-40 space-y-1 overflow-y-auto rounded-lg border border-default p-2">
              <label v-for="p in allPackages" :key="p.id" class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-xs hover:bg-muted/50">
                <UCheckbox :model-value="teamForm.packageIds.includes(p.id)" @update:model-value="toggleCreatePkg(p.id)" />
                <span class="font-medium text-highlighted">{{ p.name }}</span>
                <span class="font-mono text-muted">({{ p.code }} · {{ p.models.length }})</span>
              </label>
            </div>
          </div>

          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="teamForm.isActive" :label="text('启用团队', 'Active')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="team-meta-form" color="primary" :loading="savingTeam" :label="text('保存并同步', 'Save & Sync')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
