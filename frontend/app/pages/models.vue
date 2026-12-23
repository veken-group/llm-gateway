<script setup lang="ts">
import * as z from 'zod'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { ModelDTO, ProviderDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewayModelsPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useGatewayApi()
const toast = useToast()

const providers = ref<ProviderDTO[]>([])
const models = ref<ModelDTO[]>([])
const statusTab = ref<'all' | 'active' | 'disabled'>('all')
const quickFacets = ref<Record<string, any>>(
  route.query.providerId ? { providerId: [Number(route.query.providerId)] } : {}
)
const quickSearch = ref('')
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

const detailOpen = ref(false)
const detailRow = ref<ModelDTO | null>(null)

const formOpen = ref(false)
const editingModel = ref<ModelDTO | null>(null)
const saving = ref(false)
const formState = reactive({
  providerId: 0,
  modelKey: '',
  displayName: '',
  upstreamModel: '',
  contextWindow: 128000,
  inputPricePer1m: 0,
  cachedPricePer1m: 0,
  outputPricePer1m: 0,
  isActive: true
})

const formSchema = computed(() =>
  z.object({
    providerId: z.number().min(1, text('请选择所属 Provider', 'Select a provider')),
    modelKey: z.string().trim().min(1, text('请输入模型标识', 'Model key is required')),
    displayName: z.string().trim().min(1, text('请输入显示名称', 'Display name is required'))
  })
)

async function fetchModels() {
  const [pRes, mRes] = await Promise.all([api.listProviders(), api.listModels()])
  providers.value = pRes.items || []
  models.value = mRes.items || []
}

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  const providerIds = quickFacets.value.providerId as number[] | undefined
  return models.value.filter((m) => {
    if (statusTab.value === 'active' && !m.isActive) return false
    if (statusTab.value === 'disabled' && m.isActive) return false
    if (providerIds?.length && !providerIds.includes(m.providerId)) return false
    if (!q) return true
    return (
      m.modelKey.toLowerCase().includes(q)
      || m.displayName.toLowerCase().includes(q)
      || m.fullModelName.toLowerCase().includes(q)
      || m.providerName.toLowerCase().includes(q)
    )
  })
})

const fields = [
  makeFieldMeta('displayName', 'string'),
  makeFieldMeta('modelKey', 'string'),
  makeFieldMeta('fullModelName', 'string'),
  makeFieldMeta('providerName', 'enum'),
  makeFieldMeta('upstreamModel', 'string'),
  makeFieldMeta('contextWindow', 'number'),
  makeFieldMeta('inputPricePer1m', 'number'),
  makeFieldMeta('cachedPricePer1m', 'number'),
  makeFieldMeta('outputPricePer1m', 'number'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('updatedAt', 'datetime')
]

const source = createGatewayLocalSource<ModelDTO>({
  resource: 'llm-gateway-models',
  rows: filteredRows,
  fields,
  onLoad: fetchModels,
  onDelete: async (id) => {
    await api.deleteModel(id)
    await fetchModels()
    toast.add({ title: text('模型已删除', 'Model deleted'), color: 'success' })
  }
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
  { value: 'all', label: text('全部', 'All'), count: models.value.length },
  { value: 'active', label: text('启用', 'Active'), count: models.value.filter(m => m.isActive).length },
  { value: 'disabled', label: text('停用', 'Disabled'), count: models.value.filter(m => !m.isActive).length }
])

const providerOptions = computed(() =>
  providers.value.map(p => ({ label: `${p.displayName} (${p.name})`, value: p.id }))
)

const quickFilterFacets = computed(() => [
  {
    key: 'providerId',
    label: 'Provider',
    icon: 'i-lucide-server',
    multiple: true,
    options: providerOptions.value
  }
])

const filterChoices = computed(() => ({
  providerName: providers.value.map(p => ({ label: `${p.displayName} (${p.name})`, value: p.name })),
  isActive: [
    { label: text('启用', 'Active'), value: true },
    { label: text('停用', 'Disabled'), value: false }
  ]
}))

const columns = computed<TableColumn<ModelDTO>[]>(() => [
  { accessorKey: 'displayName', header: text('模型名称 / Key', 'Model'), size: 220 },
  { accessorKey: 'fullModelName', header: text('调用全称 (provider/model)', 'Full Model Name'), size: 240 },
  { accessorKey: 'providerName', header: 'Provider', size: 150 },
  { accessorKey: 'contextWindow', header: text('上下文窗口', 'Context'), size: 120 },
  { accessorKey: 'inputPricePer1m', header: text('定价 (¥/1M In / Cache / Out)', 'Pricing (¥/1M)'), size: 200 },
  { accessorKey: 'isActive', header: text('状态', 'Status'), size: 100 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 3,
  gap: 12,
  density: 'standard',
  titleField: 'displayName',
  statusField: 'isActive',
  statusColor: ({ value }) => value ? 'success' : 'neutral',
  fields: ['fullModelName', 'providerName', 'contextWindow', 'inputPricePer1m']
}))

const detailItems = computed<DescriptionItem<ModelDTO>[]>(() => [
  { key: 'displayName', label: text('显示名称', 'Display Name') },
  { key: 'modelKey', label: text('模型标识', 'Model Key') },
  { key: 'fullModelName', label: text('调用全称', 'Full Model Name'), span: 2 },
  { key: 'providerDisplayName', label: text('所属 Provider', 'Provider') },
  { key: 'upstreamModel', label: text('上游模型 ID', 'Upstream Model') },
  { key: 'contextWindow', label: text('上下文窗口', 'Context Window'), format: v => `${Number(v || 0).toLocaleString()} tokens` },
  { key: 'isActive', label: text('状态', 'Active') },
  { key: 'inputPricePer1m', label: text('输入单价', 'Input ¥/1M'), format: v => `¥${v}` },
  { key: 'cachedPricePer1m', label: text('缓存单价', 'Cached ¥/1M'), format: v => `¥${v}` },
  { key: 'outputPricePer1m', label: text('输出单价', 'Output ¥/1M'), format: v => `¥${v}` },
  { key: 'updatedAt', label: text('更新时间', 'Updated'), format: v => formatTime(String(v || '')) }
])

function openCreate() {
  if (!providers.value.length) {
    toast.add({
      title: text('请先添加一个上游 Provider', 'Please add an upstream provider first'),
      color: 'warning'
    })
    void navigateTo('/providers')
    return
  }
  editingModel.value = null
  Object.assign(formState, {
    providerId: providers.value[0]?.id || 0,
    modelKey: '',
    displayName: '',
    upstreamModel: '',
    contextWindow: 128000,
    inputPricePer1m: 0,
    cachedPricePer1m: 0,
    outputPricePer1m: 0,
    isActive: true
  })
  formOpen.value = true
}

function openEdit(m: ModelDTO) {
  editingModel.value = m
  Object.assign(formState, {
    providerId: m.providerId,
    modelKey: m.modelKey,
    displayName: m.displayName,
    upstreamModel: m.upstreamModel,
    contextWindow: m.contextWindow,
    inputPricePer1m: m.inputPricePer1m,
    cachedPricePer1m: m.cachedPricePer1m,
    outputPricePer1m: m.outputPricePer1m,
    isActive: m.isActive
  })
  formOpen.value = true
}

function openDetail(m: ModelDTO) {
  detailRow.value = m
  detailOpen.value = true
}

async function saveModel() {
  saving.value = true
  try {
    if (editingModel.value) {
      await api.updateModel(editingModel.value.id, {
        displayName: formState.displayName.trim(),
        upstreamModel: formState.upstreamModel.trim() || formState.modelKey.trim(),
        contextWindow: Number(formState.contextWindow) || 128000,
        inputPricePer1m: Number(formState.inputPricePer1m) || 0,
        cachedPricePer1m: Number(formState.cachedPricePer1m) || 0,
        outputPricePer1m: Number(formState.outputPricePer1m) || 0,
        isActive: formState.isActive
      })
      toast.add({ title: text('模型已更新', 'Model updated'), color: 'success' })
    } else {
      await api.createModel({
        providerId: Number(formState.providerId),
        modelKey: formState.modelKey.trim(),
        displayName: formState.displayName.trim(),
        upstreamModel: formState.upstreamModel.trim() || formState.modelKey.trim(),
        contextWindow: Number(formState.contextWindow) || 128000,
        inputPricePer1m: Number(formState.inputPricePer1m) || 0,
        cachedPricePer1m: Number(formState.cachedPricePer1m) || 0,
        outputPricePer1m: Number(formState.outputPricePer1m) || 0,
        isActive: formState.isActive
      })
      toast.add({ title: text('模型已注册', 'Model created'), color: 'success' })
    }
    formOpen.value = false
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    saving.value = false
  }
}

async function toggleModelActive(m: ModelDTO) {
  try {
    await api.updateModel(m.id, { isActive: !m.isActive })
    toast.add({
      title: !m.isActive
        ? text(`模型 ${m.modelKey} 已启用`, `Enabled ${m.modelKey}`)
        : text(`模型 ${m.modelKey} 已停用并自动刷新受影响 Key`, `Disabled ${m.modelKey} & updated keys`),
      color: 'success'
    })
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

function rowMenuItems(row: ModelDTO): DropdownMenuItem[] {
  return [
    {
      label: row.isActive ? text('停用模型', 'Disable model') : text('启用模型', 'Enable model'),
      icon: row.isActive ? 'i-lucide-pause-circle' : 'i-lucide-play-circle',
      onSelect: () => {
        void toggleModelActive(row)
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
      :title="text('模型目录', 'Model Catalog')"
      settings-key="llm-gateway:models"
      :card-view="cardView"
      :search-fields="['displayName', 'modelKey', 'fullModelName', 'providerName']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :display-fn-in-delete-modal="(row: ModelDTO) => `${row.displayName} (${row.fullModelName})`"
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
          :search-placeholder="text('检索模型名 / Key / Provider...', 'Search model / key / provider...')"
        >
          <template #right>
            <UButton
              to="/providers"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-server"
              :label="text('管理 Provider', 'Providers')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #displayName-cell="{ row }">
        <div class="min-w-0" :class="!row.original.isActive && 'opacity-50'">
          <div class="truncate font-medium text-highlighted">{{ row.original.displayName }}</div>
          <div class="truncate font-mono text-xs text-muted">{{ row.original.modelKey }}</div>
        </div>
      </template>

      <template #fullModelName-cell="{ row }">
        <VCopyableText :value="row.original.fullModelName" mono />
      </template>

      <template #providerName-cell="{ row }">
        <VTableCellBadge
          :color="row.original.isActive ? 'info' : 'neutral'"
          variant="soft"
          :label="row.original.providerName"
        />
      </template>

      <template #contextWindow-cell="{ row }">
        <VTableCellText :text="formatTokens(row.original.contextWindow)" :copyable="false" class="font-mono text-xs tabular-nums" />
      </template>

      <template #inputPricePer1m-cell="{ row }">
        <div class="font-mono text-xs tabular-nums text-muted">
          <span class="text-highlighted">{{ row.original.inputPricePer1m }}</span>
          <span class="mx-1 text-dimmed">/</span>
          <span class="text-success">{{ row.original.cachedPricePer1m }}</span>
          <span class="mx-1 text-dimmed">/</span>
          <span class="text-primary">{{ row.original.outputPricePer1m }}</span>
        </div>
      </template>

      <template #isActive-cell="{ row }">
        <VTableCellBadge
          :color="row.original.isActive ? 'success' : 'neutral'"
          variant="subtle"
          :label="row.original.isActive ? text('启用', 'Active') : text('停用', 'Disabled')"
        />
      </template>

      <template #expanded="{ row }">
        <div class="grid gap-3 md:grid-cols-2">
          <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <header class="flex min-h-10 items-center gap-2 border-b border-default px-4 py-2">
              <span class="flex size-6 items-center justify-center rounded-(--ui-radius) bg-primary/10 text-primary">
                <UIcon name="i-lucide-coins" class="size-3.5" />
              </span>
              <h3 class="text-xs font-semibold text-highlighted">
                {{ text('三分项 Token 定价（¥ / 1M）', '3-Bucket Token Pricing (¥ / 1M)') }}
              </h3>
            </header>
            <dl class="grid grid-cols-3 gap-4 p-4 text-xs tabular-nums">
              <div>
                <dt class="text-muted">{{ text('新增输入', 'Input') }}</dt>
                <dd class="mt-1 font-mono text-sm font-semibold text-highlighted">¥{{ row.original.inputPricePer1m }}</dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('缓存读取', 'Cached') }}</dt>
                <dd class="mt-1 font-mono text-sm font-semibold text-success">¥{{ row.original.cachedPricePer1m }}</dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('模型输出', 'Output') }}</dt>
                <dd class="mt-1 font-mono text-sm font-semibold text-primary">¥{{ row.original.outputPricePer1m }}</dd>
              </div>
            </dl>
          </section>

          <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <header class="flex min-h-10 items-center gap-2 border-b border-default px-4 py-2">
              <span class="flex size-6 items-center justify-center rounded-(--ui-radius) bg-primary/10 text-primary">
                <UIcon name="i-lucide-terminal" class="size-3.5" />
              </span>
              <h3 class="text-xs font-semibold text-highlighted">
                {{ text('推理调用标识', 'Inference Model Identifier') }}
              </h3>
            </header>
            <div class="space-y-2 p-4 text-xs">
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted">{{ text('网关 model 参数', 'Gateway model field') }}</span>
                <VCopyableText :value="row.original.fullModelName" mono always-show-icon />
              </div>
              <div class="flex items-center justify-between gap-2">
                <span class="text-muted">{{ text('上游实际模型 ID', 'Upstream model ID') }}</span>
                <span class="font-mono text-highlighted">{{ row.original.upstreamModel }}</span>
              </div>
            </div>
          </section>
        </div>
      </template>

      <template #card="{ row }">
        <div class="space-y-2.5" :class="!row.original.isActive && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <p class="truncate text-sm font-semibold text-highlighted">{{ row.original.displayName }}</p>
            <VTableCellBadge
              :color="row.original.isActive ? 'success' : 'neutral'"
              variant="subtle"
              :label="row.original.isActive ? text('启用', 'Active') : text('停用', 'Disabled')"
            />
          </div>
          <VCopyableText :value="row.original.fullModelName" mono class="text-xs" />
          <div class="flex items-center justify-between border-t border-default pt-2 text-xs tabular-nums text-muted">
            <span>{{ formatTokens(row.original.contextWindow) }} ctx</span>
            <span class="font-mono">¥{{ row.original.inputPricePer1m }} / ¥{{ row.original.cachedPricePer1m }} / ¥{{ row.original.outputPricePer1m }}</span>
          </div>
        </div>
      </template>
    </VResourceTable>

    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? detailRow.displayName : text('模型详情', 'Model Details')"
      :description="detailRow?.fullModelName"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton
            v-if="detailRow"
            color="primary"
            icon="i-lucide-pencil"
            :label="text('编辑模型', 'Edit Model')"
            @click="() => { detailOpen = false; openEdit(detailRow!) }"
          />
        </div>
      </template>
    </VDetailDrawer>

    <USlideover
      v-model:open="formOpen"
      :title="editingModel ? text('编辑模型', 'Edit Model') : text('接入新模型', 'Register Model')"
      :description="text('停用模型后将自动从所有受影响 Virtual Key 的生效并集中剔除并同步。', 'Disabling a model automatically removes it from effective key unions and syncs.')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="model-form"
          :schema="formSchema"
          :state="formState"
          class="space-y-4"
          @submit="saveModel"
        >
          <UFormField name="providerId" :label="text('所属 Provider', 'Provider')" required>
            <USelect
              v-model="formState.providerId"
              :disabled="!!editingModel"
              :items="providerOptions"
              class="w-full"
            />
          </UFormField>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="modelKey" :label="text('模型标识 (modelKey)', 'Model Key')" required>
              <UInput
                v-model="formState.modelKey"
                :disabled="!!editingModel"
                placeholder="e.g. claude-sonnet-4-5"
                class="w-full font-mono"
              />
            </UFormField>
            <UFormField name="displayName" :label="text('显示名称', 'Display Name')" required>
              <UInput v-model="formState.displayName" placeholder="e.g. Claude Sonnet 4.5" class="w-full" />
            </UFormField>
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="upstreamModel" :label="text('上游模型 ID（默认同 modelKey）', 'Upstream Model ID')">
              <UInput v-model="formState.upstreamModel" placeholder="Optional" class="w-full font-mono" />
            </UFormField>
            <UFormField name="contextWindow" :label="text('上下文窗口 (Tokens)', 'Context Window')">
              <UInput v-model.number="formState.contextWindow" type="number" class="w-full tabular-nums" />
            </UFormField>
          </div>

          <div class="grid grid-cols-3 gap-3">
            <UFormField name="inputPricePer1m" :label="text('输入 ¥/1M', 'Input ¥/1M')">
              <UInput v-model.number="formState.inputPricePer1m" type="number" step="0.01" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="cachedPricePer1m" :label="text('缓存 ¥/1M', 'Cached ¥/1M')">
              <UInput v-model.number="formState.cachedPricePer1m" type="number" step="0.01" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="outputPricePer1m" :label="text('输出 ¥/1M', 'Output ¥/1M')">
              <UInput v-model.number="formState.outputPricePer1m" type="number" step="0.01" class="w-full tabular-nums" />
            </UFormField>
          </div>

          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch
              v-model="formState.isActive"
              :label="text('启用模型（停用将即时从生效并集移除）', 'Active (disabling immediately updates effective unions)')"
            />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="model-form" color="primary" :loading="saving" :label="text('保存', 'Save')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
