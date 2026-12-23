<script setup lang="ts">
import * as z from 'zod'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { GatewayNodeDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewayNodesPage' })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const { refreshAlerts } = useGatewayAlerts()
const toast = useToast()

const nodes = ref<GatewayNodeDTO[]>([])
const healthTab = ref<'all' | 'healthy' | 'unhealthy' | 'unknown'>('all')
const quickSearch = ref('')
const probingAll = ref(false)
const busyNodeId = ref<number | null>(null)
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

const detailOpen = ref(false)
const detailRow = ref<GatewayNodeDTO | null>(null)

const formOpen = ref(false)
const editingNode = ref<GatewayNodeDTO | null>(null)
const saving = ref(false)
const formState = reactive({
  name: '',
  baseUrl: 'http://bifrost:8080',
  adminUsername: 'admin',
  adminPassword: '',
  isPrimary: false,
  isActive: true
})

const formSchema = computed(() =>
  z.object({
    name: z.string().trim().min(1, text('请输入节点名称', 'Node name is required')),
    baseUrl: z.string().trim().min(1, text('请输入 Base URL', 'Base URL is required'))
  })
)

async function fetchNodes() {
  const res = await api.listNodes()
  nodes.value = res.items || []
}

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  return nodes.value.filter((n) => {
    if (healthTab.value !== 'all' && n.healthStatus !== healthTab.value) return false
    if (!q) return true
    return (
      n.name.toLowerCase().includes(q)
      || n.baseUrl.toLowerCase().includes(q)
      || n.version.toLowerCase().includes(q)
    )
  })
})

const fields = [
  makeFieldMeta('name', 'string'),
  makeFieldMeta('baseUrl', 'string'),
  makeFieldMeta('healthStatus', 'enum'),
  makeFieldMeta('version', 'string'),
  makeFieldMeta('syncedKeyCount', 'number'),
  makeFieldMeta('failedKeyCount', 'number'),
  makeFieldMeta('isPrimary', 'boolean'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('lastHealthCheckAt', 'datetime')
]

const source = createGatewayLocalSource<GatewayNodeDTO>({
  resource: 'llm-gateway-nodes',
  rows: filteredRows,
  fields,
  onLoad: fetchNodes,
  onDelete: async (id) => {
    await api.deleteNode(id)
    await fetchNodes()
    void refreshAlerts()
    toast.add({ title: text('网关节点已移除', 'Gateway node removed'), color: 'success' })
  }
})

async function reloadTable() {
  try {
    await tableRef.value?.refresh(true)
    void refreshAlerts()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

watch([healthTab, quickSearch], () => {
  void tableRef.value?.refresh()
})

const healthTabs = computed(() => [
  { value: 'all', label: text('全部', 'All'), count: nodes.value.length },
  { value: 'healthy', label: text('健康', 'Healthy'), count: nodes.value.filter(n => n.healthStatus === 'healthy').length },
  { value: 'unhealthy', label: text('异常', 'Unhealthy'), count: nodes.value.filter(n => n.healthStatus === 'unhealthy').length },
  { value: 'unknown', label: text('未知', 'Unknown'), count: nodes.value.filter(n => n.healthStatus === 'unknown').length }
])

const filterChoices = computed(() => ({
  healthStatus: [
    { label: text('健康', 'Healthy'), value: 'healthy' },
    { label: text('异常', 'Unhealthy'), value: 'unhealthy' },
    { label: text('未知', 'Unknown'), value: 'unknown' }
  ],
  isActive: [
    { label: text('启用', 'Active'), value: true },
    { label: text('停用', 'Inactive'), value: false }
  ]
}))

const columns = computed<TableColumn<GatewayNodeDTO>[]>(() => [
  { accessorKey: 'name', header: text('节点名称', 'Node'), size: 200 },
  { accessorKey: 'baseUrl', header: 'Base URL', size: 230 },
  { accessorKey: 'healthStatus', header: text('健康状态', 'Health'), size: 130 },
  { accessorKey: 'syncedKeyCount', header: text('已同步 / 异常 Key', 'Synced / Failed Keys'), size: 170 },
  { accessorKey: 'version', header: text('版本', 'Version'), size: 110 },
  { accessorKey: 'lastHealthCheckAt', header: text('上次探测', 'Last Probe'), size: 170 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 2,
  gap: 12,
  density: 'standard',
  titleField: 'name',
  statusField: 'healthStatus',
  statusColor: ({ value }) => healthColor(String(value)),
  fields: ['baseUrl', 'syncedKeyCount', 'failedKeyCount', 'version']
}))

const detailItems = computed<DescriptionItem<GatewayNodeDTO>[]>(() => [
  { key: 'name', label: text('节点名称', 'Node Name') },
  { key: 'healthStatus', label: text('健康状态', 'Health Status') },
  { key: 'baseUrl', label: 'Base URL', span: 2 },
  { key: 'adminUsername', label: text('管理账号', 'Admin User') },
  { key: 'version', label: text('Bifrost 版本', 'Version'), format: v => String(v || 'v2.9.2') },
  { key: 'isPrimary', label: text('主节点', 'Primary') },
  { key: 'isActive', label: text('参与同步', 'Active') },
  { key: 'syncedKeyCount', label: text('已同步 Keys', 'Synced Keys') },
  { key: 'failedKeyCount', label: text('同步异常 Keys', 'Failed Keys') },
  { key: 'lastHealthCheckAt', label: text('上次探测时间', 'Last Check'), format: v => formatTime(String(v || '')) },
  { key: 'lastError', label: text('最近错误', 'Last Error'), span: 2 }
])

function healthColor(s: string): 'success' | 'error' | 'warning' {
  if (s === 'healthy') return 'success'
  if (s === 'unhealthy') return 'error'
  return 'warning'
}

function openCreate() {
  editingNode.value = null
  Object.assign(formState, {
    name: '',
    baseUrl: 'http://bifrost:8080',
    adminUsername: 'admin',
    adminPassword: '',
    isPrimary: nodes.value.length === 0,
    isActive: true
  })
  formOpen.value = true
}

function openEdit(n: GatewayNodeDTO) {
  editingNode.value = n
  Object.assign(formState, {
    name: n.name,
    baseUrl: n.baseUrl,
    adminUsername: n.adminUsername,
    adminPassword: '',
    isPrimary: n.isPrimary,
    isActive: n.isActive
  })
  formOpen.value = true
}

function openDetail(n: GatewayNodeDTO) {
  detailRow.value = n
  detailOpen.value = true
}

async function saveNode() {
  saving.value = true
  try {
    const payload: Record<string, unknown> = {
      name: formState.name.trim(),
      baseUrl: formState.baseUrl.trim(),
      adminUsername: formState.adminUsername.trim(),
      isPrimary: formState.isPrimary,
      isActive: formState.isActive
    }
    if (formState.adminPassword) payload.adminPassword = formState.adminPassword
    if (editingNode.value) {
      await api.updateNode(editingNode.value.id, payload)
      toast.add({ title: text('网关节点已更新', 'Gateway node updated'), color: 'success' })
    } else {
      await api.createNode(payload as Parameters<typeof api.createNode>[0])
      toast.add({ title: text('网关节点已添加', 'Gateway node added'), color: 'success' })
    }
    formOpen.value = false
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    saving.value = false
  }
}

async function handleProbe(n: GatewayNodeDTO) {
  busyNodeId.value = n.id
  try {
    const updated = await api.healthCheckNode(n.id)
    toast.add({
      title: `${n.name}: ${updated.healthStatus}`,
      description: updated.lastError || (updated.version ? `Bifrost ${updated.version}` : undefined),
      color: updated.healthStatus === 'healthy' ? 'success' : 'error'
    })
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    busyNodeId.value = null
  }
}

async function handleReconcile(n: GatewayNodeDTO) {
  busyNodeId.value = n.id
  try {
    const res = await api.reconcileNode(n.id)
    toast.add({
      title: text(`节点 ${n.name} 全量对账完成`, `Reconciled ${n.name}`),
      description: `Providers: ${res.providersSynced}, Teams: ${res.teamsSynced}, Keys: ${res.keysSynced}, Failed: ${res.failedCount}`,
      color: res.failedCount > 0 ? 'warning' : 'success'
    })
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    busyNodeId.value = null
  }
}

async function probeAllNodes() {
  if (!nodes.value.length) return
  probingAll.value = true
  try {
    await Promise.allSettled(nodes.value.map(n => api.healthCheckNode(n.id)))
    toast.add({ title: text('已完成全部节点健康探测', 'Health probe completed for all nodes'), color: 'success' })
    await reloadTable()
  } finally {
    probingAll.value = false
  }
}

function rowMenuItems(row: GatewayNodeDTO): DropdownMenuItem[] {
  return [
    {
      label: text('健康探测 (Probe)', 'Health Probe'),
      icon: 'i-lucide-heart-pulse',
      onSelect: () => {
        void handleProbe(row)
      }
    },
    {
      label: text('全量漂移对账 (Reconcile)', 'Full Reconcile'),
      icon: 'i-lucide-refresh-ccw',
      onSelect: () => {
        void handleReconcile(row)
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
      :title="text('Bifrost OSS 网关节点', 'Bifrost Gateway Nodes')"
      settings-key="llm-gateway:nodes"
      :card-view="cardView"
      :search-fields="['name', 'baseUrl', 'version']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :display-fn-in-delete-modal="(row: GatewayNodeDTO) => `${row.name} (${row.baseUrl})`"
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
          v-model:active-tab="healthTab"
          v-model:search="quickSearch"
          :tabs="healthTabs"
          searchable
          :search-placeholder="text('搜索节点名 / URL...', 'Search node / URL...')"
        >
          <template #right>
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-heart-pulse"
              :loading="probingAll"
              :label="text('全部探测', 'Probe All')"
              @click="probeAllNodes"
            />
            <UButton
              to="/sync-tasks"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-list-checks"
              :label="text('同步任务队列', 'Sync Queue')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #name-cell="{ row }">
        <div class="flex min-w-0 items-center gap-2" :class="!row.original.isActive && 'opacity-50'">
          <span
            class="size-2 shrink-0 rounded-full"
            :class="row.original.healthStatus === 'healthy' ? 'bg-success' : row.original.healthStatus === 'unhealthy' ? 'bg-error' : 'bg-warning'"
          />
          <span class="truncate font-semibold text-highlighted">{{ row.original.name }}</span>
          <UBadge v-if="row.original.isPrimary" color="primary" variant="soft" size="xs">Primary</UBadge>
          <UBadge v-if="!row.original.isActive" color="neutral" variant="outline" size="xs">{{ text('停用', 'Off') }}</UBadge>
        </div>
      </template>

      <template #baseUrl-cell="{ row }">
        <VCopyableText :value="row.original.baseUrl" mono class="text-xs" />
      </template>

      <template #healthStatus-cell="{ row }">
        <VTableCellBadge :color="healthColor(row.original.healthStatus)" variant="subtle" :label="row.original.healthStatus" />
      </template>

      <template #syncedKeyCount-cell="{ row }">
        <div class="font-mono text-xs tabular-nums">
          <span class="font-semibold text-success">{{ row.original.syncedKeyCount }}</span>
          <span class="mx-1 text-dimmed">/</span>
          <span :class="row.original.failedKeyCount > 0 ? 'font-semibold text-error' : 'text-muted'">
            {{ row.original.failedKeyCount }}
          </span>
        </div>
      </template>

      <template #version-cell="{ row }">
        <span class="font-mono text-xs text-muted">{{ row.original.version || 'v2.9.2' }}</span>
      </template>

      <template #lastHealthCheckAt-cell="{ row }">
        <span class="font-mono text-xs text-muted tabular-nums">{{ formatTime(row.original.lastHealthCheckAt) }}</span>
      </template>

      <template #expanded="{ row }">
        <div class="space-y-3">
          <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
            <header class="flex flex-wrap items-center justify-between gap-2 border-b border-default px-4 py-2.5">
              <div class="flex items-center gap-2">
                <span class="flex size-6 items-center justify-center rounded-(--ui-radius) bg-primary/10 text-primary">
                  <UIcon name="i-lucide-server-cog" class="size-3.5" />
                </span>
                <h4 class="text-xs font-semibold text-highlighted">
                  {{ text('节点运行摘要与操作', 'Node Diagnostics & Actions') }}
                </h4>
              </div>
              <div class="flex items-center gap-1.5">
                <UButton
                  size="xs"
                  color="neutral"
                  variant="outline"
                  icon="i-lucide-heart-pulse"
                  :loading="busyNodeId === row.original.id"
                  :label="text('健康探测', 'Probe')"
                  @click="handleProbe(row.original)"
                />
                <UButton
                  size="xs"
                  color="primary"
                  variant="soft"
                  icon="i-lucide-refresh-ccw"
                  :loading="busyNodeId === row.original.id"
                  :label="text('全量对账', 'Full Reconcile')"
                  @click="handleReconcile(row.original)"
                />
              </div>
            </header>
            <dl class="grid grid-cols-2 gap-4 p-4 text-xs sm:grid-cols-4">
              <div>
                <dt class="text-muted">{{ text('管理账号', 'Admin Account') }}</dt>
                <dd class="mt-1 font-mono font-medium text-highlighted">{{ row.original.adminUsername || '—' }}</dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('已同步 Key', 'Synced Keys') }}</dt>
                <dd class="mt-1 font-mono font-semibold text-success tabular-nums">{{ row.original.syncedKeyCount }}</dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('异常 Key', 'Failed Keys') }}</dt>
                <dd class="mt-1 font-mono font-semibold tabular-nums" :class="row.original.failedKeyCount > 0 ? 'text-error' : 'text-highlighted'">
                  {{ row.original.failedKeyCount }}
                </dd>
              </div>
              <div>
                <dt class="text-muted">{{ text('上次健康探测', 'Last Check') }}</dt>
                <dd class="mt-1 font-mono text-highlighted tabular-nums">{{ formatTime(row.original.lastHealthCheckAt) }}</dd>
              </div>
            </dl>
          </section>
          <UAlert v-if="row.original.lastError" color="error" variant="soft" icon="i-lucide-circle-alert" :title="row.original.lastError" />
        </div>
      </template>

      <template #card="{ row }">
        <div class="space-y-2.5" :class="!row.original.isActive && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-1.5">
              <span class="truncate text-sm font-semibold text-highlighted">{{ row.original.name }}</span>
              <UBadge v-if="row.original.isPrimary" color="primary" variant="soft" size="xs">Primary</UBadge>
            </div>
            <VTableCellBadge :color="healthColor(row.original.healthStatus)" variant="subtle" :label="row.original.healthStatus" />
          </div>
          <p class="truncate font-mono text-xs text-muted">{{ row.original.baseUrl }}</p>
          <div class="flex items-center justify-between border-t border-default pt-2 text-xs tabular-nums">
            <span class="font-mono text-muted">
              <strong class="text-success">{{ row.original.syncedKeyCount }}</strong> synced ·
              <strong :class="row.original.failedKeyCount > 0 ? 'text-error' : 'text-muted'">{{ row.original.failedKeyCount }}</strong> failed
            </span>
            <div class="flex items-center gap-1">
              <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-heart-pulse" :label="text('探测', 'Probe')" @click.stop="handleProbe(row.original)" />
              <UButton size="xs" color="primary" variant="soft" icon="i-lucide-refresh-ccw" :label="text('对账', 'Sync')" @click.stop="handleReconcile(row.original)" />
            </div>
          </div>
        </div>
      </template>
    </VResourceTable>

    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? detailRow.name : text('节点详情', 'Node Details')"
      :description="detailRow?.baseUrl"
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
            icon="i-lucide-heart-pulse"
            :loading="busyNodeId === detailRow.id"
            :label="text('探测', 'Probe')"
            @click="handleProbe(detailRow)"
          />
          <UButton
            v-if="detailRow"
            color="primary"
            icon="i-lucide-refresh-ccw"
            :loading="busyNodeId === detailRow.id"
            :label="text('全量对账', 'Reconcile')"
            @click="handleReconcile(detailRow)"
          />
        </div>
      </template>
    </VDetailDrawer>

    <USlideover
      v-model:open="formOpen"
      :title="editingNode ? text('编辑 Bifrost 节点', 'Edit Bifrost Node') : text('添加 Bifrost OSS 节点', 'Add Bifrost OSS Node')"
      :description="text('支持注册 1..N 台独立 Bifrost OSS 节点，通过控制面幂等同步实现无商业墙多节点治理。', 'Attach 1..N independent Bifrost OSS nodes with idempotent policy fanout.')"
      :ui="{ content: 'w-full max-w-md' }"
    >
      <template #body>
        <UForm
          id="node-form"
          :schema="formSchema"
          :state="formState"
          class="space-y-4"
          @submit="saveNode"
        >
          <UFormField name="name" :label="text('节点名称', 'Node Name')" required>
            <UInput v-model="formState.name" placeholder="e.g. bifrost-primary" class="w-full font-mono" />
          </UFormField>
          <UFormField name="baseUrl" :label="text('Base URL', 'Base URL')" required>
            <UInput v-model="formState.baseUrl" placeholder="http://bifrost:8080" class="w-full font-mono" />
          </UFormField>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="adminUsername" :label="text('Bifrost 管理员账号', 'Bifrost Admin User')">
              <UInput v-model="formState.adminUsername" class="w-full" />
            </UFormField>
            <UFormField name="adminPassword" :label="editingNode ? text('新密码（留空不变）', 'New Password') : text('Bifrost 管理员密码', 'Admin Password')">
              <UInput v-model="formState.adminPassword" type="password" class="w-full" />
            </UFormField>
          </div>
          <div class="space-y-3 rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="formState.isPrimary" :label="text('设为主节点 (Primary)', 'Primary Node')" />
            <USwitch v-model="formState.isActive" :label="text('启用并参与策略扇出同步', 'Active in Policy Fanout')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="node-form" color="primary" :loading="saving" :label="text('保存', 'Save')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
