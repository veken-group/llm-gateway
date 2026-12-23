<script setup lang="ts">
import * as z from 'zod'
import type { ModelDTO, ModelPackageDTO, PackageImpactPreviewDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewayPackagesPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useGatewayApi()
const toast = useToast()
const { setTabDirty } = useLayoutTabs()

const packages = ref<ModelPackageDTO[]>([])
const allModels = ref<ModelDTO[]>([])
const loading = ref(false)
const statusFilter = ref<'all' | 'active' | 'disabled'>('all')
const mobileListOpen = ref(false)
const selectedPkgId = ref<number | undefined>(
  route.query.packageId ? Number(route.query.packageId) : undefined
)
const listRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('listRef')

// Inline Model Composer & Live Impact Preview
const modelSearch = ref('')
const draftModelIds = ref<number[]>([])
const impactPreview = ref<PackageImpactPreviewDTO | null>(null)
const loadingPreview = ref(false)
const savingModels = ref(false)

// Create / Edit Basic Info Slideover
const formOpen = ref(false)
const editingPkg = ref<ModelPackageDTO | null>(null)
const savingPkg = ref(false)
const pkgForm = reactive({
  code: '',
  name: '',
  description: '',
  modelIds: [] as number[],
  isActive: true
})

const pkgSchema = computed(() =>
  z.object({
    code: z.string().trim().min(1, text('请输入模型包编码', 'Package code is required')),
    name: z.string().trim().min(1, text('请输入模型包名称', 'Package name is required'))
  })
)

const activePkg = computed<ModelPackageDTO | null>(() =>
  packages.value.find(p => p.id === selectedPkgId.value) ?? packages.value[0] ?? null
)

const filteredPackages = computed(() =>
  packages.value.filter((p) => {
    if (statusFilter.value === 'active') return p.isActive
    if (statusFilter.value === 'disabled') return !p.isActive
    return true
  })
)

const fields = [
  makeFieldMeta('name', 'string'),
  makeFieldMeta('code', 'string'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('affectedKeyCount', 'number')
]

async function loadAll() {
  loading.value = true
  try {
    const [pRes, mRes] = await Promise.all([api.listPackages(), api.listModels()])
    packages.value = pRes.items || []
    allModels.value = mRes.items || []
    if (!selectedPkgId.value || !packages.value.some(p => p.id === selectedPkgId.value)) {
      selectedPkgId.value = packages.value[0]?.id
    }
    syncDraftFromActive()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

const packageSource = createGatewayLocalSource<ModelPackageDTO>({
  resource: 'llm-gateway-packages',
  rows: filteredPackages,
  fields,
  onLoad: loadAll,
  actions: { create: false, edit: false, delete: false, export: false }
})

watch(statusFilter, () => {
  void listRef.value?.refresh()
})

function syncDraftFromActive() {
  const pkg = activePkg.value
  draftModelIds.value = pkg ? pkg.models.map(m => m.id) : []
  impactPreview.value = null
}

watch(activePkg, (next, prev) => {
  if (next?.id !== prev?.id) {
    syncDraftFromActive()
  }
})

const savedModelIdSet = computed(() => new Set((activePkg.value?.models || []).map(m => m.id)))

const diffCounts = computed(() => {
  const draftSet = new Set(draftModelIds.value)
  let added = 0
  let removed = 0
  for (const id of draftSet) {
    if (!savedModelIdSet.value.has(id)) added++
  }
  for (const id of savedModelIdSet.value) {
    if (!draftSet.has(id)) removed++
  }
  return { added, removed, total: added + removed }
})

const isModelsDirty = computed(() => Boolean(activePkg.value) && diffCounts.value.total > 0)

watch(isModelsDirty, (dirty) => {
  setTabDirty(dirty, route.path)
})

onBeforeUnmount(() => {
  setTabDirty(false, route.path)
})

const filteredModelsForPicker = computed(() => {
  const q = modelSearch.value.trim().toLowerCase()
  if (!q) return allModels.value
  return allModels.value.filter(m =>
    m.displayName.toLowerCase().includes(q)
    || m.modelKey.toLowerCase().includes(q)
    || m.fullModelName.toLowerCase().includes(q)
    || m.providerName.toLowerCase().includes(q)
  )
})

let previewToken = 0
async function refreshImpactPreview() {
  if (!activePkg.value || !isModelsDirty.value) {
    impactPreview.value = null
    return
  }
  const currentToken = ++previewToken
  loadingPreview.value = true
  try {
    const res = await api.previewPackageImpact(activePkg.value.id, draftModelIds.value)
    if (currentToken === previewToken) {
      impactPreview.value = res
    }
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    if (currentToken === previewToken) {
      loadingPreview.value = false
    }
  }
}

function toggleDraftModel(id: number) {
  draftModelIds.value = draftModelIds.value.includes(id)
    ? draftModelIds.value.filter(x => x !== id)
    : [...draftModelIds.value, id]
  void refreshImpactPreview()
}

function selectAllVisibleModels() {
  const next = new Set(draftModelIds.value)
  for (const m of filteredModelsForPicker.value) {
    if (m.isActive) next.add(m.id)
  }
  draftModelIds.value = [...next]
  void refreshImpactPreview()
}

function clearDraftModels() {
  draftModelIds.value = []
  void refreshImpactPreview()
}

async function savePackageModels() {
  if (!activePkg.value) return
  savingModels.value = true
  try {
    const res = await api.updatePackageModels(activePkg.value.id, draftModelIds.value)
    toast.add({
      title: text('模型包已更新并自动同步至 Bifrost', 'Package models updated & synced'),
      description: text(
        `影响 ${res.affectedTeamCount} 个团队 / ${res.affectedKeyCount} 个 Key（节点 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
        `Affected ${res.affectedTeamCount} teams / ${res.affectedKeyCount} keys (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await listRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingModels.value = false
  }
}

function openCreate() {
  editingPkg.value = null
  Object.assign(pkgForm, {
    code: '',
    name: '',
    description: '',
    modelIds: [],
    isActive: true
  })
  formOpen.value = true
}

function openEdit(pkg: ModelPackageDTO) {
  editingPkg.value = pkg
  Object.assign(pkgForm, {
    code: pkg.code,
    name: pkg.name,
    description: pkg.description,
    modelIds: pkg.models.map(m => m.id),
    isActive: pkg.isActive
  })
  formOpen.value = true
}

function toggleCreateModel(id: number) {
  pkgForm.modelIds = pkgForm.modelIds.includes(id)
    ? pkgForm.modelIds.filter(x => x !== id)
    : [...pkgForm.modelIds, id]
}

async function savePkgMeta() {
  savingPkg.value = true
  try {
    if (editingPkg.value) {
      const res = await api.updatePackage(editingPkg.value.id, {
        name: pkgForm.name.trim(),
        description: pkgForm.description.trim(),
        isActive: pkgForm.isActive
      })
      toast.add({
        title: text('模型包信息已更新', 'Package updated'),
        description: text(`受影响 Key：${res.affectedKeyCount}`, `Affected keys: ${res.affectedKeyCount}`),
        color: 'success'
      })
    } else {
      const created = await api.createPackage({
        code: pkgForm.code.trim(),
        name: pkgForm.name.trim(),
        description: pkgForm.description.trim(),
        modelIds: pkgForm.modelIds,
        isActive: pkgForm.isActive
      })
      selectedPkgId.value = created.id
      toast.add({ title: text('模型包已创建', 'Package created'), color: 'success' })
    }
    formOpen.value = false
    await listRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingPkg.value = false
  }
}

async function handleDelete(pkg: ModelPackageDTO) {
  try {
    await api.deletePackage(pkg.id)
    toast.add({ title: text('模型包已删除', 'Package deleted'), color: 'success' })
    if (selectedPkgId.value === pkg.id) selectedPkgId.value = undefined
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
      :mobile-title="text('模型包列表', 'Model Packages')"
      :mobile-trigger-label="text('切换模型包', 'Switch package')"
    >
      <template #mobile-bar>
        <div v-if="activePkg" class="flex items-center gap-1.5 text-xs text-muted">
          <span class="font-medium text-highlighted">{{ activePkg.name }}</span>
          <span class="font-mono text-[11px]">({{ activePkg.code }})</span>
        </div>
      </template>

      <template #list>
        <VResourceList
          ref="listRef"
          v-model="selectedPkgId"
          :source="packageSource"
          settings-key="llm-gateway:packages-list"
          :title="text('模型包治理', 'Model Packages')"
          :search-fields="['name', 'code']"
          :placeholder="text('搜索模型包名称或编码...', 'Search packages...')"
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
              <span class="truncate text-sm font-semibold text-highlighted">{{ text('模型包', 'Packages') }}</span>
              <span class="text-[11px] font-normal text-dimmed tabular-nums">{{ packages.length }}</span>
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
                  { value: 'all' as const, label: text('全部', 'All'), count: packages.length },
                  { value: 'active' as const, label: text('启用', 'Active'), count: packages.filter(p => p.isActive).length },
                  { value: 'disabled' as const, label: text('停用', 'Off'), count: packages.filter(p => !p.isActive).length }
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
                  <span
                    class="size-1.5 shrink-0 rounded-full"
                    :class="item.isActive ? 'bg-success' : 'bg-dimmed'"
                  />
                  <p class="truncate text-[13px] leading-5 text-highlighted" :class="active ? 'font-semibold' : 'font-medium'">
                    {{ item.name }}
                  </p>
                </div>
                <span class="w-16 shrink-0 text-right font-mono text-[11px] text-muted tabular-nums">
                  {{ item.models.length }} {{ text('模型', 'mdl') }}
                </span>
              </div>

              <div class="flex items-center justify-between gap-2 ps-3 text-xs">
                <span class="truncate font-mono text-[11px] text-dimmed">{{ item.code }}</span>
                <span class="shrink-0 text-[11px] text-muted tabular-nums">
                  {{ item.assignedTeams.length }} {{ text('团队', 'teams') }} · {{ item.affectedKeyCount }} Keys
                </span>
              </div>
            </div>
          </template>
        </VResourceList>
      </template>

      <template #detail>
        <div v-if="activePkg" class="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
          <!-- 44px Action Header -->
          <header class="flex h-11 shrink-0 items-center justify-between gap-3 border-b border-default bg-default px-4 sm:px-6">
            <div class="flex min-w-0 items-center gap-2">
              <span class="truncate text-sm font-semibold text-highlighted">{{ activePkg.name }}</span>
              <VCopyableText :value="activePkg.code" mono always-show-icon class="text-xs text-muted" />
              <UBadge
                :color="activePkg.isActive ? 'success' : 'neutral'"
                variant="subtle"
                size="xs"
              >
                {{ activePkg.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
              </UBadge>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-pencil"
                :label="text('编辑信息', 'Edit info')"
                @click="openEdit(activePkg)"
              />
              <VButtonConfirm
                :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Delete') }"
                @confirm="handleDelete(activePkg)"
              />
            </div>
          </header>

          <!-- Main Governance Canvas -->
          <VScrollArea class="min-h-0 flex-1" viewport-class="px-5 py-6 pb-24 sm:px-8" :enable-horizontal="false">
            <div class="mx-auto max-w-4xl space-y-6">
              <p v-if="activePkg.description" class="text-xs leading-5 text-muted">
                {{ activePkg.description }}
              </p>

              <!-- 4-Column Hairline Metadata Strip -->
              <dl class="grid grid-cols-2 divide-y divide-default overflow-hidden rounded-lg border border-default bg-muted/20 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('包内模型数', 'Included Models') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ draftModelIds.length }}
                    <span v-if="isModelsDirty" class="ms-1 text-xs font-normal text-warning">
                      ({{ text('原', 'was') }} {{ activePkg.models.length }})
                    </span>
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('绑定团队数', 'Assigned Teams') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activePkg.assignedTeams.length }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('自动联动 Keys', 'Linked Keys') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-primary tabular-nums">
                    {{ activePkg.affectedKeyCount }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('并集不变量', 'Union Invariant') }}</dt>
                  <dd class="mt-1 flex items-center gap-1.5 text-xs font-medium text-success">
                    <UIcon name="i-lucide-shield-check" class="size-3.5 shrink-0" />
                    <span class="truncate">{{ text('保护个人额外模型', 'Extra models safe') }}</span>
                  </dd>
                </div>
              </dl>

              <!-- Live Impact Preview Banner (auto-activates when selection changes!) -->
              <section
                v-if="isModelsDirty"
                class="overflow-hidden rounded-xl border border-primary/35 bg-primary/[0.035]"
              >
                <header class="flex items-center justify-between gap-2 border-b border-primary/20 px-4 py-2.5">
                  <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
                    <UIcon name="i-lucide-radar" class="size-4 text-primary" />
                    <span>{{ text('实时变更影响预览（保存前评估）', 'Live Change Impact Preview') }}</span>
                  </div>
                  <UIcon v-if="loadingPreview" name="i-lucide-loader-circle" class="size-3.5 animate-spin text-primary" />
                </header>
                <div v-if="impactPreview" class="space-y-3 p-4 text-xs">
                  <div class="grid grid-cols-3 gap-3">
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('受影响团队', 'Affected Teams') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-highlighted tabular-nums">
                        {{ impactPreview.affectedTeams.length }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('将重算同步的 Key', 'Keys to Re-Sync') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-primary tabular-nums">
                        {{ impactPreview.affectedKeyCount }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('个人额外模型保留', 'Retained via Extra') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-success tabular-nums">
                        {{ impactPreview.keysRetainingRemovedViaExtra }}
                      </div>
                    </div>
                  </div>

                  <div v-if="impactPreview.addedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-success">{{ text('新增：', 'Added:') }}</span>
                    <UBadge
                      v-for="m in impactPreview.addedModels"
                      :key="`add-${m.id}`"
                      color="success"
                      variant="soft"
                      size="xs"
                      class="font-mono"
                    >
                      + {{ m.fullModelName }}
                    </UBadge>
                  </div>

                  <div v-if="impactPreview.removedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-error">{{ text('移除：', 'Removed:') }}</span>
                    <UBadge
                      v-for="m in impactPreview.removedModels"
                      :key="`rm-${m.id}`"
                      color="error"
                      variant="soft"
                      size="xs"
                      class="font-mono"
                    >
                      - {{ m.fullModelName }}
                    </UBadge>
                  </div>
                </div>
              </section>

              <!-- Interactive Model Selection Section -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex flex-wrap items-center justify-between gap-2 border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('包内模型编排', 'Included Models') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('勾选或取消模型即可实时预览对团队成员 Key 的影响，确认后通过底部栏保存并自动同步。', 'Toggle models to preview live blast radius, then save via the bottom bar.') }}
                    </p>
                  </div>
                  <div class="flex items-center gap-1.5">
                    <UInput
                      v-model="modelSearch"
                      size="xs"
                      icon="i-lucide-search"
                      :placeholder="text('筛选模型...', 'Filter models...')"
                      class="w-44"
                    >
                      <template v-if="modelSearch" #trailing>
                        <UButton size="xs" color="neutral" variant="ghost" square icon="i-lucide-x" @click="modelSearch = ''" />
                      </template>
                    </UInput>
                    <UButton size="xs" color="neutral" variant="ghost" :label="text('全选启用', 'Select active')" @click="selectAllVisibleModels" />
                    <UButton size="xs" color="neutral" variant="ghost" :label="text('清空', 'Clear')" @click="clearDraftModels" />
                  </div>
                </header>

                <div v-if="filteredModelsForPicker.length" class="grid gap-2 p-4 sm:grid-cols-2">
                  <div
                    v-for="m in filteredModelsForPicker"
                    :key="m.id"
                    role="button"
                    tabindex="0"
                    class="flex cursor-pointer items-center justify-between gap-2.5 rounded-lg border px-3 py-2.5 text-xs transition-colors"
                    :class="[
                      draftModelIds.includes(m.id)
                        ? 'border-primary/40 bg-primary/[0.04] text-highlighted'
                        : 'border-default/80 bg-default text-muted',
                      !m.isActive && 'opacity-50'
                    ]"
                    @click="toggleDraftModel(m.id)"
                    @keydown.enter.prevent="toggleDraftModel(m.id)"
                    @keydown.space.prevent="toggleDraftModel(m.id)"
                  >
                    <div class="flex min-w-0 items-center gap-2.5">
                      <UCheckbox
                        :model-value="draftModelIds.includes(m.id)"
                        @click.stop
                        @update:model-value="toggleDraftModel(m.id)"
                      />
                      <div class="min-w-0">
                        <div class="truncate font-medium text-highlighted">{{ m.displayName }}</div>
                        <div class="truncate font-mono text-[11px] text-muted">{{ m.fullModelName }}</div>
                      </div>
                    </div>
                    <div class="flex shrink-0 items-center gap-1">
                      <UBadge
                        v-if="!savedModelIdSet.has(m.id) && draftModelIds.includes(m.id)"
                        color="success"
                        variant="soft"
                        size="xs"
                      >
                        +
                      </UBadge>
                      <UBadge
                        v-else-if="savedModelIdSet.has(m.id) && !draftModelIds.includes(m.id)"
                        color="error"
                        variant="soft"
                        size="xs"
                      >
                        -
                      </UBadge>
                      <UBadge :color="m.isActive ? 'neutral' : 'warning'" variant="subtle" size="xs">
                        {{ m.isActive ? m.providerName : text('已停用', 'Off') }}
                      </UBadge>
                    </div>
                  </div>
                </div>
                <div v-else class="p-8">
                  <UEmpty
                    icon="i-lucide-boxes"
                    :title="text('暂无可选模型', 'No models available')"
                    :description="text('请先前往模型目录登记上游模型。', 'Register models in Model Catalog first.')"
                  />
                </div>
              </section>

              <!-- Assigned Teams Section -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('已绑定此模型包的团队', 'Assigned Teams') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('这些团队的成员 Key 将自动继承本包内的所有启用模型。', 'Member keys in these teams inherit all active models in this package.') }}
                    </p>
                  </div>
                  <UButton to="/teams" size="xs" color="neutral" variant="ghost" trailing-icon="i-lucide-arrow-up-right" :label="text('去团队管理分配', 'Assign in Teams')" />
                </header>

                <div v-if="activePkg.assignedTeams.length" class="divide-y divide-default">
                  <NuxtLink
                    v-for="t in activePkg.assignedTeams"
                    :key="t.id"
                    :to="`/teams?teamId=${t.id}`"
                    class="flex items-center justify-between gap-3 px-4 py-3 text-xs hover:bg-muted/40"
                  >
                    <div class="flex min-w-0 items-center gap-2" :title="t.name">
                      <span class="truncate font-medium text-highlighted">{{ teamLeafName(t.name) }}</span>
                      <span class="shrink-0 font-mono text-muted">{{ t.code }}</span>
                    </div>
                    <div class="flex shrink-0 items-center gap-2 text-muted tabular-nums">
                      <span>{{ t.keyCount }} Keys</span>
                      <UIcon name="i-lucide-chevron-right" class="size-3.5 text-dimmed" />
                    </div>
                  </NuxtLink>
                </div>
                <p v-else class="px-4 py-6 text-center text-xs text-muted">
                  {{ text('暂未分配给任何团队。', 'Not assigned to any team yet.') }}
                </p>
              </section>
            </div>
          </VScrollArea>

          <VUnsavedBar
            position="sticky"
            :dirty="isModelsDirty"
            :saving="savingModels"
            :change-count="diffCounts.total"
            :message="text('模型包成员已变更，保存后将自动重算并同步受影响 Key', 'Package models modified — save to recompute & sync affected keys')"
            @discard="syncDraftFromActive"
            @save="savePackageModels"
          />
        </div>

        <div v-else class="flex flex-1 items-center justify-center p-8">
          <UEmpty
            icon="i-lucide-package"
            :title="text('暂无模型包', 'No model packages yet')"
            :description="text('创建可复用的模型包（如 pkg-rd），再分配给多个研发团队统一治理。', 'Bundle models into reusable packages and assign them across teams.')"
          >
            <template #actions>
              <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新建模型包', 'New Package')" @click="openCreate" />
            </template>
          </UEmpty>
        </div>
      </template>
    </VSplitWorkspace>

    <!-- Create / Edit Basic Info Slideover -->
    <USlideover
      v-model:open="formOpen"
      :title="editingPkg ? text('编辑模型包信息', 'Edit Package Info') : text('新建模型包', 'New Model Package')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="pkg-meta-form"
          :schema="pkgSchema"
          :state="pkgForm"
          class="space-y-4"
          @submit="savePkgMeta"
        >
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="code" :label="text('模型包编码 (code)', 'Code')" required>
              <UInput v-model="pkgForm.code" :disabled="!!editingPkg" placeholder="e.g. pkg-rd" class="w-full font-mono" />
            </UFormField>
            <UFormField name="name" :label="text('模型包名称', 'Name')" required>
              <UInput v-model="pkgForm.name" placeholder="e.g. 研发基础模型包" class="w-full" />
            </UFormField>
          </div>
          <UFormField name="description" :label="text('说明描述', 'Description')">
            <UTextarea v-model="pkgForm.description" :rows="2" class="w-full" />
          </UFormField>

          <div v-if="!editingPkg && allModels.length" class="space-y-2">
            <div class="flex items-center justify-between text-xs font-medium text-highlighted">
              <span>{{ text('初始包含模型', 'Initial Models') }}</span>
              <span class="text-muted tabular-nums">{{ pkgForm.modelIds.length }} {{ text('已选', 'selected') }}</span>
            </div>
            <div class="max-h-56 space-y-1 overflow-y-auto rounded-lg border border-default p-2">
              <label
                v-for="m in allModels"
                :key="m.id"
                class="flex cursor-pointer items-center justify-between rounded-md px-2 py-1.5 text-xs hover:bg-muted/50"
              >
                <div class="flex min-w-0 items-center gap-2">
                  <UCheckbox :model-value="pkgForm.modelIds.includes(m.id)" @update:model-value="toggleCreateModel(m.id)" />
                  <span class="truncate font-medium text-highlighted">{{ m.displayName }}</span>
                  <span class="truncate font-mono text-muted">{{ m.fullModelName }}</span>
                </div>
                <UBadge :color="m.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                  {{ m.isActive ? text('启用', 'Active') : text('停用', 'Off') }}
                </UBadge>
              </label>
            </div>
          </div>

          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="pkgForm.isActive" :label="text('启用模型包', 'Active')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="pkg-meta-form" color="primary" :loading="savingPkg" :label="text('保存', 'Save')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
