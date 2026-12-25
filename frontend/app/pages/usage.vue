<script setup lang="ts">
import type { NavigationMenuItem, TableColumn } from '@nuxt/ui'
import type { KpiStripItem } from '#v/components/data/KpiStrip.vue'
import type {
  TeamDTO,
  UsageBreakdownRowDTO,
  UsageOverviewDTO,
  UsageTimePointDTO,
  VirtualKeyDTO
} from '~/types/api'

defineOptions({ name: 'LlmGatewayUsagePage' })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const activeView = ref<'trends' | 'breakdown'>('trends')
const loading = ref(false)
const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const interval = ref<'1m' | '5m' | '15m' | '1h' | '1d'>('1h')
const filterTeamId = ref<number | undefined>(undefined)
const filterKeyId = ref<number | undefined>(undefined)
const filterModel = ref('')
const groupBy = ref<'key' | 'team' | 'model'>('key')
const breakdownSearch = ref('')

const tokenChartType = ref<'bar' | 'area' | 'line'>('bar')
const tokenStacked = ref(true)

const teams = ref<TeamDTO[]>([])
const keys = ref<VirtualKeyDTO[]>([])
const overview = ref<UsageOverviewDTO | null>(null)
const points = ref<UsageTimePointDTO[]>([])
const breakdown = ref<UsageBreakdownRowDTO[]>([])
const breakdownTableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('breakdownTableRef')

const viewNavItems = computed<NavigationMenuItem[]>(() => [
  {
    label: text('趋势与拆解', 'Trends & Split'),
    icon: 'i-lucide-chart-spline',
    active: activeView.value === 'trends',
    onSelect: () => {
      activeView.value = 'trends'
    }
  },
  {
    label: text('多维明细排行', 'Breakdown Table'),
    icon: 'i-lucide-table-2',
    active: activeView.value === 'breakdown',
    onSelect: () => {
      activeView.value = 'breakdown'
    }
  }
])

const teamOptions = computed(() => [
  { label: text('全部团队', 'All Teams'), value: undefined },
  ...teams.value.map(t => ({ label: `${teamLeafName(t.name)} (${t.code})`, value: t.id }))
])

const keyOptions = computed(() => [
  { label: text('全部 Key', 'All Keys'), value: undefined },
  ...keys.value.map(k => ({ label: `${k.alias} (${k.userDisplayName})`, value: k.id }))
])

function computeBounds(): { startTime: string, endTime: string } {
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

function formatBucketLabel(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  if (rangePreset.value === '1h' || rangePreset.value === '24h') {
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  }
  return d.toLocaleDateString([], { month: 'numeric', day: 'numeric' })
}

const kpiItems = computed<KpiStripItem[]>(() => {
  const s = overview.value?.summary
  return [
    {
      key: 'input',
      label: text('新增输入 (input_tokens)', 'Input Tokens'),
      value: formatTokens(s?.inputTokens),
      icon: 'i-lucide-arrow-up-right',
      sparkline: points.value.map(p => p.inputTokens),
      sparklineColor: 'primary'
    },
    {
      key: 'cached',
      label: text('缓存命中 (cached_tokens)', 'Cached Tokens'),
      value: formatTokens(s?.cachedTokens),
      delta: formatPercent(s?.cacheHitRate),
      trend: (s?.cacheHitRate ?? 0) >= 0.5 ? 'up' : 'flat',
      icon: 'i-lucide-zap',
      sparkline: points.value.map(p => p.cachedTokens),
      sparklineColor: 'success'
    },
    {
      key: 'output',
      label: text('模型输出 (output_tokens)', 'Output Tokens'),
      value: formatTokens(s?.outputTokens),
      icon: 'i-lucide-arrow-down-left',
      sparkline: points.value.map(p => p.outputTokens),
      sparklineColor: 'warning'
    },
    {
      key: 'requests',
      label: text('请求量与 429', 'Requests & 429'),
      value: (s?.totalRequests || 0).toLocaleString(),
      hint: `${text('成功', 'OK')} ${s?.successRequests || 0} · 429: ${s?.rateLimited429Requests || 0} · ${text('失败', 'Err')} ${s?.errorRequests || 0}`,
      icon: 'i-lucide-activity',
      sparkline: points.value.map(p => p.requests),
      sparklineColor: 'primary'
    },
    {
      key: 'cost',
      label: text('总费用 / P95 延迟', 'Cost & P95 Latency'),
      value: formatUsd(s?.totalCostUsd),
      delta: formatLatency(s?.p95LatencyMs),
      trend: 'flat',
      hint: `Avg ${formatLatency(s?.avgLatencyMs)} · RPM ${(s?.avgRpm || 0).toFixed(1)}`,
      icon: 'i-lucide-coins',
      sparkline: points.value.map(p => p.costUsd),
      sparklineColor: 'neutral'
    }
  ]
})

const tokenChartData = computed(() =>
  points.value.map(p => ({
    time: formatBucketLabel(p.timestamp),
    cachedTokens: p.cachedTokens,
    inputTokens: p.inputTokens,
    outputTokens: p.outputTokens
  }))
)

const throughputChartData = computed(() =>
  points.value.map(p => ({
    time: formatBucketLabel(p.timestamp),
    rpm: Number(p.rpm.toFixed(2)),
    rateLimited429: p.rateLimited429,
    errorRequests: p.errorRequests
  }))
)

const tokenCategories = computed(() => [
  { key: 'cachedTokens' as const, label: 'cached_tokens', color: 'success' },
  { key: 'inputTokens' as const, label: 'input_tokens', color: 'primary' },
  { key: 'outputTokens' as const, label: 'output_tokens', color: 'warning' }
])

const throughputCategories = computed(() => [
  { key: 'rpm' as const, label: 'RPM', color: 'primary' },
  { key: 'rateLimited429' as const, label: '429 Rate Limited', color: 'warning' },
  { key: 'errorRequests' as const, label: text('失败请求', 'Errors'), color: 'error' }
])

const topKeyBreakdown = computed(() => {
  const rows = (overview.value?.topKeys || [])
    .filter(r => r.totalTokens > 0 || r.costUsd > 0)
    .slice()
    .sort((a, b) => (b.totalTokens - a.totalTokens) || (b.costUsd - a.costUsd))
    .slice(0, 6)
  const totalTokens = rows.reduce((sum, r) => sum + Math.max(0, r.totalTokens), 0)
  return rows.map(r => ({
    key: r.key || r.label,
    label: r.label || text('未归属', 'Unassigned'),
    totalTokens: r.totalTokens,
    costUsd: r.costUsd,
    share: totalTokens > 0 ? (Math.max(0, r.totalTokens) / totalTokens) * 100 : 0,
    color: 'var(--ui-primary)'
  }))
})

const modelBreakdown = computed(() =>
  (overview.value?.modelDistribution || [])
    .filter(r => r.requests > 0)
    .slice(0, 6)
    .map(r => ({ label: r.label || text('未记录模型', 'Unknown'), value: r.requests, color: 'var(--ui-info)' }))
)

const teamBreakdown = computed(() =>
  (overview.value?.teamDistribution || [])
    .filter(r => r.totalTokens > 0 || r.costUsd > 0)
    .slice()
    .sort((a, b) => (b.totalTokens - a.totalTokens) || (b.costUsd - a.costUsd))
    .slice(0, 6)
    .map(r => ({ label: teamLeafName(r.label) || r.label || text('未归属', 'Unassigned'), value: r.totalTokens, color: 'var(--ui-success)' }))
)

// VResourceTable for Breakdown Table View
const filteredBreakdown = computed(() => {
  const q = breakdownSearch.value.trim().toLowerCase()
  if (!q) return breakdown.value
  return breakdown.value.filter(r =>
    r.label.toLowerCase().includes(q)
    || (r.subLabel || '').toLowerCase().includes(q)
  )
})

const breakdownFields = [
  makeFieldMeta('label', 'string'),
  makeFieldMeta('requests', 'number'),
  makeFieldMeta('successRequests', 'number'),
  makeFieldMeta('errorRequests', 'number'),
  makeFieldMeta('rateLimited429', 'number'),
  makeFieldMeta('inputTokens', 'number'),
  makeFieldMeta('cachedTokens', 'number'),
  makeFieldMeta('outputTokens', 'number'),
  makeFieldMeta('cacheHitRate', 'number'),
  makeFieldMeta('costUsd', 'number'),
  makeFieldMeta('avgLatencyMs', 'number')
]

const breakdownSource = createGatewayLocalSource<UsageBreakdownRowDTO>({
  resource: 'llm-gateway-usage-breakdown',
  rows: filteredBreakdown,
  fields: breakdownFields,
  actions: { create: false, edit: false, delete: false, export: true }
})

const breakdownColumns = computed<TableColumn<UsageBreakdownRowDTO>[]>(() => [
  {
    accessorKey: 'label',
    header: groupBy.value === 'key'
      ? text('Virtual Key', 'Virtual Key')
      : groupBy.value === 'team'
        ? text('团队', 'Team')
        : text('模型', 'Model'),
    size: 220
  },
  { accessorKey: 'requests', header: text('请求数', 'Reqs'), size: 100 },
  { accessorKey: 'successRequests', header: text('成功 / 失败', 'OK / Err'), size: 120 },
  { accessorKey: 'rateLimited429', header: '429', size: 80 },
  { accessorKey: 'inputTokens', header: 'input_tokens', size: 130 },
  { accessorKey: 'cachedTokens', header: 'cached_tokens', size: 130 },
  { accessorKey: 'outputTokens', header: 'output_tokens', size: 130 },
  { accessorKey: 'cacheHitRate', header: text('缓存命中率', 'Cache Hit'), size: 110 },
  { accessorKey: 'costUsd', header: text('费用', 'Cost'), size: 110 },
  { accessorKey: 'avgLatencyMs', header: text('平均延迟', 'Avg Latency'), size: 110 }
])

const groupByTabs = computed(() => [
  { value: 'key', label: text('按 Virtual Key', 'By Virtual Key'), icon: 'i-lucide-key-round' },
  { value: 'team', label: text('按团队', 'By Team'), icon: 'i-lucide-users' },
  { value: 'model', label: text('按模型', 'By Model'), icon: 'i-lucide-cpu' }
])

async function loadMeta() {
  try {
    const [tRes, kRes] = await Promise.all([api.listTeams(), api.listKeys()])
    teams.value = tRes.items || []
    keys.value = kRes.items || []
  } catch {
    // ignore
  }
}

async function loadData() {
  loading.value = true
  try {
    const { startTime, endTime } = computeBounds()
    const common = {
      startTime,
      endTime,
      teamId: filterTeamId.value,
      keyId: filterKeyId.value,
      model: filterModel.value.trim() || undefined
    }
    const [ov, ts, bd] = await Promise.all([
      api.getUsageOverview(common),
      api.getUsageTimeseries({ ...common, interval: interval.value }),
      api.getUsageBreakdown({ ...common, groupBy: groupBy.value, limit: 200 })
    ])
    overview.value = ov
    points.value = ts.points || []
    breakdown.value = bd.items || []
    await breakdownTableRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

watch(rangePreset, (r) => {
  if (r === '1h') interval.value = '5m'
  else if (r === '24h') interval.value = '1h'
  else interval.value = '1d'
  void loadData()
})

watch(groupBy, () => {
  void loadData()
})

watch(breakdownSearch, () => {
  if (activeView.value === 'breakdown') {
    void breakdownTableRef.value?.refresh()
  }
})

watch(activeView, (view) => {
  if (view === 'breakdown') {
    void nextTick(() => breakdownTableRef.value?.refresh(true))
  }
})

onMounted(async () => {
  await loadMeta()
  await loadData()
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VPageToolbar :items="viewNavItems" wrap>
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
        <USelect
          v-model="interval"
          size="xs"
          color="neutral"
          variant="outline"
          :items="[
            { label: '1m', value: '1m' },
            { label: '5m', value: '5m' },
            { label: '15m', value: '15m' },
            { label: '1h', value: '1h' },
            { label: '1d', value: '1d' }
          ]"
          class="w-20"
          @update:model-value="loadData"
        />
        <USelect
          v-model="filterTeamId"
          size="xs"
          color="neutral"
          variant="outline"
          :items="teamOptions"
          class="hidden w-40 md:block"
          @update:model-value="loadData"
        />
        <USelect
          v-model="filterKeyId"
          size="xs"
          color="neutral"
          variant="outline"
          :items="keyOptions"
          class="hidden w-44 lg:block"
          @update:model-value="loadData"
        />
        <UInput
          v-model="filterModel"
          size="xs"
          icon="i-lucide-cpu"
          :placeholder="text('模型过滤...', 'Model...')"
          class="hidden w-36 xl:block"
          @keyup.enter="loadData"
        />
        <UButton
          size="xs"
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loading"
          :label="text('刷新', 'Refresh')"
          @click="loadData"
        />
      </template>
    </VPageToolbar>

    <!-- View 1: Trends & Distribution Analytics -->
    <VScrollArea
      v-if="activeView === 'trends'"
      class="min-h-0 flex-1"
      viewport-class="bg-muted/25 dark:bg-default [&>div]:!flex [&>div]:min-h-full [&>div]:flex-col"
      :enable-horizontal="false"
    >
      <div class="dashboard-page flex-1">
        <!-- Explicit 3-Bucket Token KPI Strip -->
        <VKpiStrip
          :items="kpiItems"
          :columns="5"
          :loading="loading && !overview"
        />

        <!-- Primary Time-Series Charts -->
        <div class="grid gap-5 xl:grid-cols-2">
          <VAnalyticsPanel
            :title="text('分时 Token 拆解（cached / input / output）', 'Token Breakdown Over Time')"
            :description="text('精确区分缓存读取 Token 与新增输入/输出，验证长上下文缓存成本收益。', 'Separate cached read tokens from uncached input & output.')"
          >
            <template #actions>
              <UToggleGroup
                :model-value="tokenChartType"
                :items="[
                  { value: 'bar', icon: 'i-lucide-chart-column', label: text('柱状', 'Bar') },
                  { value: 'area', icon: 'i-lucide-chart-area', label: text('面积', 'Area') },
                  { value: 'line', icon: 'i-lucide-chart-line', label: text('折线', 'Line') }
                ]"
                size="xs"
                color="neutral"
                active-color="neutral"
                active-variant="outline"
                class="gap-0.5 rounded-md bg-muted p-0.5"
                @update:model-value="(v) => { if (v === 'bar' || v === 'area' || v === 'line') tokenChartType = v }"
              />
              <USwitch v-if="tokenChartType !== 'line'" v-model="tokenStacked" size="xs" :label="text('堆叠', 'Stack')" />
            </template>

            <div class="px-5 pt-3 pb-5 sm:px-6">
              <UChart
                v-if="tokenChartData.length"
                :type="tokenChartType"
                :data="tokenChartData"
                index="time"
                :categories="tokenCategories"
                :stacked="tokenStacked"
                curve="monotone"
                :height="280"
                class="usage-chart"
                :format="formatTokens"
              />
              <div v-else class="py-12">
                <UEmpty icon="i-lucide-bar-chart-3" :title="text('暂无分时 Token 数据', 'No token time-series data')" />
              </div>
            </div>
          </VAnalyticsPanel>

          <VAnalyticsPanel
            :title="text('RPM 吞吐与 429 限流 / 错误波动', 'RPM Throughput, 429 & Errors')"
            :description="text('监控各时段请求吞吐峰值、限流触发次数与上游失败趋势。', 'Monitor request throughput spikes, 429 rejections & upstream errors.')"
          >
            <div class="px-5 pt-3 pb-5 sm:px-6">
              <UChart
                v-if="throughputChartData.length"
                type="line"
                :data="throughputChartData"
                index="time"
                :categories="throughputCategories"
                curve="monotone"
                points
                :height="280"
                class="usage-chart"
              />
              <div v-else class="py-12">
                <UEmpty icon="i-lucide-line-chart" :title="text('暂无吞吐趋势数据', 'No throughput data')" />
              </div>
            </div>
          </VAnalyticsPanel>
        </div>

        <!-- 3-Column Distribution Breakdown Panels -->
        <div class="grid gap-5 lg:grid-cols-3">
          <VAnalyticsPanel :title="text('TOP Virtual Keys (Tokens / 金额)', 'Top Virtual Keys (Tokens & Cost)')">
            <template #actions>
              <UButton size="xs" color="neutral" variant="ghost" :label="text('查看明细表', 'Table')" @click="groupBy = 'key'; activeView = 'breakdown'" />
            </template>
            <div class="px-5 pt-2 pb-5 sm:px-6">
              <div v-if="topKeyBreakdown.length" class="space-y-3.5">
                <div class="flex items-center justify-between gap-3 border-b border-default pb-2 text-[11px] font-medium text-muted">
                  <span>Virtual Key</span>
                  <div class="flex shrink-0 items-center gap-3 tabular-nums">
                    <span class="w-16 text-end">Tokens</span>
                    <span class="w-20 text-end">{{ text('金额', 'Cost') }}</span>
                    <span class="w-10 text-end">{{ text('占比', 'Share') }}</span>
                  </div>
                </div>
                <ul :aria-label="text('TOP Key 消耗', 'Top keys')" class="space-y-4">
                  <li v-for="item in topKeyBreakdown" :key="item.key">
                    <div class="mb-2 flex items-center justify-between gap-3 text-xs">
                      <span class="flex min-w-0 items-center gap-2 text-default">
                        <span class="size-2 shrink-0 rounded-full" :style="{ backgroundColor: item.color }" />
                        <span class="truncate">{{ item.label }}</span>
                      </span>
                      <span class="flex shrink-0 items-center gap-3 tabular-nums">
                        <span class="w-16 text-end font-medium text-highlighted">{{ formatTokens(item.totalTokens) }}</span>
                        <span class="w-20 text-end font-mono font-medium text-highlighted">{{ formatUsd(item.costUsd) }}</span>
                        <span class="w-10 text-end text-muted">{{ item.share.toFixed(1) }}%</span>
                      </span>
                    </div>
                    <div
                      class="h-1 overflow-hidden rounded-full bg-elevated"
                      role="meter"
                      :aria-label="item.label"
                      :aria-valuenow="item.share"
                      :aria-valuemin="0"
                      :aria-valuemax="100"
                    >
                      <div class="h-full rounded-full" :style="{ width: `${item.share}%`, backgroundColor: item.color }" />
                    </div>
                  </li>
                </ul>
              </div>
              <p v-else class="py-8 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
            </div>
          </VAnalyticsPanel>

          <VAnalyticsPanel :title="text('模型调用分布 (Requests)', 'Model Distribution (Requests)')">
            <template #actions>
              <UButton size="xs" color="neutral" variant="ghost" :label="text('查看明细表', 'Table')" @click="groupBy = 'model'; activeView = 'breakdown'" />
            </template>
            <div class="px-5 pt-2 pb-5 sm:px-6">
              <VBreakdownList
                v-if="modelBreakdown.length"
                :items="modelBreakdown"
                :format="v => v.toLocaleString()"
                :label="text('模型分布', 'Model share')"
              />
              <p v-else class="py-8 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
            </div>
          </VAnalyticsPanel>

          <VAnalyticsPanel :title="text('团队算力分布 (Tokens)', 'Team Consumption (Tokens)')">
            <template #actions>
              <UButton size="xs" color="neutral" variant="ghost" :label="text('查看明细表', 'Table')" @click="groupBy = 'team'; activeView = 'breakdown'" />
            </template>
            <div class="px-5 pt-2 pb-5 sm:px-6">
              <VBreakdownList
                v-if="teamBreakdown.length"
                :items="teamBreakdown"
                :format="formatTokens"
                :label="text('团队消耗', 'Team share')"
              />
              <p v-else class="py-8 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
            </div>
          </VAnalyticsPanel>
        </div>
      </div>
    </VScrollArea>

    <!-- View 2: Full-Height VResourceTable Breakdown -->
    <div v-else class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
      <VResourceTable
        ref="breakdownTableRef"
        :source="breakdownSource"
        :columns="breakdownColumns"
        :title="text('多维用量明细排行', 'Usage Breakdown')"
        settings-key="llm-gateway:usage-breakdown"
        row-key="key"
        :search-fields="['label']"
        :selectable="false"
        hide-actions
        read-only
        :default-page-size="20"
        fill
      >
        <template #quick-filters>
          <VQuickFilterBar
            v-model:active-tab="groupBy"
            v-model:search="breakdownSearch"
            :tabs="groupByTabs"
            searchable
            :search-placeholder="text('过滤 Key / 团队 / 模型名称...', 'Filter dimension...')"
          />
        </template>

        <template #label-cell="{ row }">
          <div class="min-w-0" :title="groupBy === 'team' ? row.original.label : undefined">
            <div class="truncate font-medium text-highlighted">
              {{ groupBy === 'team' ? (teamLeafName(row.original.label) || row.original.label) : row.original.label }}
            </div>
            <div v-if="row.original.subLabel" class="truncate text-xs text-muted">{{ row.original.subLabel }}</div>
          </div>
        </template>

        <template #requests-cell="{ row }">
          <span class="font-mono text-xs tabular-nums text-highlighted">{{ row.original.requests.toLocaleString() }}</span>
        </template>

        <template #successRequests-cell="{ row }">
          <span class="font-mono text-xs tabular-nums">
            <span class="text-success">{{ row.original.successRequests }}</span>
            <span class="text-dimmed"> / </span>
            <span :class="row.original.errorRequests > 0 ? 'font-semibold text-error' : 'text-muted'">{{ row.original.errorRequests }}</span>
          </span>
        </template>

        <template #rateLimited429-cell="{ row }">
          <span class="font-mono text-xs tabular-nums" :class="row.original.rateLimited429 > 0 ? 'font-semibold text-warning' : 'text-muted'">
            {{ row.original.rateLimited429 }}
          </span>
        </template>

        <template #inputTokens-cell="{ row }">
          <span class="font-mono text-xs tabular-nums">{{ row.original.inputTokens.toLocaleString() }}</span>
        </template>

        <template #cachedTokens-cell="{ row }">
          <span class="font-mono text-xs text-success tabular-nums">{{ row.original.cachedTokens.toLocaleString() }}</span>
        </template>

        <template #outputTokens-cell="{ row }">
          <span class="font-mono text-xs text-primary tabular-nums">{{ row.original.outputTokens.toLocaleString() }}</span>
        </template>

        <template #cacheHitRate-cell="{ row }">
          <VTableCellBadge
            :color="row.original.cacheHitRate >= 0.7 ? 'success' : 'neutral'"
            variant="subtle"
            :label="formatPercent(row.original.cacheHitRate)"
          />
        </template>

        <template #costUsd-cell="{ row }">
          <span class="font-mono text-xs font-medium text-highlighted tabular-nums">{{ formatUsd(row.original.costUsd) }}</span>
        </template>

        <template #avgLatencyMs-cell="{ row }">
          <span class="font-mono text-xs text-muted tabular-nums">{{ formatLatency(row.original.avgLatencyMs) }}</span>
        </template>
      </VResourceTable>
    </div>
  </div>
</template>

<style scoped>
.usage-chart :deep(.ts-chart__grid) {
  stroke: var(--ui-border);
  stroke-dasharray: 3 4;
}

.usage-chart :deep(.ts-chart__axes line),
.usage-chart :deep(.ts-chart__rule-y) {
  visibility: hidden;
}

.usage-chart :deep(.ts-chart__axes text) {
  fill: var(--ui-text-muted);
  opacity: 1;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
</style>
