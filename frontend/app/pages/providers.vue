<script setup lang="ts">
import * as z from 'zod'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { ModelDTO, ProviderDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewayProvidersPage' })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const providers = ref<ProviderDTO[]>([])
const models = ref<ModelDTO[]>([])
const statusTab = ref<'all' | 'active' | 'disabled'>('all')
const quickFacets = ref<Record<string, any>>({})
const quickSearch = ref('')
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

const syncingId = ref<number | null>(null)
const detailOpen = ref(false)
const detailRow = ref<ProviderDTO | null>(null)

// Create / Edit Slideover
const formOpen = ref(false)
const editingProvider = ref<ProviderDTO | null>(null)
const saving = ref(false)
const formState = reactive({
  name: '',
  displayName: '',
  providerType: 'custom' as 'openai' | 'anthropic' | 'custom',
  baseProviderType: 'openai',
  baseUrl: '',
  apiKey: '',
  allowPrivateNetwork: false,
  isActive: true
})

const formSchema = computed(() =>
  z.object({
    name: z.string().trim().min(1, text('请输入 Provider 标识', 'Provider key is required')),
    displayName: z.string().trim().min(1, text('请输入显示名称', 'Display name is required')),
    apiKey: editingProvider.value
      ? z.string().optional()
      : z.string().trim().min(1, text('新增 Provider 必须填写 API Key', 'API key is required'))
  })
)

async function fetchProviders() {
  const [pRes, mRes] = await Promise.all([api.listProviders(), api.listModels()])
  providers.value = pRes.items || []
  models.value = mRes.items || []
}

const modelCountByProvider = computed(() => {
  const map = new Map<number, ModelDTO[]>()
  for (const m of models.value) {
    const arr = map.get(m.providerId) ?? []
    arr.push(m)
    map.set(m.providerId, arr)
  }
  return map
})

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  const typeFilter = quickFacets.value.providerType as string[] | undefined
  return providers.value.filter((p) => {
    if (statusTab.value === 'active' && !p.isActive) return false
    if (statusTab.value === 'disabled' && p.isActive) return false
    if (typeFilter?.length && !typeFilter.includes(p.providerType)) return false
    if (!q) return true
    return (
      p.name.toLowerCase().includes(q)
      || p.displayName.toLowerCase().includes(q)
      || p.baseUrl.toLowerCase().includes(q)
      || p.baseProviderType.toLowerCase().includes(q)
    )
  })
})

const fields = [
  makeFieldMeta('name', 'string'),
  makeFieldMeta('displayName', 'string'),
  makeFieldMeta('providerType', 'enum'),
  makeFieldMeta('baseProviderType', 'enum'),
  makeFieldMeta('baseUrl', 'string'),
  makeFieldMeta('apiKeyMasked', 'string'),
  makeFieldMeta('allowPrivateNetwork', 'boolean'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('updatedAt', 'datetime')
]

const source = createGatewayLocalSource<ProviderDTO>({
  resource: 'llm-gateway-providers',
  rows: filteredRows,
  fields,
  onLoad: fetchProviders,
  onDelete: async (id) => {
    await api.deleteProvider(id)
    await fetchProviders()
    toast.add({ title: text('Provider 已删除', 'Provider deleted'), color: 'success' })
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
  { value: 'all', label: text('全部', 'All'), count: providers.value.length },
  { value: 'active', label: text('启用', 'Active'), count: providers.value.filter(p => p.isActive).length },
  { value: 'disabled', label: text('停用', 'Disabled'), count: providers.value.filter(p => !p.isActive).length }
])

const quickFilterFacets = computed(() => [
  {
    key: 'providerType',
    label: text('协议类型', 'Protocol'),
    icon: 'i-lucide-plug',
    multiple: true,
    options: [
      { label: 'Custom', value: 'custom' },
      { label: 'OpenAI', value: 'openai' },
      { label: 'Anthropic', value: 'anthropic' }
    ]
  }
])

const filterChoices = computed(() => ({
  providerType: [
    { label: 'Custom', value: 'custom' },
    { label: 'OpenAI', value: 'openai' },
    { label: 'Anthropic', value: 'anthropic' }
  ],
  baseProviderType: [
    { label: 'openai', value: 'openai' },
    { label: 'anthropic', value: 'anthropic' },
    { label: 'cohere', value: 'cohere' }
  ],
  isActive: [
    { label: text('启用', 'Active'), value: true },
    { label: text('停用', 'Disabled'), value: false }
  ]
}))

const columns = computed<TableColumn<ProviderDTO>[]>(() => [
  { accessorKey: 'displayName', header: text('Provider 名称', 'Provider'), size: 220 },
  { accessorKey: 'providerType', header: text('协议类型', 'Protocol'), size: 180 },
  { accessorKey: 'baseUrl', header: 'Base URL', size: 260 },
  { accessorKey: 'apiKeyMasked', header: text('上游凭证（脱敏）', 'API Key'), size: 170 },
  { accessorKey: 'isActive', header: text('状态', 'Status'), size: 110 },
  { accessorKey: 'updatedAt', header: text('更新时间', 'Updated'), size: 170 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 2,
  gap: 12,
  density: 'standard',
  titleField: 'displayName',
  statusField: 'isActive',
  statusColor: ({ value }) => value ? 'success' : 'neutral',
  fields: ['name', 'providerType', 'baseUrl', 'apiKeyMasked']
}))

const detailItems = computed<DescriptionItem<ProviderDTO>[]>(() => [
  { key: 'name', label: text('Provider 标识', 'Provider Key') },
  { key: 'displayName', label: text('显示名称', 'Display Name') },
  { key: 'providerType', label: text('协议类型', 'Provider Type') },
  { key: 'baseProviderType', label: text('基础协议', 'Base Protocol') },
  { key: 'baseUrl', label: 'Base URL', span: 2, format: v => String(v || text('官方默认地址', 'Default upstream')) },
  { key: 'apiKeyMasked', label: text('脱敏凭证', 'Masked Key') },
  { key: 'allowPrivateNetwork', label: text('允许私网地址', 'Allow Private Network') },
  { key: 'isActive', label: text('启用状态', 'Active') },
  { key: 'updatedAt', label: text('更新时间', 'Updated'), format: v => formatTime(String(v || '')) }
])

function openCreate() {
  editingProvider.value = null
  Object.assign(formState, {
    name: '',
    displayName: '',
    providerType: 'custom',
    baseProviderType: 'openai',
    baseUrl: '',
    apiKey: '',
    allowPrivateNetwork: false,
    isActive: true
  })
  formOpen.value = true
}

function openEdit(p: ProviderDTO) {
  editingProvider.value = p
  Object.assign(formState, {
    name: p.name,
    displayName: p.displayName,
    providerType: p.providerType,
    baseProviderType: p.baseProviderType || 'openai',
    baseUrl: p.baseUrl,
    apiKey: '',
    allowPrivateNetwork: p.allowPrivateNetwork,
    isActive: p.isActive
  })
  formOpen.value = true
}

function openDetail(p: ProviderDTO) {
  detailRow.value = p
  detailOpen.value = true
}

async function saveProvider() {
  saving.value = true
  try {
    if (editingProvider.value) {
      const payload: Parameters<typeof api.updateProvider>[1] = {
        displayName: formState.displayName.trim(),
        providerType: formState.providerType,
        baseProviderType: formState.baseProviderType,
        baseUrl: formState.baseUrl.trim(),
        allowPrivateNetwork: formState.allowPrivateNetwork,
        isActive: formState.isActive
      }
      if (formState.apiKey.trim()) payload.apiKey = formState.apiKey.trim()
      const res = await api.updateProvider(editingProvider.value.id, payload)
      toast.add({
        title: text('Provider 已更新', 'Provider updated'),
        description: text(
          `同步节点：${res.syncSummary.succeeded}/${res.syncSummary.total}`,
          `Synced nodes: ${res.syncSummary.succeeded}/${res.syncSummary.total}`
        ),
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
    } else {
      const res = await api.createProvider({
        name: formState.name.trim(),
        displayName: formState.displayName.trim(),
        providerType: formState.providerType,
        baseProviderType: formState.baseProviderType,
        baseUrl: formState.baseUrl.trim(),
        apiKey: formState.apiKey.trim(),
        allowPrivateNetwork: formState.allowPrivateNetwork,
        isActive: formState.isActive
      })
      toast.add({
        title: text('Provider 已接入', 'Provider created'),
        description: text(
          `同步节点：${res.syncSummary.succeeded}/${res.syncSummary.total}`,
          `Synced nodes: ${res.syncSummary.succeeded}/${res.syncSummary.total}`
        ),
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
    }
    formOpen.value = false
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    saving.value = false
  }
}

async function handleSyncProvider(p: ProviderDTO) {
  syncingId.value = p.id
  try {
    const res = await api.syncProvider(p.id)
    toast.add({
      title: text(`Provider ${p.name} 同步完成`, `Synced ${p.name}`),
      description: `${res.succeeded}/${res.total} ${text('节点成功', 'nodes succeeded')}`,
      color: res.failed > 0 ? 'warning' : 'success'
    })
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    syncingId.value = null
  }
}

function rowMenuItems(row: ProviderDTO): DropdownMenuItem[] {
  return [
    {
      label: text('立即同步至网关节点', 'Sync to Bifrost nodes'),
      icon: 'i-lucide-refresh-cw',
      onSelect: () => {
        void handleSyncProvider(row)
      }
    },
    {
      label: text('查看关联模型', 'View models'),
      icon: 'i-lucide-boxes',
      to: `/models?providerId=${row.id}`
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
      :title="text('上游 Provider 管理', 'Upstream Providers')"
      settings-key="llm-gateway:providers"
      :card-view="cardView"
      :search-fields="['name', 'displayName', 'baseUrl']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :display-fn-in-delete-modal="(row: ProviderDTO) => `${row.displayName} (${row.name})`"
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
          :search-placeholder="text('检索标识 / 名称 / Base URL...', 'Search key / name / URL...')"
        >
          <template #right>
            <UButton
              to="/models"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-boxes"
              :label="text('模型目录', 'Model Catalog')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #displayName-cell="{ row }">
        <div class="min-w-0" :class="!row.original.isActive && 'opacity-50'">
          <div class="flex items-center gap-1.5">
            <span class="truncate font-medium text-highlighted">{{ row.original.displayName }}</span>
            <UBadge
              color="neutral"
              variant="subtle"
              size="xs"
              class="tabular-nums"
            >
              {{ (modelCountByProvider.get(row.original.id) || []).length }}
            </UBadge>
          </div>
          <div class="truncate font-mono text-xs text-muted">{{ row.original.name }}</div>
        </div>
      </template>

      <template #providerType-cell="{ row }">
        <div class="flex items-center gap-1.5" :class="!row.original.isActive && 'opacity-50'">
          <VTableCellBadge
            :color="row.original.isActive ? 'primary' : 'neutral'"
            variant="soft"
            :label="row.original.providerType"
          />
          <UBadge
            v-if="row.original.providerType === 'custom'"
            color="neutral"
            variant="outline"
            size="xs"
            class="font-mono"
          >
            {{ row.original.baseProviderType }}
          </UBadge>
        </div>
      </template>

      <template #baseUrl-cell="{ row }">
        <div class="flex min-w-0 items-center gap-1.5">
          <VTableCellText
            :text="row.original.baseUrl || text('官方默认地址', 'Default upstream')"
            class="font-mono text-xs"
          />
          <UBadge
            v-if="row.original.allowPrivateNetwork"
            color="warning"
            variant="subtle"
            size="xs"
            class="shrink-0"
          >
            LAN
          </UBadge>
        </div>
      </template>

      <template #apiKeyMasked-cell="{ row }">
        <VTableCellText :text="row.original.apiKeyMasked || '—'" :copyable="false" class="font-mono text-xs text-muted" />
      </template>

      <template #isActive-cell="{ row }">
        <VTableCellBadge
          :color="row.original.isActive ? 'success' : 'neutral'"
          variant="subtle"
          :label="row.original.isActive ? text('启用', 'Active') : text('停用', 'Disabled')"
        />
      </template>

      <template #updatedAt-cell="{ row }">
        <VTableCellText :text="formatTime(row.original.updatedAt)" :copyable="false" class="text-xs text-muted tabular-nums" />
      </template>

      <template #expanded="{ row }">
        <div class="grid gap-3 md:grid-cols-2">
          <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <header class="flex min-h-10 items-center justify-between gap-2 border-b border-default px-4 py-2">
              <div class="flex items-center gap-2">
                <span class="flex size-6 items-center justify-center rounded-(--ui-radius) bg-primary/10 text-primary">
                  <UIcon name="i-lucide-boxes" class="size-3.5" />
                </span>
                <h3 class="text-xs font-semibold text-highlighted">
                  {{ text('已注册模型列表', 'Registered Models') }}
                </h3>
              </div>
              <UBadge color="neutral" variant="subtle" size="xs" class="tabular-nums">
                {{ (modelCountByProvider.get(row.original.id) || []).length }}
              </UBadge>
            </header>
            <div class="p-4">
              <div v-if="(modelCountByProvider.get(row.original.id) || []).length" class="flex flex-wrap gap-1.5">
                <UBadge
                  v-for="m in modelCountByProvider.get(row.original.id)"
                  :key="m.id"
                  :color="m.isActive ? 'primary' : 'neutral'"
                  variant="soft"
                  size="sm"
                  class="font-mono"
                >
                  {{ m.modelKey }}
                </UBadge>
              </div>
              <p v-else class="text-xs text-muted">
                {{ text('尚未登记该 Provider 下的模型，请前往模型目录添加。', 'No models registered under this provider yet.') }}
              </p>
            </div>
          </section>

          <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <header class="flex min-h-10 items-center justify-between gap-2 border-b border-default px-4 py-2">
              <div class="flex items-center gap-2">
                <span class="flex size-6 items-center justify-center rounded-(--ui-radius) bg-primary/10 text-primary">
                  <UIcon name="i-lucide-server" class="size-3.5" />
                </span>
                <h3 class="text-xs font-semibold text-highlighted">
                  {{ text('同步与连接配置', 'Connection & Sync') }}
                </h3>
              </div>
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-refresh-cw"
                :loading="syncingId === row.original.id"
                :label="text('同步至 Bifrost', 'Sync to Bifrost')"
                @click="handleSyncProvider(row.original)"
              />
            </header>
            <dl class="grid grid-cols-2 gap-4 p-4 text-xs">
              <div>
                <dt class="text-muted">{{ text('协议模式', 'Protocol') }}</dt>
                <dd class="mt-1 font-mono font-medium text-highlighted">
                  {{ row.original.providerType }}
                  <span v-if="row.original.providerType === 'custom'"> ({{ row.original.baseProviderType }})</span>
                </dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('私网访问策略', 'Private Network') }}</dt>
                <dd class="mt-1 font-medium text-highlighted">
                  {{ row.original.allowPrivateNetwork ? text('允许内网/私网', 'Allowed (LAN/VPC)') : text('仅公网', 'Public only') }}
                </dd>
              </div>
            </dl>
          </section>
        </div>
      </template>

      <template #card="{ row }">
        <div class="space-y-2.5" :class="!row.original.isActive && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0">
              <p class="truncate text-sm font-semibold text-highlighted">{{ row.original.displayName }}</p>
              <p class="truncate font-mono text-xs text-muted">{{ row.original.name }}</p>
            </div>
            <VTableCellBadge
              :color="row.original.isActive ? 'success' : 'neutral'"
              variant="subtle"
              :label="row.original.isActive ? text('启用', 'Active') : text('停用', 'Disabled')"
            />
          </div>
          <div class="flex flex-wrap items-center gap-1.5 text-xs">
            <UBadge color="primary" variant="soft" size="xs">{{ row.original.providerType }}</UBadge>
            <UBadge v-if="row.original.providerType === 'custom'" color="neutral" variant="outline" size="xs" class="font-mono">
              {{ row.original.baseProviderType }}
            </UBadge>
            <UBadge v-if="row.original.allowPrivateNetwork" color="warning" variant="subtle" size="xs">LAN</UBadge>
            <span class="ms-auto font-mono text-[11px] text-muted tabular-nums">
              {{ (modelCountByProvider.get(row.original.id) || []).length }} {{ text('模型', 'models') }}
            </span>
          </div>
          <p class="truncate font-mono text-[11px] text-muted">
            {{ row.original.baseUrl || text('官方默认地址', 'Default upstream') }}
          </p>
        </div>
      </template>
    </VResourceTable>

    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? `${detailRow.displayName} (${detailRow.name})` : text('Provider 详情', 'Provider Details')"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton
            v-if="detailRow"
            color="neutral"
            variant="outline"
            icon="i-lucide-refresh-cw"
            :loading="syncingId === detailRow.id"
            :label="text('同步至节点', 'Sync Now')"
            @click="handleSyncProvider(detailRow)"
          />
          <UButton
            v-if="detailRow"
            color="primary"
            icon="i-lucide-pencil"
            :label="text('编辑配置', 'Edit')"
            @click="() => { detailOpen = false; openEdit(detailRow!) }"
          />
        </div>
      </template>
    </VDetailDrawer>

    <USlideover
      v-model:open="formOpen"
      :title="editingProvider ? text('编辑上游 Provider', 'Edit Upstream Provider') : text('新增上游 Provider', 'Add Upstream Provider')"
      :description="text('保存后自动加密存储 API Key 并同步至全部活跃 Bifrost 节点。', 'API key is AES-256-GCM encrypted and synced to active Bifrost nodes.')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="provider-form"
          :schema="formSchema"
          :state="formState"
          class="space-y-4"
          @submit="saveProvider"
        >
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="name" :label="text('Provider 标识 (name)', 'Provider Key')" required>
              <UInput
                v-model="formState.name"
                :disabled="!!editingProvider"
                placeholder="e.g. mock-openai / openai"
                class="w-full font-mono"
              />
            </UFormField>
            <UFormField name="displayName" :label="text('显示名称', 'Display Name')" required>
              <UInput
                v-model="formState.displayName"
                placeholder="e.g. OpenAI Production"
                class="w-full"
              />
            </UFormField>
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="providerType" :label="text('Provider 类型', 'Provider Type')">
              <USelect
                v-model="formState.providerType"
                :items="[
                  { label: text('Custom (自定义兼容)', 'Custom (Compatible)'), value: 'custom' },
                  { label: 'OpenAI (标准)', value: 'openai' },
                  { label: 'Anthropic (标准)', value: 'anthropic' }
                ]"
                class="w-full"
              />
            </UFormField>
            <UFormField v-if="formState.providerType === 'custom'" name="baseProviderType" :label="text('基础协议类型', 'Base Protocol')">
              <USelect
                v-model="formState.baseProviderType"
                :items="[
                  { label: 'openai', value: 'openai' },
                  { label: 'anthropic', value: 'anthropic' },
                  { label: 'cohere (Rerank)', value: 'cohere' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>

          <UFormField
            name="baseUrl"
            :label="text('Base URL（不含尾部 /v1）', 'Base URL (without trailing /v1)')"
            :hint="text('标准 Provider 可留空', 'Optional for standard providers')"
          >
            <UInput v-model="formState.baseUrl" placeholder="http://mock-llm:18091" class="w-full font-mono" />
          </UFormField>

          <UFormField
            name="apiKey"
            :label="editingProvider ? text('新 API Key（留空保持不变）', 'New API Key (leave blank to keep)') : text('上游 API Key', 'Upstream API Key')"
            :required="!editingProvider"
          >
            <UInput v-model="formState.apiKey" type="password" placeholder="sk-..." class="w-full font-mono" />
          </UFormField>

          <div class="space-y-3 rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch
              v-model="formState.allowPrivateNetwork"
              :label="text('允许访问内网 / 私网地址 (allow_private_network)', 'Allow private / LAN network endpoints')"
            />
            <USwitch
              v-model="formState.isActive"
              :label="text('启用该 Provider（停用后旗下模型自动从生效并集剔除）', 'Active (disabling removes its models from effective unions)')"
            />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="provider-form" color="primary" :loading="saving" :label="text('保存并同步', 'Save & Sync')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
