<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { QueryMetadata, QueryRequest, QuerySource, ResourcePermission } from 'v-nuxt-ui/infra'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { GatewayNodeDTO, SyncTaskDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewaySyncTasksPage' })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const { refreshAlerts } = useGatewayAlerts()
const toast = useToast()

const nodes = ref<GatewayNodeDTO[]>([])
const statusTab = ref<'all' | 'pending' | 'retrying' | 'failed' | 'succeeded'>('all')
const quickFacets = ref<Record<string, any>>({})
const retryingId = ref<number | null>(null)
const detailOpen = ref(false)
const detailRow = ref<SyncTaskDTO | null>(null)
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

const taskFields = [
  makeFieldMeta('id', 'number'),
  makeFieldMeta('taskType', 'enum'),
  makeFieldMeta('entityType', 'enum'),
  makeFieldMeta('gatewayNodeId', 'number'),
  makeFieldMeta('status', 'enum'),
  makeFieldMeta('attempts', 'number'),
  makeFieldMeta('nextRetryAt', 'datetime'),
  makeFieldMeta('lastError', 'string')
]

const tasksSource: QuerySource<SyncTaskDTO> = {
  async query(req: QueryRequest) {
    const pageNum = req.page?.mode === 'offset' ? Math.max(1, req.page.number ?? 1) : 1
    const pageSize = Math.max(1, req.page?.size ?? 20)
    const res = await api.listSyncTasks({
      page: pageNum,
      pageSize,
      status: statusTab.value === 'all' ? undefined : statusTab.value,
      entityType: quickFacets.value.entityType as string | undefined,
      nodeId: quickFacets.value.nodeId as number | undefined
    })
    const items = res.items || []
    const total = res.total || 0
    return {
      items,
      total,
      pageInfo: {
        hasMore: pageNum * pageSize < total,
        size: pageSize,
        number: pageNum
      }
    }
  },
  async metadata(): Promise<QueryMetadata> {
    return {
      fields: taskFields,
      relations: [],
      paginationModes: ['offset'],
      maxPageSize: 100
    }
  },
  async permissions(): Promise<ResourcePermission> {
    const colGrant = { view: true, create: false, edit: false, export: false, filter: false, sort: false }
    return {
      resource: 'llm-gateway-sync-tasks',
      controlled: false,
      rowControlled: false,
      actions: { view: true, create: false, edit: false, delete: false, export: false },
      columns: Object.fromEntries(taskFields.map(f => [f.key, colGrant]))
    }
  }
}

const nodeMap = computed(() => new Map(nodes.value.map(n => [n.id, n.name])))

const statusTabs = computed(() => [
  { value: 'all', label: text('全部', 'All') },
  { value: 'pending', label: 'Pending' },
  { value: 'retrying', label: 'Retrying' },
  { value: 'failed', label: 'Failed' },
  { value: 'succeeded', label: 'Succeeded' }
])

const quickFilterFacets = computed(() => [
  {
    key: 'entityType',
    label: text('实体类型', 'Entity'),
    icon: 'i-lucide-layers',
    options: [
      { label: 'virtual_key', value: 'virtual_key' },
      { label: 'team', value: 'team' },
      { label: 'provider', value: 'provider' },
      { label: 'gateway_node', value: 'gateway_node' }
    ]
  },
  {
    key: 'nodeId',
    label: text('目标节点', 'Node'),
    icon: 'i-lucide-network',
    options: nodes.value.map(n => ({ label: n.name, value: n.id }))
  }
])

const columns = computed<TableColumn<SyncTaskDTO>[]>(() => [
  { accessorKey: 'id', header: 'ID', size: 80 },
  { accessorKey: 'taskType', header: text('任务类型 / 目标实体', 'Task / Entity'), size: 220 },
  { accessorKey: 'gatewayNodeId', header: text('目标节点', 'Target Node'), size: 150 },
  { accessorKey: 'status', header: text('状态 / 尝试次数', 'Status / Attempts'), size: 165 },
  { accessorKey: 'nextRetryAt', header: text('下次重试时间', 'Next Retry'), size: 170 },
  { accessorKey: 'lastError', header: text('最近错误', 'Last Error'), size: 280 }
])

const detailItems = computed<DescriptionItem<SyncTaskDTO>[]>(() => [
  { key: 'id', label: 'Task ID', format: v => `#${v}` },
  { key: 'status', label: text('状态', 'Status') },
  { key: 'taskType', label: text('任务类型', 'Task Type') },
  { key: 'entityType', label: text('目标实体', 'Entity'), format: (v, r) => `${v} #${r.entityId}` },
  { key: 'gatewayNodeId', label: text('目标节点', 'Target Node'), format: v => nodeMap.value.get(Number(v)) || `node #${v}` },
  { key: 'attempts', label: text('重试次数', 'Attempts'), format: (v, r) => `${v} / ${r.maxAttempts}` },
  { key: 'idempotencyKey', label: text('幂等键', 'Idempotency Key'), span: 2 },
  { key: 'nextRetryAt', label: text('下次重试', 'Next Retry'), format: v => formatTime(String(v || '')) },
  { key: 'updatedAt', label: text('更新时间', 'Updated'), format: v => formatTime(String(v || '')) },
  { key: 'lastError', label: text('错误信息', 'Last Error'), span: 2 }
])

function taskColor(s: string): 'success' | 'warning' | 'error' | 'info' | 'neutral' {
  if (s === 'succeeded') return 'success'
  if (s === 'failed') return 'error'
  if (s === 'retrying' || s === 'pending') return 'warning'
  if (s === 'running') return 'info'
  return 'neutral'
}

async function handleRetry(t: SyncTaskDTO) {
  retryingId.value = t.id
  try {
    await api.retrySyncTask(t.id)
    toast.add({ title: text(`任务 #${t.id} 已重新加入同步队列`, `Task #${t.id} re-queued`), color: 'success' })
    await tableRef.value?.refresh(true)
    void refreshAlerts()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    retryingId.value = null
  }
}

function openDetail(row: SyncTaskDTO) {
  detailRow.value = row
  detailOpen.value = true
}

function rowMenuItems(row: SyncTaskDTO): DropdownMenuItem[] {
  return [
    {
      label: text('立即重试', 'Retry now'),
      icon: 'i-lucide-rotate-cw',
      disabled: row.status === 'succeeded',
      onSelect: () => {
        void handleRetry(row)
      }
    }
  ]
}

watch([statusTab, quickFacets], () => {
  void tableRef.value?.refresh(true)
}, { deep: true })

onMounted(async () => {
  try {
    const res = await api.listNodes()
    nodes.value = res.items || []
  } catch {
    // ignore
  }
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VResourceTable
      ref="tableRef"
      :source="tasksSource"
      :columns="columns"
      :title="text('异步同步任务队列', 'Sync Task Queue')"
      settings-key="llm-gateway:sync-tasks"
      :row-menu-items="rowMenuItems"
      :selectable="false"
      read-only
      expandable
      :default-page-size="20"
      fill
      row-dblclick-action="detail"
      @detail="openDetail"
    >
      <template #quick-filters>
        <VQuickFilterBar
          v-model:active-tab="statusTab"
          v-model:filters="quickFacets"
          :tabs="statusTabs"
          :facets="quickFilterFacets"
        >
          <template #right>
            <UButton
              to="/nodes"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-server-cog"
              :label="text('Bifrost 节点', 'Gateway Nodes')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #id-cell="{ row }">
        <span class="font-mono text-xs text-muted tabular-nums">#{{ row.original.id }}</span>
      </template>

      <template #taskType-cell="{ row }">
        <div class="min-w-0 text-xs">
          <div class="truncate font-medium text-highlighted">{{ row.original.taskType }}</div>
          <div class="truncate font-mono text-[11px] text-muted">{{ row.original.entityType }} #{{ row.original.entityId }}</div>
        </div>
      </template>

      <template #gatewayNodeId-cell="{ row }">
        <UBadge color="neutral" variant="soft" size="xs" class="font-mono">
          {{ row.original.nodeName || nodeMap.get(row.original.gatewayNodeId) || `node #${row.original.gatewayNodeId}` }}
        </UBadge>
      </template>

      <template #status-cell="{ row }">
        <div class="flex items-center gap-2">
          <VTableCellBadge :color="taskColor(row.original.status)" variant="subtle" :label="row.original.status" />
          <span class="font-mono text-xs text-muted tabular-nums">{{ row.original.attempts }}/{{ row.original.maxAttempts }}</span>
        </div>
      </template>

      <template #nextRetryAt-cell="{ row }">
        <span class="font-mono text-xs text-muted tabular-nums">{{ formatTime(row.original.nextRetryAt) }}</span>
      </template>

      <template #lastError-cell="{ row }">
        <VTableCellText
          :text="row.original.lastError || '—'"
          :class="row.original.lastError ? 'text-xs text-error' : 'text-xs text-dimmed'"
        />
      </template>

      <template #expanded="{ row }">
        <section class="overflow-hidden rounded-(--ui-radius) border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default px-4 py-2.5">
            <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
              <span>{{ text('任务幂等键与错误详情', 'Idempotency Key & Error Detail') }}</span>
              <VCopyableText :value="row.original.idempotencyKey" mono always-show-icon class="font-normal text-muted" />
            </div>
            <UButton
              v-if="row.original.status !== 'succeeded'"
              size="xs"
              color="primary"
              variant="soft"
              icon="i-lucide-rotate-cw"
              :loading="retryingId === row.original.id"
              :label="text('立即重试', 'Retry Now')"
              @click="handleRetry(row.original)"
            />
          </header>
          <div class="p-4 text-xs">
            <UAlert v-if="row.original.lastError" color="error" variant="soft" icon="i-lucide-circle-alert" :title="row.original.lastError" />
            <p v-else class="text-muted">{{ text('无异常错误记录。', 'No error recorded.') }}</p>
          </div>
        </section>
      </template>
    </VResourceTable>

    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? `${text('同步任务', 'Sync Task')} #${detailRow.id}` : text('任务详情', 'Task Detail')"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full justify-end">
          <UButton
            v-if="detailRow && detailRow.status !== 'succeeded'"
            color="primary"
            icon="i-lucide-rotate-cw"
            :loading="retryingId === detailRow.id"
            :label="text('立即重试', 'Retry Task')"
            @click="handleRetry(detailRow)"
          />
        </div>
      </template>
    </VDetailDrawer>
  </div>
</template>
