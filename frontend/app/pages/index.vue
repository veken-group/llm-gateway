<script setup lang="ts">
import type { NavigationMenuItem } from '@nuxt/ui'
import type {
  AuditLogSummaryDTO,
  GatewayNodeDTO,
  ModelPackageDTO,
  SyncTaskDTO,
  TeamDTO,
  UsageOverviewDTO,
  UsageTimePointDTO,
  VirtualKeyDTO
} from '~/types/api'

defineOptions({ name: 'LlmGatewayOverviewPage' })

const { text } = useLibraryLocale()
const { allLinks } = useGatewayNavigation()
const api = useGatewayApi()
const { refreshAlerts } = useGatewayAlerts()

const dashboardMode = ref<'analytics' | 'workbench'>('analytics')
const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const selectedTeamId = ref<number | undefined>(undefined)

const loading = ref(false)
const errorMsg = ref('')
const overview = ref<UsageOverviewDTO | null>(null)
const points = ref<UsageTimePointDTO[]>([])
const nodes = ref<GatewayNodeDTO[]>([])
const recentLogs = ref<AuditLogSummaryDTO[]>([])
const teams = ref<TeamDTO[]>([])
const keys = ref<VirtualKeyDTO[]>([])
const packages = ref<ModelPackageDTO[]>([])
const syncTasks = ref<SyncTaskDTO[]>([])

const modeNavItems = computed<NavigationMenuItem[]>(() => [
  {
    label: text('算力总览', 'Analytics'),
    icon: 'i-lucide-chart-spline',
    active: dashboardMode.value === 'analytics',
    onSelect: () => {
      dashboardMode.value = 'analytics'
    }
  },
  {
    label: text('运维工作台', 'Workbench'),
    icon: 'i-lucide-layout-list',
    active: dashboardMode.value === 'workbench',
    onSelect: () => {
      dashboardMode.value = 'workbench'
    }
  }
])

const rangeItems = computed(() => [
  { label: text('近 1 小时', 'Last 1h'), value: '1h' },
  { label: text('近 24 小时', 'Last 24h'), value: '24h' },
  { label: text('近 7 天', 'Last 7d'), value: '7d' },
  { label: text('近 30 天', 'Last 30d'), value: '30d' }
])

const workspaceShortcuts = computed(() => allLinks.value.filter(l => l.to !== '/'))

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

async function loadDashboard() {
  loading.value = true
  errorMsg.value = ''
  try {
    const { startTime, endTime, interval } = computeRange()
    const common = { startTime, endTime, teamId: selectedTeamId.value }
    const [ov, ts, nd, lg, tm, ky, pk, st] = await Promise.all([
      api.getUsageOverview(common),
      api.getUsageTimeseries({ ...common, interval }),
      api.listNodes(),
      api.listLogs({ page: 1, pageSize: 8, startTime, endTime, teamId: selectedTeamId.value }),
      api.listTeams(),
      api.listKeys(),
      api.listPackages(),
      api.listSyncTasks({ page: 1, pageSize: 15 })
    ])
    overview.value = ov
    points.value = ts.points || []
    nodes.value = nd.items || []
    recentLogs.value = lg.items || []
    teams.value = tm.items || []
    keys.value = ky.items || []
    packages.value = pk.items || []
    syncTasks.value = st.items || []
    void refreshAlerts()
  } catch (err) {
    errorMsg.value = extractErrorMessage(err)
  } finally {
    loading.value = false
  }
}

watch([rangePreset, selectedTeamId], () => {
  void loadDashboard()
})

onMounted(loadDashboard)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar :items="modeNavItems" wrap>
      <template #right>
        <template v-if="dashboardMode === 'analytics'">
          <USelect
            v-model="rangePreset"
            size="sm"
            color="neutral"
            variant="soft"
            icon="i-lucide-calendar-days"
            :ui="{ base: 'ps-8', leading: 'ps-2', leadingIcon: 'size-4 text-primary' }"
            :items="rangeItems"
            :aria-label="text('统计时间范围', 'Time range')"
          />

          <template v-if="teams.length">
            <div class="hidden h-4 w-px bg-default sm:block" />
            <div class="hidden flex-wrap items-center gap-1 md:flex" role="group" :aria-label="text('按团队筛选', 'Filter by team')">
              <UButton
                size="xs"
                :color="selectedTeamId === undefined ? 'primary' : 'neutral'"
                :variant="selectedTeamId === undefined ? 'soft' : 'ghost'"
                :label="text('全部团队', 'All teams')"
                @click="selectedTeamId = undefined"
              />
              <UButton
                v-for="t in teams.slice(0, 4)"
                :key="t.id"
                size="xs"
                :color="selectedTeamId === t.id ? 'primary' : 'neutral'"
                :variant="selectedTeamId === t.id ? 'soft' : 'ghost'"
                :label="t.name"
                @click="selectedTeamId = selectedTeamId === t.id ? undefined : t.id"
              />
            </div>
          </template>

          <div class="hidden h-4 w-px bg-default sm:block" />
        </template>

        <UButton
          size="xs"
          color="neutral"
          variant="outline"
          icon="i-lucide-refresh-cw"
          :loading="loading"
          :label="text('刷新', 'Refresh')"
          @click="loadDashboard"
        />
      </template>
    </VPageToolbar>

    <VScrollArea
      class="min-h-0 flex-1"
      viewport-class="bg-muted/25 dark:bg-default [&>div]:!flex [&>div]:min-h-full [&>div]:flex-col"
      :enable-horizontal="false"
    >
      <DashboardGatewayWorkbenchView
        v-if="dashboardMode === 'workbench'"
        :overview="overview"
        :nodes="nodes"
        :keys="keys"
        :teams="teams"
        :packages="packages"
        :sync-tasks="syncTasks"
        :shortcuts="workspaceShortcuts"
        @refresh="loadDashboard"
      />

      <DashboardGatewayAnalyticsView
        v-else
        :loading="loading"
        :error="errorMsg"
        :range-preset="rangePreset"
        :overview="overview"
        :points="points"
        :nodes="nodes"
        :recent-logs="recentLogs"
        :shortcuts="workspaceShortcuts"
        @retry="loadDashboard"
      />
    </VScrollArea>
  </div>
</template>
