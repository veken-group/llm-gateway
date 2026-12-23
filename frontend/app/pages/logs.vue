<script setup lang="ts">
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { QueryMetadata, QueryRequest, QuerySource, ResourcePermission } from 'v-nuxt-ui/infra'
import type { AuditLogSummaryDTO, TeamDTO, VirtualKeyDTO } from '~/types/api'

defineOptions({ name: 'LlmGatewayLogsPage' })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const keys = ref<VirtualKeyDTO[]>([])
const teams = ref<TeamDTO[]>([])

const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const statusTab = ref<'all' | 'success' | 'error'>('all')
const quickFacets = ref<Record<string, any>>({})
const quickSearch = ref('')
const modelFilter = ref('')
const exporting = ref(false)

const drawerOpen = ref(false)
const activeLogId = ref<string | null>(null)
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

function computeTimeBounds(): { startTime: string, endTime: string } {
  const now = new Date()
  const msMap: Record<string, number> = {
    '1h': 3600 * 1000,
    '24h': 24 * 3600 * 1000,
    '7d': 7 * 24 * 3600 * 1000,
    '30d': 30 * 24 * 3600 * 1000
  }
  const delta = msMap[rangePreset.value] ?? 24 * 3600 * 1000
  return {
    startTime: new Date(now.getTime() - delta).toISOString(),
    endTime: now.toISOString()
  }
}

const logFields = [
  makeFieldMeta('timestamp', 'datetime'),
  makeFieldMeta('keyAlias', 'string'),
  makeFieldMeta('teamName', 'string'),
  makeFieldMeta('model', 'string'),
  makeFieldMeta('status', 'enum'),
  makeFieldMeta('latencyMs', 'number'),
  makeFieldMeta('totalTokens', 'number'),
  makeFieldMeta('costUsd', 'number'),
  makeFieldMeta('contentSummary', 'string')
]

// Server-paginated QuerySource: preserves GET /api/v1/logs metadata-only performance redline!
const logsSource: QuerySource<AuditLogSummaryDTO> = {
  async query(req: QueryRequest) {
    const { startTime, endTime } = computeTimeBounds()
    const pageNum = req.page?.mode === 'offset' ? Math.max(1, req.page.number ?? 1) : 1
    const pageSize = Math.max(1, req.page?.size ?? 20)
    const keyId = quickFacets.value.keyId as number | undefined
    const teamId = quickFacets.value.teamId as number | undefined

    const res = await api.listLogs({
      page: pageNum,
      pageSize,
      startTime,
      endTime,
      keyId,
      teamId,
      model: modelFilter.value.trim() || undefined,
      status: statusTab.value === 'all' ? undefined : statusTab.value,
      search: quickSearch.value.trim() || undefined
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
      fields: logFields,
      relations: [],
      paginationModes: ['offset'],
      maxPageSize: 100
    }
  },
  async permissions(): Promise<ResourcePermission> {
    const colGrant = { view: true, create: false, edit: false, export: false, filter: false, sort: false }
    return {
      resource: 'llm-gateway-audit-logs',
      controlled: false,
      rowControlled: false,
      actions: { view: true, create: false, edit: false, delete: false, export: false },
      columns: Object.fromEntries(logFields.map(f => [f.key, colGrant]))
    }
  }
}

const statusTabs = computed(() => [
  { value: 'all', label: text('全部状态', 'All') },
  { value: 'success', label: 'Success', icon: 'i-lucide-check-circle-2' },
  { value: 'error', label: 'Error', icon: 'i-lucide-circle-alert' }
])

const quickFilterFacets = computed(() => [
  {
    key: 'teamId',
    label: text('团队', 'Team'),
    icon: 'i-lucide-users',
    options: teams.value.map(t => ({ label: `${teamLeafName(t.name)} (${t.code})`, value: t.id }))
  },
  {
    key: 'keyId',
    label: 'Virtual Key',
    icon: 'i-lucide-key-round',
    options: keys.value.map(k => ({ label: `${k.alias} (${k.userDisplayName})`, value: k.id }))
  }
])

const columns = computed<TableColumn<AuditLogSummaryDTO>[]>(() => [
  { accessorKey: 'timestamp', header: text('时间', 'Time'), size: 165 },
  { accessorKey: 'keyAlias', header: text('Key / 团队', 'Key / Team'), size: 185 },
  { accessorKey: 'model', header: text('模型 / Provider', 'Model / Provider'), size: 205 },
  { accessorKey: 'status', header: text('状态 / 延迟', 'Status / Latency'), size: 145 },
  { accessorKey: 'totalTokens', header: text('Token 拆分 (In / Cache / Out)', 'Tokens (In / Cache / Out)'), size: 210 },
  { accessorKey: 'costUsd', header: text('费用', 'Cost'), size: 95 },
  { accessorKey: 'contentSummary', header: text('请求摘要与工具调用', 'Summary & Tools'), size: 260 }
])

function openDetail(row: AuditLogSummaryDTO) {
  activeLogId.value = row.id
  drawerOpen.value = true
}

function rowMenuItems(row: AuditLogSummaryDTO): DropdownMenuItem[] {
  return [
    {
      label: text('查看完整请求与回答', 'Inspect full payload'),
      icon: 'i-lucide-eye',
      onSelect: () => openDetail(row)
    },
    {
      label: text('复制 Log ID', 'Copy Log ID'),
      icon: 'i-lucide-copy',
      onSelect: async () => {
        const ok = await writeClipboardText(row.id)
        if (ok) {
          toast.add({ title: text('已复制 Log ID', 'Log ID copied'), color: 'success', icon: 'i-lucide-check' })
        } else {
          toast.add({ title: text('复制失败', 'Copy failed'), color: 'error' })
        }
      }
    }
  ]
}

async function handleExport(format: 'ndjson' | 'csv') {
  exporting.value = true
  try {
    const { startTime, endTime } = computeTimeBounds()
    await api.downloadLogsExport({
      format,
      startTime,
      endTime,
      keyId: quickFacets.value.keyId as number | undefined,
      teamId: quickFacets.value.teamId as number | undefined,
      model: modelFilter.value.trim() || undefined,
      status: statusTab.value === 'all' ? undefined : statusTab.value
    })
    toast.add({
      title: text(`审计日志已流式导出 (${format.toUpperCase()})`, `Audit logs exported (${format.toUpperCase()})`),
      color: 'success'
    })
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    exporting.value = false
  }
}

watch([rangePreset, statusTab, quickFacets], () => {
  void tableRef.value?.refresh(true)
}, { deep: true })

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch([quickSearch, modelFilter], () => {
  if (searchTimer) clearTimeout(searchTimer)
  searchTimer = setTimeout(() => {
    void tableRef.value?.refresh(true)
  }, 300)
})

onBeforeUnmount(() => {
  if (searchTimer) clearTimeout(searchTimer)
})

onMounted(async () => {
  try {
    const [kRes, tRes] = await Promise.all([api.listKeys(), api.listTeams()])
    keys.value = kRes.items || []
    teams.value = tRes.items || []
  } catch {
    // ignore filter metadata errors
  }
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VResourceTable
      ref="tableRef"
      :source="logsSource"
      :columns="columns"
      :title="text('请求与回答审计日志', 'Request & Response Audit Logs')"
      settings-key="llm-gateway:audit-logs"
      :row-menu-items="rowMenuItems"
      :selectable="false"
      read-only
      :default-page-size="20"
      fill
      row-click-action="detail"
      row-dblclick-action="detail"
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
          :search-placeholder="text('检索摘要关键词...', 'Search summary...')"
        >
          <template #right>
            <USelect
              v-model="rangePreset"
              size="xs"
              color="neutral"
              variant="soft"
              icon="i-lucide-calendar-days"
              :items="[
                { label: text('近 1 小时', 'Last 1h'), value: '1h' },
                { label: text('近 24 小时', 'Last 24h'), value: '24h' },
                { label: text('近 7 天', 'Last 7d'), value: '7d' },
                { label: text('近 30 天', 'Last 30d'), value: '30d' }
              ]"
              class="w-28"
            />
            <UInput
              v-model="modelFilter"
              size="xs"
              icon="i-lucide-cpu"
              :placeholder="text('模型过滤...', 'Model...')"
              class="w-32"
            />
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-download"
              :loading="exporting"
              label="NDJSON"
              @click="handleExport('ndjson')"
            />
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-file-spreadsheet"
              :loading="exporting"
              label="CSV"
              @click="handleExport('csv')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #timestamp-cell="{ row }">
        <span class="font-mono text-xs text-muted tabular-nums">{{ formatTime(row.original.timestamp) }}</span>
      </template>

      <template #keyAlias-cell="{ row }">
        <div class="min-w-0 text-xs">
          <div class="truncate font-medium text-highlighted">{{ row.original.keyAlias || row.original.externalVkId || '—' }}</div>
          <div class="truncate text-[11px] text-muted" :title="row.original.teamName || undefined">{{ row.original.teamName ? teamLeafName(row.original.teamName) : '—' }}</div>
        </div>
      </template>

      <template #model-cell="{ row }">
        <div class="min-w-0 text-xs">
          <div class="flex items-center gap-1.5">
            <span class="truncate font-mono font-medium text-highlighted">{{ row.original.model }}</span>
            <UBadge v-if="row.original.stream" color="info" variant="subtle" size="xs">SSE</UBadge>
          </div>
          <div class="truncate text-[11px] text-muted">{{ row.original.provider }}</div>
        </div>
      </template>

      <template #status-cell="{ row }">
        <div class="flex items-center gap-1.5">
          <VTableCellBadge
            :color="row.original.status === 'success' ? 'success' : 'error'"
            variant="subtle"
            :label="row.original.status"
          />
          <span class="font-mono text-xs text-muted tabular-nums">{{ formatLatency(row.original.latencyMs) }}</span>
        </div>
      </template>

      <template #totalTokens-cell="{ row }">
        <div class="font-mono text-xs tabular-nums">
          <span>{{ formatTokens(row.original.inputTokens) }}</span>
          <span class="text-dimmed"> / </span>
          <span class="text-success">{{ formatTokens(row.original.cachedTokens) }}</span>
          <span class="text-dimmed"> / </span>
          <span class="text-primary">{{ formatTokens(row.original.outputTokens) }}</span>
          <span class="ms-1.5 text-[10px] text-muted">({{ formatPercent(row.original.cacheHitRate) }})</span>
        </div>
      </template>

      <template #costUsd-cell="{ row }">
        <span class="font-mono text-xs text-highlighted tabular-nums">{{ formatUsd(row.original.costUsd) }}</span>
      </template>

      <template #contentSummary-cell="{ row }">
        <div class="min-w-0 text-xs">
          <div class="truncate text-muted" :class="row.original.hasError && 'text-error'">
            {{ row.original.contentSummary || row.original.errorSummary || '—' }}
          </div>
          <div v-if="row.original.toolCallNames?.length" class="mt-0.5 flex flex-wrap gap-1">
            <UBadge
              v-for="t in row.original.toolCallNames.slice(0, 3)"
              :key="t"
              color="warning"
              variant="outline"
              size="xs"
              class="font-mono"
            >
              fn:{{ t }}
            </UBadge>
            <UBadge v-if="row.original.toolCallNames.length > 3" color="neutral" variant="soft" size="xs">
              +{{ row.original.toolCallNames.length - 3 }}
            </UBadge>
          </div>
        </div>
      </template>
    </VResourceTable>

    <LogsAuditLogDetailDrawer
      v-model:open="drawerOpen"
      :log-id="activeLogId"
    />
  </div>
</template>
