<script setup lang="ts">
import type { KpiStripItem } from '#v/components/data/KpiStrip.vue'
import type { GatewayNodeDTO, UsageOverviewDTO, UsageTimePointDTO } from '~/types/api'

defineOptions({ name: 'CloseAiOverviewPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const loading = ref(false)
const overview = ref<UsageOverviewDTO | null>(null)
const points = ref<UsageTimePointDTO[]>([])
const nodes = ref<GatewayNodeDTO[]>([])

function computeRange(): { startTime: string, endTime: string, interval: '5m' | '1h' | '1d' } {
  const now = new Date()
  if (rangePreset.value === '1h') {
    return { startTime: new Date(now.getTime() - 3600 * 1000).toISOString(), endTime: now.toISOString(), interval: '5m' }
  }
  if (rangePreset.value === '7d') {
    return { startTime: new Date(now.getTime() - 7 * 24 * 3600 * 1000).toISOString(), endTime: now.toISOString(), interval: '1d' }
  }
  if (rangePreset.value === '30d') {
    return { startTime: new Date(now.getTime() - 30 * 24 * 3600 * 1000).toISOString(), endTime: now.toISOString(), interval: '1d' }
  }
  return { startTime: new Date(now.getTime() - 24 * 3600 * 1000).toISOString(), endTime: now.toISOString(), interval: '1h' }
}

const kpiItems = computed<KpiStripItem[]>(() => {
  const s = overview.value?.summary
  return [
    {
      key: 'requests',
      label: text('总请求数', 'Total Requests'),
      value: (s?.totalRequests || 0).toLocaleString(),
      hint: `${text('成功', 'OK')} ${s?.successRequests || 0} · 429: ${s?.rateLimited429Requests || 0}`,
      icon: 'i-lucide-activity',
      sparkline: points.value.map(p => p.requests),
      sparklineColor: 'primary'
    },
    {
      key: 'cacheHit',
      label: text('上下文缓存命中率', 'Prompt Cache Hit Rate'),
      value: formatPercent(s?.cacheHitRate),
      hint: `${text('缓存', 'Cached')} ${formatTokens(s?.cachedTokens)} / ${text('输入', 'In')} ${formatTokens((s?.inputTokens || 0) + (s?.cachedTokens || 0))}`,
      icon: 'i-lucide-zap',
      sparkline: points.value.map(p => Math.round((p.cacheHitRate || 0) * 100)),
      sparklineColor: 'success'
    },
    {
      key: 'tokens',
      label: text('总 Token 消耗', 'Total Tokens'),
      value: formatTokens(s?.totalTokens),
      hint: `In ${formatTokens(s?.inputTokens)} · Cache ${formatTokens(s?.cachedTokens)} · Out ${formatTokens(s?.outputTokens)}`,
      icon: 'i-lucide-coins',
      sparkline: points.value.map(p => p.totalTokens),
      sparklineColor: 'primary'
    },
    {
      key: 'cost',
      label: text('累计费用', 'Total Cost'),
      value: formatUsd(s?.totalCostUsd),
      hint: `TPM ${formatTokens(s?.avgTpm)} · RPM ${(s?.avgRpm || 0).toFixed(1)}`,
      icon: 'i-lucide-dollar-sign',
      sparkline: points.value.map(p => p.costUsd),
      sparklineColor: 'warning'
    },
    {
      key: 'latency',
      label: text('平均 / P95 延迟', 'Avg / P95 Latency'),
      value: `${formatLatency(s?.avgLatencyMs)} / ${formatLatency(s?.p95LatencyMs)}`,
      hint: `${text('失败', 'Errors')}: ${s?.errorRequests || 0}`,
      icon: 'i-lucide-gauge',
      sparkline: points.value.map(p => p.avgLatencyMs),
      sparklineColor: 'neutral'
    }
  ]
})

const tokenChartData = computed(() =>
  points.value.map(p => ({
    time: new Date(p.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', month: 'numeric', day: 'numeric' }),
    inputTokens: p.inputTokens,
    cachedTokens: p.cachedTokens,
    outputTokens: p.outputTokens
  }))
)

const tokenChartCategories = computed(() => [
  { key: 'cachedTokens' as const, label: text('缓存命中 (cached_tokens)', 'Cached Tokens'), color: '#10b981' },
  { key: 'inputTokens' as const, label: text('新增输入 (input_tokens)', 'Input Tokens'), color: '#0ea5e9' },
  { key: 'outputTokens' as const, label: text('模型输出 (output_tokens)', 'Output Tokens'), color: '#f59e0b' }
])

const topKeyBreakdown = computed(() =>
  (overview.value?.topKeys || []).slice(0, 6).map(row => ({
    label: row.label,
    value: row.totalTokens
  }))
)

const modelBreakdown = computed(() =>
  (overview.value?.modelDistribution || []).slice(0, 6).map(row => ({
    label: row.label,
    value: row.requests
  }))
)

const teamBreakdown = computed(() =>
  (overview.value?.teamDistribution || []).slice(0, 6).map(row => ({
    label: row.label,
    value: row.totalTokens
  }))
)

async function loadDashboard() {
  loading.value = true
  try {
    const { startTime, endTime, interval } = computeRange()
    const [ov, ts, nd] = await Promise.all([
      api.getUsageOverview({ startTime, endTime }),
      api.getUsageTimeseries({ startTime, endTime, interval }),
      api.listNodes()
    ])
    overview.value = ov
    points.value = ts.points || []
    nodes.value = nd.items || []
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

onMounted(loadDashboard)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-2.5">
          <UIcon name="i-lucide-layout-dashboard" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('算力网关概览大盘', 'Compute Gateway Overview') }}</span>
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <USelect
            v-model="rangePreset"
            size="xs"
            :items="[
              { label: text('近 1 小时', 'Last 1h'), value: '1h' },
              { label: text('近 24 小时', 'Last 24h'), value: '24h' },
              { label: text('近 7 天', 'Last 7d'), value: '7d' },
              { label: text('近 30 天', 'Last 30d'), value: '30d' }
            ]"
            class="w-32"
            @update:model-value="loadDashboard"
          />
          <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :loading="loading" @click="loadDashboard" />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="dashboard-page space-y-4 p-4">
        <VKpiStrip :items="kpiItems" :columns="5" :loading="loading" />

        <!-- Token Split Trend & Multi-Node Health -->
        <div class="grid grid-cols-1 gap-4 xl:grid-cols-3">
          <VAnalyticsPanel
            class="xl:col-span-2"
            :title="text('Token 分项消费趋势（新增输入 / 缓存命中 / 模型输出）', 'Token Usage Split (Input / Cached / Output)')"
            :description="text('针对 130k–200k 长上下文与高缓存命中场景精确拆解', 'Split tracking tailored for 130k–200k long-context & high cache-hit workloads')"
          >
            <template #actions>
              <UButton size="xs" color="neutral" variant="ghost" to="/usage" trailing-icon="i-lucide-arrow-right" :label="text('深度下钻', 'Drill Down')" />
            </template>
            <div v-if="tokenChartData.length" class="pt-2">
              <UChart
                type="area"
                :data="tokenChartData"
                index="time"
                :categories="tokenChartCategories"
                stacked
                curve="monotone"
                :height="260"
                :format="formatTokens"
              />
            </div>
            <UEmpty
              v-else
              icon="i-lucide-bar-chart-3"
              :title="text('所选时间段暂无流量', 'No traffic in selected range')"
              :description="text('当 Virtual Key 通过 Bifrost 发起推理后，分时 Token 趋势将自动呈现', 'Time-series token metrics appear automatically once requests hit Bifrost')"
            />
          </VAnalyticsPanel>

          <UCard>
            <template #header>
              <div class="flex items-center justify-between">
                <span class="text-sm font-semibold">{{ text('Bifrost 多节点健康态', 'Bifrost Node Health') }}</span>
                <UButton size="xs" color="neutral" variant="ghost" to="/nodes" :label="text('管理节点', 'Manage')" />
              </div>
            </template>
            <div class="space-y-3">
              <div class="grid grid-cols-3 gap-2 text-center text-xs">
                <div class="rounded-md bg-elevated p-2">
                  <div class="text-muted">{{ text('健康', 'Healthy') }}</div>
                  <div class="mt-0.5 text-lg font-semibold text-success tabular-nums">{{ overview?.nodeHealth.healthy || 0 }}</div>
                </div>
                <div class="rounded-md bg-elevated p-2">
                  <div class="text-muted">{{ text('异常', 'Unhealthy') }}</div>
                  <div class="mt-0.5 text-lg font-semibold tabular-nums" :class="(overview?.nodeHealth.unhealthy || 0) > 0 ? 'text-error' : ''">
                    {{ overview?.nodeHealth.unhealthy || 0 }}
                  </div>
                </div>
                <div class="rounded-md bg-elevated p-2">
                  <div class="text-muted">{{ text('总节点', 'Total') }}</div>
                  <div class="mt-0.5 text-lg font-semibold tabular-nums">{{ overview?.nodeHealth.total || nodes.length }}</div>
                </div>
              </div>

              <div v-if="nodes.length" class="space-y-2">
                <div v-for="n in nodes" :key="n.id" class="flex items-center justify-between rounded-md border border-default px-3 py-2 text-xs">
                  <div class="min-w-0">
                    <div class="flex items-center gap-1.5 font-medium">
                      <span class="truncate">{{ n.name }}</span>
                      <UBadge v-if="n.isPrimary" color="primary" variant="soft" size="xs">Primary</UBadge>
                    </div>
                    <div class="truncate font-mono text-[11px] text-muted">{{ n.baseUrl }}</div>
                  </div>
                  <UBadge
                    :color="n.healthStatus === 'healthy' ? 'success' : n.healthStatus === 'unhealthy' ? 'error' : 'warning'"
                    variant="subtle"
                    size="xs"
                  >
                    {{ n.healthStatus }}
                  </UBadge>
                </div>
              </div>
              <p v-else class="text-xs text-muted">{{ text('暂无注册网关节点', 'No gateway nodes registered') }}</p>
            </div>
          </UCard>
        </div>

        <!-- Top Keys / Model Distribution / Team Distribution -->
        <div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-sm font-semibold">
                <span>{{ text('TOP Virtual Key (Tokens)', 'Top Virtual Keys (Tokens)') }}</span>
                <UButton size="xs" color="neutral" variant="ghost" to="/keys" :label="text('全部 Key', 'Keys')" />
              </div>
            </template>
            <VBreakdownList
              v-if="topKeyBreakdown.length"
              :items="topKeyBreakdown"
              :label="text('Tokens', 'Tokens')"
              :format="formatTokens"
            />
            <p v-else class="py-6 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
          </UCard>

          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-sm font-semibold">
                <span>{{ text('模型调用分布 (Requests)', 'Model Distribution (Requests)') }}</span>
                <UButton size="xs" color="neutral" variant="ghost" to="/models" :label="text('模型目录', 'Models')" />
              </div>
            </template>
            <VBreakdownList
              v-if="modelBreakdown.length"
              :items="modelBreakdown"
              :label="text('请求数', 'Requests')"
              :format="v => v.toLocaleString()"
            />
            <p v-else class="py-6 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
          </UCard>

          <UCard>
            <template #header>
              <div class="flex items-center justify-between text-sm font-semibold">
                <span>{{ text('团队算力分布 (Tokens)', 'Team Consumption (Tokens)') }}</span>
                <UButton size="xs" color="neutral" variant="ghost" to="/teams" :label="text('团队管理', 'Teams')" />
              </div>
            </template>
            <VBreakdownList
              v-if="teamBreakdown.length"
              :items="teamBreakdown"
              :label="text('Tokens', 'Tokens')"
              :format="formatTokens"
            />
            <p v-else class="py-6 text-center text-xs text-muted">{{ text('暂无数据', 'No data') }}</p>
          </UCard>
        </div>
      </div>
    </VScrollArea>
  </div>
</template>
