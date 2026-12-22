<script setup lang="ts">
import type { TeamDTO, UsageBreakdownRowDTO, UsageOverviewDTO, UsageTimePointDTO, VirtualKeyDTO } from '~/types/api'

defineOptions({ name: 'CloseAiUsagePage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const loading = ref(false)
const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const interval = ref<'1m' | '5m' | '15m' | '1h' | '1d'>('1h')
const filterTeamId = ref<number | undefined>(undefined)
const filterKeyId = ref<number | undefined>(undefined)
const filterModel = ref('')
const groupBy = ref<'key' | 'team' | 'model'>('key')

const teams = ref<TeamDTO[]>([])
const keys = ref<VirtualKeyDTO[]>([])
const overview = ref<UsageOverviewDTO | null>(null)
const points = ref<UsageTimePointDTO[]>([])
const breakdown = ref<UsageBreakdownRowDTO[]>([])

const groupTabs = computed(() => [
  { label: text('按 Virtual Key', 'By Virtual Key'), value: 'key', icon: 'i-lucide-key-round' },
  { label: text('按团队', 'By Team'), value: 'team', icon: 'i-lucide-users' },
  { label: text('按模型', 'By Model'), value: 'model', icon: 'i-lucide-cpu' }
])

const teamOptions = computed(() => [
  { label: text('全部团队', 'All Teams'), value: undefined },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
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

const tokenChartData = computed(() =>
  points.value.map(p => ({
    time: new Date(p.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', month: 'numeric', day: 'numeric' }),
    inputTokens: p.inputTokens,
    cachedTokens: p.cachedTokens,
    outputTokens: p.outputTokens
  }))
)

const throughputChartData = computed(() =>
  points.value.map(p => ({
    time: new Date(p.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', month: 'numeric', day: 'numeric' }),
    rpm: Number(p.rpm.toFixed(2)),
    rateLimited429: p.rateLimited429,
    errorRequests: p.errorRequests
  }))
)

const tokenCategories = computed(() => [
  { key: 'cachedTokens' as const, label: 'cached_tokens', color: '#10b981' },
  { key: 'inputTokens' as const, label: 'input_tokens', color: '#0ea5e9' },
  { key: 'outputTokens' as const, label: 'output_tokens', color: '#f59e0b' }
])

const throughputCategories = computed(() => [
  { key: 'rpm' as const, label: 'RPM', color: '#0ea5e9' },
  { key: 'rateLimited429' as const, label: '429 Rate Limited', color: '#f59e0b' },
  { key: 'errorRequests' as const, label: text('失败请求', 'Errors'), color: '#ef4444' }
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
      api.getUsageBreakdown({ ...common, groupBy: groupBy.value, limit: 100 })
    ])
    overview.value = ov
    points.value = ts.points || []
    breakdown.value = bd.items || []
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

onMounted(async () => {
  await loadMeta()
  await loadData()
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-2.5">
          <UIcon name="i-lucide-bar-chart-3" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('多维用量与 Token 缓存监控', 'Usage & Token Cache Analytics') }}</span>
        </div>
      </template>
      <template #right>
        <UButton size="xs" color="primary" icon="i-lucide-refresh-cw" :loading="loading" :label="text('刷新', 'Refresh')" @click="loadData" />
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <!-- Filters -->
        <div class="flex flex-wrap items-center gap-2">
          <USelect
            v-model="rangePreset"
            size="sm"
            :items="[
              { label: text('近 1 小时', 'Last 1h'), value: '1h' },
              { label: text('近 24 小时', 'Last 24h'), value: '24h' },
              { label: text('近 7 天', 'Last 7d'), value: '7d' },
              { label: text('近 30 天', 'Last 30d'), value: '30d' }
            ]"
            class="w-32"
          />
          <USelect
            v-model="interval"
            size="sm"
            :items="[
              { label: '1m', value: '1m' },
              { label: '5m', value: '5m' },
              { label: '15m', value: '15m' },
              { label: '1h', value: '1h' },
              { label: '1d', value: '1d' }
            ]"
            class="w-24"
            @update:model-value="loadData"
          />
          <USelect v-model="filterTeamId" size="sm" :items="teamOptions" class="w-48" @update:model-value="loadData" />
          <USelect v-model="filterKeyId" size="sm" :items="keyOptions" class="w-48" @update:model-value="loadData" />
          <UInput v-model="filterModel" size="sm" :placeholder="text('按模型筛选...', 'Filter by model...')" class="w-44" @keyup.enter="loadData" />
          <UButton size="sm" color="primary" variant="soft" :label="text('应用筛选', 'Apply')" @click="loadData" />
        </div>

        <!-- Explicit 3-Bucket Token Split Summary -->
        <div class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
          <VStatCard :label="text('新增输入 (input_tokens)', 'Input Tokens')" :value="formatTokens(overview?.summary.inputTokens)" icon="i-lucide-arrow-up-right" />
          <VStatCard :label="text('缓存命中 (cached_tokens)', 'Cached Tokens')" :value="formatTokens(overview?.summary.cachedTokens)" :description="`${text('命中率', 'Hit')} ${formatPercent(overview?.summary.cacheHitRate)}`" icon="i-lucide-zap" />
          <VStatCard :label="text('模型输出 (output_tokens)', 'Output Tokens')" :value="formatTokens(overview?.summary.outputTokens)" icon="i-lucide-arrow-down-left" />
          <VStatCard :label="text('总请求 / 成功', 'Requests / OK')" :value="`${overview?.summary.totalRequests || 0} / ${overview?.summary.successRequests || 0}`" :description="`429: ${overview?.summary.rateLimited429Requests || 0}`" icon="i-lucide-activity" />
          <VStatCard :label="text('总费用 (USD)', 'Total Cost')" :value="formatUsd(overview?.summary.totalCostUsd)" icon="i-lucide-dollar-sign" />
          <VStatCard :label="text('平均 / P95 延迟', 'Avg / P95 Latency')" :value="`${formatLatency(overview?.summary.avgLatencyMs)} / ${formatLatency(overview?.summary.p95LatencyMs)}`" icon="i-lucide-clock" />
        </div>

        <!-- Charts -->
        <div class="grid grid-cols-1 gap-4 xl:grid-cols-2">
          <VAnalyticsPanel
            :title="text('分时 Token 拆分（input / cached / output）', 'Token Breakdown Over Time')"
            :description="text('精准区分缓存命中 Token 与新增输入/输出 Token', 'Distinguish cached prompt tokens from uncached input & output')"
          >
            <UChart
              v-if="tokenChartData.length"
              type="bar"
              :data="tokenChartData"
              index="time"
              :categories="tokenCategories"
              stacked
              :height="250"
              :format="formatTokens"
            />
            <UEmpty v-else icon="i-lucide-bar-chart-3" :title="text('暂无分时数据', 'No time-series data')" />
          </VAnalyticsPanel>

          <VAnalyticsPanel
            :title="text('RPM 吞吐与 429 限流 / 错误趋势', 'RPM Throughput, 429 Rate Limits & Errors')"
            :description="text('实时监控突发限流与异常波动', 'Track throughput spikes, 429 rejections, and errors')"
          >
            <UChart
              v-if="throughputChartData.length"
              type="line"
              :data="throughputChartData"
              index="time"
              :categories="throughputCategories"
              curve="monotone"
              points
              :height="250"
            />
            <UEmpty v-else icon="i-lucide-line-chart" :title="text('暂无吞吐数据', 'No throughput data')" />
          </VAnalyticsPanel>
        </div>

        <!-- Multi-Dimensional Breakdown Table -->
        <UCard :ui="{ body: 'p-0' }">
          <template #header>
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="text-sm font-semibold">{{ text('多维用量明细排行', 'Multi-Dimensional Usage Breakdown') }}</span>
              <UTabs v-model="groupBy" :items="groupTabs" size="xs" variant="pill" :content="false" @update:model-value="loadData" />
            </div>
          </template>
          <div v-if="!breakdown.length && !loading" class="p-8">
            <UEmpty icon="i-lucide-table" :title="text('所选条件下暂无统计记录', 'No breakdown data in this range')" />
          </div>
          <div v-else class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="border-b border-default bg-elevated/50 text-muted">
                <tr>
                  <th class="px-4 py-2.5 font-medium">{{ text('维度对象', 'Dimension') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('请求数', 'Reqs') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('成功 / 失败', 'OK / Err') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">429</th>
                  <th class="px-3 py-2.5 font-medium text-right">input_tokens</th>
                  <th class="px-3 py-2.5 font-medium text-right">cached_tokens</th>
                  <th class="px-3 py-2.5 font-medium text-right">output_tokens</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('缓存命中率', 'Cache Hit') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('费用', 'Cost') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('平均延迟', 'Avg Latency') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-default">
                <tr v-for="row in breakdown" :key="row.key" class="hover:bg-elevated/40">
                  <td class="px-4 py-2.5">
                    <div class="font-medium">{{ row.label }}</div>
                    <div v-if="row.subLabel" class="text-[11px] text-muted">{{ row.subLabel }}</div>
                  </td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">{{ row.requests.toLocaleString() }}</td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">
                    <span class="text-success">{{ row.successRequests }}</span>
                    <span class="text-muted"> / </span>
                    <span :class="row.errorRequests > 0 ? 'text-error' : 'text-muted'">{{ row.errorRequests }}</span>
                  </td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums" :class="row.rateLimited429 > 0 ? 'font-semibold text-warning' : 'text-muted'">
                    {{ row.rateLimited429 }}
                  </td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">{{ row.inputTokens.toLocaleString() }}</td>
                  <td class="px-3 py-2.5 text-right font-mono text-success tabular-nums">{{ row.cachedTokens.toLocaleString() }}</td>
                  <td class="px-3 py-2.5 text-right font-mono text-primary tabular-nums">{{ row.outputTokens.toLocaleString() }}</td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">
                    <UBadge :color="row.cacheHitRate >= 0.7 ? 'success' : 'neutral'" variant="subtle" size="xs">
                      {{ formatPercent(row.cacheHitRate) }}
                    </UBadge>
                  </td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">{{ formatUsd(row.costUsd) }}</td>
                  <td class="px-3 py-2.5 text-right font-mono tabular-nums">{{ formatLatency(row.avgLatencyMs) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </UCard>
      </div>
    </VScrollArea>
  </div>
</template>
