<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import type { KpiStripItem } from '#v/components/data/KpiStrip.vue'
import type {
  AuditLogSummaryDTO,
  GatewayNodeDTO,
  UsageOverviewDTO,
  UsageTimePointDTO
} from '~/types/api'
import type { CloseAiNavLink } from '~/composables/useCloseAiNavigation'

const props = defineProps<{
  loading: boolean
  error: string
  rangePreset: '1h' | '24h' | '7d' | '30d'
  overview: UsageOverviewDTO | null
  points: UsageTimePointDTO[]
  nodes: GatewayNodeDTO[]
  recentLogs: AuditLogSummaryDTO[]
  shortcuts: CloseAiNavLink[]
}>()

const emit = defineEmits<{
  retry: []
}>()

const { text } = useLibraryLocale()

const chartType = ref<'area' | 'line' | 'bar'>('area')
const curve = ref<'monotone' | 'linear' | 'step'>('monotone')
const stacked = ref(true)
const points = ref(false)
const visibleSeries = ref<('cachedTokens' | 'inputTokens' | 'outputTokens')[]>(['cachedTokens', 'inputTokens', 'outputTokens'])
const selectedPointKey = ref<string | null>(null)
const distributionMode = ref<'model' | 'team' | 'key'>('model')
const selectedSlice = ref<string | null>(null)

watch(() => props.rangePreset, () => {
  selectedPointKey.value = null
})

function formatBucketLabel(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  if (props.rangePreset === '1h' || props.rangePreset === '24h') {
    return d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
  }
  return d.toLocaleDateString([], { month: 'numeric', day: 'numeric' })
}

const tokenChartData = computed(() =>
  props.points.map(p => ({
    label: formatBucketLabel(p.timestamp),
    timestamp: p.timestamp,
    cachedTokens: p.cachedTokens,
    inputTokens: p.inputTokens,
    outputTokens: p.outputTokens,
    totalTokens: p.totalTokens,
    cacheHitRate: p.cacheHitRate,
    requests: p.requests,
    costUsd: p.costUsd
  }))
)

const kpiItems = computed<KpiStripItem[]>(() => {
  const s = props.overview?.summary
  const okRate = s && s.totalRequests > 0
    ? `${((s.successRequests / s.totalRequests) * 100).toFixed(1)}%`
    : undefined
  return [
    {
      key: 'tokens',
      label: text('总 Token 消耗', 'Total Tokens'),
      icon: 'i-lucide-coins',
      value: props.loading && !s ? '—' : formatTokens(s?.totalTokens),
      hint: `In ${formatTokens(s?.inputTokens)} · Cache ${formatTokens(s?.cachedTokens)} · Out ${formatTokens(s?.outputTokens)}`,
      sparkline: props.points.map(p => p.totalTokens),
      sparklineColor: 'primary'
    },
    {
      key: 'cacheHit',
      label: text('上下文缓存命中率', 'Prompt Cache Hit Rate'),
      icon: 'i-lucide-zap',
      value: props.loading && !s ? '—' : formatPercent(s?.cacheHitRate),
      delta: s?.cachedTokens ? formatTokens(s.cachedTokens) : undefined,
      trend: (s?.cacheHitRate ?? 0) >= 0.5 ? 'up' : 'flat',
      hint: text('命中缓存 / 总提示词输入 Token', 'Cached read / total prompt tokens'),
      sparkline: props.points.map(p => Math.round((p.cacheHitRate || 0) * 100)),
      sparklineColor: 'success'
    },
    {
      key: 'requests',
      label: text('总推理请求数', 'Inference Requests'),
      icon: 'i-lucide-activity',
      value: props.loading && !s ? '—' : (s?.totalRequests || 0).toLocaleString(),
      delta: okRate,
      trend: (s?.errorRequests || 0) > 0 ? 'down' : 'up',
      hint: `${text('成功', 'OK')} ${s?.successRequests || 0} · 429: ${s?.rateLimited429Requests || 0} · ${text('失败', 'Err')} ${s?.errorRequests || 0}`,
      sparkline: props.points.map(p => p.requests),
      sparklineColor: 'primary'
    },
    {
      key: 'costLatency',
      label: text('累计费用与 P95 延迟', 'Total Cost & P95 Latency'),
      icon: 'i-lucide-gauge',
      value: props.loading && !s ? '—' : formatUsd(s?.totalCostUsd),
      delta: s ? `P95 ${formatLatency(s.p95LatencyMs)}` : undefined,
      trend: 'flat',
      hint: `Avg ${formatLatency(s?.avgLatencyMs)} · RPM ${(s?.avgRpm || 0).toFixed(1)} · TPM ${formatTokens(s?.avgTpm)}`,
      sparkline: props.points.map(p => p.costUsd),
      sparklineColor: 'warning'
    }
  ]
})

const allSeriesMeta = computed(() => [
  { key: 'cachedTokens' as const, label: text('缓存命中 (cached)', 'Cached'), color: 'success' },
  { key: 'inputTokens' as const, label: text('新增输入 (input)', 'Input'), color: 'primary' },
  { key: 'outputTokens' as const, label: text('模型输出 (output)', 'Output'), color: 'warning' }
])

const activeCategories = computed(() =>
  allSeriesMeta.value.filter(item => visibleSeries.value.includes(item.key))
)

function toggleSeries(key: 'cachedTokens' | 'inputTokens' | 'outputTokens') {
  const current = visibleSeries.value
  if (current.includes(key)) {
    if (current.length <= 1) return
    visibleSeries.value = current.filter(k => k !== key)
  } else {
    visibleSeries.value = [...current, key]
  }
}

const chartTypeItems = computed(() => [
  { value: 'area', icon: 'i-lucide-chart-area', label: text('面积', 'Area') },
  { value: 'line', icon: 'i-lucide-chart-line', label: text('折线', 'Line') },
  { value: 'bar', icon: 'i-lucide-chart-column', label: text('柱状', 'Bar') }
])

const curveItems = computed(() => [
  { value: 'monotone', label: text('平滑', 'Smooth') },
  { value: 'linear', label: text('折线', 'Linear') },
  { value: 'step', label: text('阶梯', 'Step') }
])

function setChartType(value: unknown) {
  if (value === 'area' || value === 'line' || value === 'bar') chartType.value = value
}

function setCurve(value: unknown) {
  if (value === 'monotone' || value === 'linear' || value === 'step') curve.value = value
}

const selectedRow = computed(() =>
  selectedPointKey.value
    ? tokenChartData.value.find(r => r.label === selectedPointKey.value) ?? null
    : null
)

function handleMainChartSelect(point: { datum?: Record<string, any> } | null) {
  const key = point?.datum?.x ? String(point.datum.x) : null
  selectedPointKey.value = key && key === selectedPointKey.value ? null : key
}

function resolveBucketCacheRate(label?: string): string | null {
  if (!label) return null
  const found = tokenChartData.value.find(item => item.label === label)
  return found ? formatPercent(found.cacheHitRate) : null
}

const donutColors = ['var(--ui-primary)', 'var(--ui-info)', 'var(--ui-warning)', 'var(--ui-success)', 'var(--ui-text-highlighted)']

const activeDonutData = computed(() => {
  const rows = distributionMode.value === 'model'
    ? (props.overview?.modelDistribution || [])
    : distributionMode.value === 'team'
      ? (props.overview?.teamDistribution || [])
      : (props.overview?.topKeys || [])
  return rows
    .slice(0, 5)
    .map(row => ({
      name: row.label,
      value: distributionMode.value === 'model' ? row.requests : row.totalTokens
    }))
    .filter(item => item.value > 0)
})

const activeBreakdownItems = computed(() =>
  activeDonutData.value.map((item, i) => ({
    label: item.name,
    value: item.value,
    color: donutColors[i % donutColors.length]
  }))
)

const focusedSliceItem = computed(() =>
  selectedSlice.value
    ? activeDonutData.value.find(item => item.name === selectedSlice.value) ?? null
    : null
)

function handleDonutSelect(point: { datum?: Record<string, any> } | null) {
  const sliceName = point?.datum?.name ? String(point.datum.name) : null
  selectedSlice.value = sliceName && sliceName === selectedSlice.value ? null : sliceName
}

const formatDonutValue = (val: number) =>
  distributionMode.value === 'model' ? val.toLocaleString() : formatTokens(val)

const recentColumns = computed<TableColumn<AuditLogSummaryDTO>[]>(() => [
  { accessorKey: 'keyAlias', header: text('Key / 团队', 'Key / Team') },
  { accessorKey: 'model', header: text('模型', 'Model') },
  { accessorKey: 'status', header: text('状态 / 延迟', 'Status / Latency') },
  { accessorKey: 'totalTokens', header: text('Tokens (In / Cache / Out)', 'Tokens'), meta: { class: { th: 'text-end', td: 'text-end' } } },
  { accessorKey: 'costUsd', header: text('费用', 'Cost'), meta: { class: { th: 'text-end', td: 'text-end' } } }
])

const healthyNodeCount = computed(() => props.nodes.filter(n => n.healthStatus === 'healthy').length)
const unhealthyNodeCount = computed(() => props.nodes.filter(n => n.healthStatus === 'unhealthy').length)
</script>

<template>
  <div class="dashboard-page flex-1">
    <UAlert
      v-if="error"
      color="error"
      variant="soft"
      icon="i-lucide-circle-alert"
      :title="error"
      :actions="[{ label: text('重试', 'Retry'), onClick: () => emit('retry') }]"
    />

    <!-- Row 1: Unified KPI Strip -->
    <VKpiStrip
      :items="kpiItems"
      :columns="4"
      :loading="loading && !overview"
    />

    <!-- Row 2: Hero Multi-Series Token Split + Distribution Donut -->
    <div class="grid items-stretch gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
      <VAnalyticsPanel
        :title="text('Token 三分项消费趋势（缓存命中 / 新增输入 / 模型输出）', 'Token Split Trend (Cached / Input / Output)')"
        :description="text('精准拆解 130k–200k 长上下文与 Prompt Cache 命中收益，支持形态切换与点击锁点查看。', 'Granular tracking for long-context & prompt cache efficiency with chart modes and point inspection.')"
      >
        <template #actions>
          <UPopover :content="{ align: 'end', sideOffset: 6 }">
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-settings-2"
              :label="text('图表设置', 'Display')"
            />
            <template #content>
              <div class="w-64 space-y-3.5 p-3.5">
                <div>
                  <p class="mb-1.5 text-xs font-medium text-muted">
                    {{ text('图表形态', 'Chart type') }}
                  </p>
                  <UToggleGroup
                    :model-value="chartType"
                    :items="chartTypeItems"
                    size="xs"
                    color="neutral"
                    active-color="neutral"
                    active-variant="outline"
                    class="w-full justify-between gap-0.5 rounded-md bg-muted p-0.5"
                    @update:model-value="setChartType"
                  />
                </div>
                <div v-if="chartType !== 'bar'">
                  <p class="mb-1.5 text-xs font-medium text-muted">
                    {{ text('曲线插值', 'Curve interpolation') }}
                  </p>
                  <UToggleGroup
                    :model-value="curve"
                    :items="curveItems"
                    size="xs"
                    color="neutral"
                    active-color="neutral"
                    active-variant="outline"
                    class="w-full justify-between gap-0.5 rounded-md bg-muted p-0.5"
                    @update:model-value="setCurve"
                  />
                </div>
                <div class="flex items-center justify-between border-t border-default pt-3">
                  <span class="text-xs font-medium text-highlighted">
                    {{ chartType !== 'line' ? text('堆叠显示', 'Stacked series') : text('显示数据点', 'Show data points') }}
                  </span>
                  <USwitch v-if="chartType !== 'line'" v-model="stacked" size="xs" />
                  <USwitch v-else v-model="points" size="xs" />
                </div>
              </div>
            </template>
          </UPopover>

          <UButton
            to="/usage"
            size="xs"
            color="neutral"
            variant="ghost"
            trailing-icon="i-lucide-arrow-up-right"
            :label="text('深度分析', 'Drill down')"
          />
        </template>

        <div class="flex flex-wrap items-center justify-between gap-2 border-t border-default bg-muted/20 px-5 py-2 sm:px-6">
          <div class="flex flex-wrap items-center gap-1.5">
            <button
              v-for="item in allSeriesMeta"
              :key="item.key"
              type="button"
              class="inline-flex cursor-pointer items-center gap-1.5 rounded-md border px-2 py-1 text-xs font-medium transition-colors"
              :class="visibleSeries.includes(item.key)
                ? 'border-default bg-default text-highlighted shadow-2xs'
                : 'border-transparent bg-transparent text-muted opacity-55 hover:opacity-85'"
              @click="toggleSeries(item.key)"
            >
              <span
                class="size-2 rounded-full"
                :class="item.color === 'success' ? 'bg-success' : item.color === 'primary' ? 'bg-primary' : 'bg-warning'"
              />
              <span>{{ item.label }}</span>
            </button>
          </div>
          <span class="text-[11px] text-muted">
            {{ text('点击图表时间桶固定查看明细', 'Click a time bucket to inspect') }}
          </span>
        </div>

        <div class="px-5 pt-4 pb-5 sm:px-6">
          <USkeleton v-if="loading && !tokenChartData.length" class="h-[300px]" />
          <UChart
            v-else-if="tokenChartData.length"
            :type="chartType"
            :data="tokenChartData"
            index="label"
            :categories="activeCategories"
            :stacked="stacked"
            :curve="curve"
            :points="points"
            :legend="false"
            :height="300"
            class="gateway-chart"
            :format="formatTokens"
            @select="handleMainChartSelect"
          >
            <template #tooltip="{ title, rows }">
              <div class="min-w-44 rounded-lg border border-default bg-default px-3 py-2 text-xs shadow-md">
                <div class="mb-1.5 flex items-center justify-between gap-3 border-b border-default pb-1">
                  <span class="font-semibold text-highlighted tabular-nums">{{ title }}</span>
                  <span v-if="resolveBucketCacheRate(title)" class="text-[11px] text-success tabular-nums">
                    {{ text('缓存率', 'Hit') }} {{ resolveBucketCacheRate(title) }}
                  </span>
                </div>
                <div class="space-y-1">
                  <div v-for="r in rows" :key="r.label" class="flex items-center justify-between gap-4">
                    <span class="flex items-center gap-1.5 text-muted">
                      <span class="size-2 rounded-full" :style="{ backgroundColor: r.color || 'var(--ui-primary)' }" />
                      <span>{{ r.label }}</span>
                    </span>
                    <span class="font-semibold text-highlighted tabular-nums">{{ r.value }}</span>
                  </div>
                </div>
              </div>
            </template>
          </UChart>
          <div v-else class="py-12">
            <UEmpty
              icon="i-lucide-bar-chart-3"
              :title="text('所选时间段暂无推理流量', 'No inference traffic in this range')"
              :description="text('通过任意 Virtual Key 发起推理后，分时 Token 拆解趋势将自动呈现。', 'Time-series token metrics appear automatically once requests hit Bifrost.')"
            />
          </div>
        </div>

        <template v-if="selectedRow" #footer>
          <div class="flex flex-wrap items-center justify-between gap-3" aria-live="polite">
            <div class="flex flex-wrap items-center gap-4 tabular-nums">
              <span class="font-semibold text-highlighted">{{ selectedRow.label }}</span>
              <span>{{ text('缓存', 'Cached') }}: <strong class="text-success">{{ formatTokens(selectedRow.cachedTokens) }}</strong></span>
              <span>{{ text('新增输入', 'Input') }}: <strong class="text-highlighted">{{ formatTokens(selectedRow.inputTokens) }}</strong></span>
              <span>{{ text('输出', 'Output') }}: <strong class="text-highlighted">{{ formatTokens(selectedRow.outputTokens) }}</strong></span>
              <span>{{ text('请求', 'Reqs') }}: <strong class="text-highlighted">{{ selectedRow.requests }}</strong></span>
              <span>{{ text('费用', 'Cost') }}: <strong class="text-highlighted">{{ formatUsd(selectedRow.costUsd) }}</strong></span>
            </div>
            <UButton
              size="xs"
              color="neutral"
              variant="ghost"
              icon="i-lucide-x"
              :label="text('清除选中', 'Clear')"
              @click="selectedPointKey = null"
            />
          </div>
        </template>
      </VAnalyticsPanel>

      <VAnalyticsPanel
        :title="text('算力结构分布', 'Consumption Breakdown')"
        :description="distributionMode === 'model'
          ? text('按模型请求量占比', 'Share by model request count')
          : distributionMode === 'team'
            ? text('按团队总 Token 消耗占比', 'Share by team total tokens')
            : text('按 TOP Virtual Key 消耗占比', 'Share by top Virtual Keys')"
      >
        <template #actions>
          <UToggleGroup
            :model-value="distributionMode"
            :items="[
              { value: 'model', label: text('模型', 'Model') },
              { value: 'team', label: text('团队', 'Team') },
              { value: 'key', label: 'Key' }
            ]"
            size="xs"
            color="neutral"
            active-color="neutral"
            active-variant="outline"
            class="gap-0.5 rounded-md bg-muted p-0.5"
            @update:model-value="(v) => { if (v === 'model' || v === 'team' || v === 'key') { distributionMode = v; selectedSlice = null } }"
          />
        </template>

        <USkeleton v-if="loading && !overview" class="mx-6 mb-6 h-72" />
        <template v-else>
          <div v-if="activeDonutData.length" class="px-5 pt-2 sm:px-6">
            <UChart
              type="donut"
              :data="activeDonutData"
              index="name"
              :categories="['value']"
              :height="196"
              :thickness="18"
              :legend="false"
              :colors="['primary', 'info', 'warning', 'success', 'neutral']"
              :format="formatDonutValue"
              @select="handleDonutSelect"
            >
              <template #center>
                <div class="text-center">
                  <template v-if="focusedSliceItem">
                    <p class="max-w-28 truncate text-xs font-medium text-muted">
                      {{ focusedSliceItem.name }}
                    </p>
                    <p class="mt-0.5 text-lg font-semibold text-highlighted tabular-nums">
                      {{ formatDonutValue(focusedSliceItem.value) }}
                    </p>
                  </template>
                  <template v-else>
                    <p class="text-3xl font-semibold text-highlighted tabular-nums">
                      {{ activeDonutData.length }}
                    </p>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ distributionMode === 'model' ? text('活跃模型', 'Models') : distributionMode === 'team' ? text('活跃团队', 'Teams') : text('TOP Keys', 'Top Keys') }}
                    </p>
                  </template>
                </div>
              </template>
            </UChart>
          </div>

          <VBreakdownList
            v-if="activeBreakdownItems.length"
            class="px-5 pt-4 pb-5 sm:px-6"
            :items="activeBreakdownItems"
            :format="formatDonutValue"
            :label="text('构成排行', 'Breakdown ranking')"
          />
          <p v-else class="px-6 py-16 text-center text-xs text-muted">
            {{ text('所选范围暂无分布数据', 'No distribution data in selected range') }}
          </p>
        </template>
      </VAnalyticsPanel>
    </div>

    <!-- Row 3: Live Recent Requests + Cluster Health & Quick Navigation -->
    <div class="grid items-stretch gap-5 xl:grid-cols-[minmax(0,1fr)_340px]">
      <VAnalyticsPanel
        :title="text('最近推理审计摘要', 'Recent Inference Activity')"
        :description="text('来自 Bifrost 实时日志流，点击任意记录前往审计日志查看完整报文。', 'Live metadata stream from Bifrost logs; open Audit Logs for full payloads.')"
      >
        <template #actions>
          <UButton
            to="/logs"
            size="xs"
            color="neutral"
            variant="ghost"
            trailing-icon="i-lucide-arrow-up-right"
            :label="text('全部审计日志', 'All audit logs')"
          />
        </template>

        <UTable
          v-if="recentLogs.length || loading"
          :data="recentLogs"
          :columns="recentColumns"
          :loading="loading && !recentLogs.length"
          :ui="{
            thead: 'divide-y-0',
            tbody: 'divide-y-0',
            th: 'px-5 h-9 border-y border-default text-xs font-medium text-muted whitespace-nowrap sm:px-6',
            td: 'px-5 py-3 border-b border-default text-xs group-last:border-b-0 sm:px-6',
            tr: 'group cursor-pointer hover:bg-muted/50'
          }"
          @select="() => navigateTo('/logs')"
        >
          <template #keyAlias-cell="{ row }">
            <p class="font-medium whitespace-nowrap text-highlighted">
              {{ row.original.keyAlias || row.original.externalVkId || '—' }}
            </p>
            <p class="mt-0.5 text-[11px] text-muted">
              {{ row.original.teamName || '—' }} · {{ formatTime(row.original.timestamp) }}
            </p>
          </template>
          <template #model-cell="{ row }">
            <div class="flex items-center gap-1.5">
              <span class="font-mono font-medium text-highlighted">{{ row.original.model }}</span>
              <UBadge v-if="row.original.stream" color="info" variant="subtle" size="xs">SSE</UBadge>
            </div>
            <p class="mt-0.5 text-[11px] text-muted">{{ row.original.provider }}</p>
          </template>
          <template #status-cell="{ row }">
            <div class="flex items-center gap-1.5">
              <UBadge
                :color="row.original.status === 'success' ? 'success' : 'error'"
                variant="subtle"
                size="xs"
              >
                {{ row.original.status }}
              </UBadge>
              <span class="font-mono text-muted tabular-nums">{{ formatLatency(row.original.latencyMs) }}</span>
            </div>
          </template>
          <template #totalTokens-cell="{ row }">
            <div class="font-mono tabular-nums">
              <span>{{ formatTokens(row.original.inputTokens) }}</span>
              <span class="text-dimmed"> / </span>
              <span class="text-success">{{ formatTokens(row.original.cachedTokens) }}</span>
              <span class="text-dimmed"> / </span>
              <span class="text-primary">{{ formatTokens(row.original.outputTokens) }}</span>
            </div>
            <div class="text-[10px] text-muted tabular-nums">
              {{ text('命中', 'Hit') }} {{ formatPercent(row.original.cacheHitRate) }}
            </div>
          </template>
          <template #costUsd-cell="{ row }">
            <span class="font-mono font-medium text-highlighted tabular-nums">{{ formatUsd(row.original.costUsd) }}</span>
          </template>
        </UTable>

        <div v-else class="border-t border-default py-12">
          <UEmpty
            icon="i-lucide-scroll-text"
            :title="text('暂无近期推理日志', 'No recent audit records')"
            :description="text('发起推理调用后将在此展示摘要与 Token 拆分。', 'Summaries and token splits will appear here after inference calls.')"
          />
        </div>
      </VAnalyticsPanel>

      <div class="space-y-5">
        <VAnalyticsPanel :title="text('Bifrost 集群健康态', 'Bifrost Node Health')">
          <template #actions>
            <UButton
              to="/nodes"
              size="xs"
              color="neutral"
              variant="ghost"
              trailing-icon="i-lucide-arrow-up-right"
              :label="text('管理节点', 'Nodes')"
            />
          </template>

          <dl class="grid grid-cols-3 divide-x divide-default border-y border-default bg-muted/20 text-center">
            <div class="px-3 py-2.5">
              <dt class="text-[11px] text-muted">{{ text('健康', 'Healthy') }}</dt>
              <dd class="mt-0.5 font-mono text-base font-semibold text-success tabular-nums">{{ healthyNodeCount }}</dd>
            </div>
            <div class="px-3 py-2.5">
              <dt class="text-[11px] text-muted">{{ text('异常', 'Unhealthy') }}</dt>
              <dd class="mt-0.5 font-mono text-base font-semibold tabular-nums" :class="unhealthyNodeCount > 0 ? 'text-error' : 'text-highlighted'">
                {{ unhealthyNodeCount }}
              </dd>
            </div>
            <div class="px-3 py-2.5">
              <dt class="text-[11px] text-muted">{{ text('总节点', 'Total') }}</dt>
              <dd class="mt-0.5 font-mono text-base font-semibold text-highlighted tabular-nums">{{ nodes.length }}</dd>
            </div>
          </dl>

          <div v-if="nodes.length" class="divide-y divide-default">
            <NuxtLink
              v-for="n in nodes.slice(0, 4)"
              :key="n.id"
              to="/nodes"
              class="flex items-center justify-between gap-2 px-5 py-2.5 text-xs hover:bg-muted/40 sm:px-6"
            >
              <div class="min-w-0">
                <div class="flex items-center gap-1.5">
                  <span
                    class="size-2 shrink-0 rounded-full"
                    :class="n.healthStatus === 'healthy' ? 'bg-success' : n.healthStatus === 'unhealthy' ? 'bg-error' : 'bg-warning'"
                  />
                  <span class="truncate font-medium text-highlighted">{{ n.name }}</span>
                  <UBadge v-if="n.isPrimary" color="primary" variant="soft" size="xs">Primary</UBadge>
                </div>
                <p class="mt-0.5 truncate font-mono text-[11px] text-muted">{{ n.baseUrl }}</p>
              </div>
              <span class="shrink-0 font-mono text-[11px] text-muted tabular-nums">
                {{ n.syncedKeyCount }} Keys
              </span>
            </NuxtLink>
          </div>
          <p v-else class="px-5 py-6 text-center text-xs text-muted">
            {{ text('尚未注册网关节点', 'No gateway nodes registered') }}
          </p>
        </VAnalyticsPanel>

        <VAnalyticsPanel :title="text('工作区入口', 'Workspace')">
          <nav :aria-label="text('工作区快捷入口', 'Workspace shortcuts')" class="divide-y divide-default border-t border-default">
            <NuxtLink
              v-for="item in shortcuts.slice(0, 6)"
              :key="item.to"
              :to="item.to"
              class="group flex items-center gap-3 px-5 py-3 hover:bg-muted/50 sm:px-6"
            >
              <span class="flex size-8 shrink-0 items-center justify-center rounded-md bg-muted text-muted transition-colors group-hover:bg-primary/10 group-hover:text-primary">
                <UIcon :name="item.icon" class="size-4" />
              </span>
              <div class="min-w-0 flex-1">
                <p class="truncate text-sm font-medium text-highlighted">{{ item.label }}</p>
                <p class="truncate text-xs text-muted">{{ item.desc }}</p>
              </div>
              <UIcon name="i-lucide-arrow-up-right" class="size-3.5 shrink-0 text-dimmed group-hover:text-default" />
            </NuxtLink>
          </nav>
        </VAnalyticsPanel>
      </div>
    </div>
  </div>
</template>

<style scoped>
.gateway-chart :deep(.ts-chart__grid) {
  stroke: var(--ui-border);
  stroke-dasharray: 3 4;
}

.gateway-chart :deep(.ts-chart__axes line),
.gateway-chart :deep(.ts-chart__rule-y) {
  visibility: hidden;
}

.gateway-chart :deep(.ts-chart__axes text) {
  fill: var(--ui-text-muted);
  opacity: 1;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
</style>
