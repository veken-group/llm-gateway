<script setup lang="ts">
import type {
  GatewayNodeDTO,
  ModelPackageDTO,
  SyncTaskDTO,
  TeamDTO,
  UsageOverviewDTO,
  VirtualKeyDTO
} from '~/types/api'
import type { GatewayNavLink } from '~/composables/useGatewayNavigation'

const props = defineProps<{
  overview: UsageOverviewDTO | null
  nodes: GatewayNodeDTO[]
  keys: VirtualKeyDTO[]
  teams: TeamDTO[]
  packages: ModelPackageDTO[]
  syncTasks: SyncTaskDTO[]
  shortcuts: GatewayNavLink[]
}>()

const emit = defineEmits<{
  refresh: []
}>()

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const busyKeyId = ref<number | null>(null)
const busyNodeId = ref<number | null>(null)
const busyTaskId = ref<number | null>(null)

const problemNodes = computed(() => props.nodes.filter(n => n.healthStatus !== 'healthy'))
const problemKeys = computed(() => props.keys.filter(k => !k.revokedAt && k.syncStatus !== 'synced'))
const pendingTasks = computed(() => props.syncTasks.filter(t => t.status !== 'succeeded'))
const attentionCount = computed(() => problemNodes.value.length + problemKeys.value.length + pendingTasks.value.length)

const activeKeyCount = computed(() => props.keys.filter(k => k.isActive && !k.revokedAt).length)

async function syncKeyNow(k: VirtualKeyDTO) {
  busyKeyId.value = k.id
  try {
    const res = await api.syncKey(k.id)
    toast.add({
      title: text(`Key ${k.alias} 已触发同步`, `Synced ${k.alias}`),
      description: `${res.syncSummary.succeeded}/${res.syncSummary.total}`,
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    emit('refresh')
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    busyKeyId.value = null
  }
}

async function reconcileNodeNow(n: GatewayNodeDTO) {
  busyNodeId.value = n.id
  try {
    const res = await api.reconcileNode(n.id)
    toast.add({
      title: text(`节点 ${n.name} 对账完成`, `Reconciled ${n.name}`),
      description: `Keys: ${res.keysSynced}, Failed: ${res.failedCount}`,
      color: res.failedCount > 0 ? 'warning' : 'success'
    })
    emit('refresh')
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    busyNodeId.value = null
  }
}

async function retryTaskNow(t: SyncTaskDTO) {
  busyTaskId.value = t.id
  try {
    await api.retrySyncTask(t.id)
    toast.add({ title: text(`已重新调度任务 #${t.id}`, `Re-queued task #${t.id}`), color: 'success' })
    emit('refresh')
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    busyTaskId.value = null
  }
}
</script>

<template>
  <div class="dashboard-page flex-1">
    <!-- Hero Operations Banner -->
    <div class="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-default bg-default px-5 py-4 sm:px-6">
      <div class="flex items-center gap-3.5">
        <span class="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/12 text-primary">
          <UIcon name="i-lucide-sparkles" class="size-5" />
        </span>
        <div>
          <h2 class="text-sm font-semibold text-highlighted sm:text-base">
            {{ text('llm-gateway 算力治理与运维工作台', 'llm-gateway Compute Governance Workbench') }}
          </h2>
          <p class="mt-0.5 text-xs text-muted tabular-nums">
            {{ text(
              `在线节点 ${nodes.filter(n => n.healthStatus === 'healthy').length}/${nodes.length} · 活跃 Key ${activeKeyCount} · 团队 ${teams.length} · 模型包 ${packages.length} · 待处理告警 ${attentionCount}`,
              `Healthy nodes ${nodes.filter(n => n.healthStatus === 'healthy').length}/${nodes.length} · ${activeKeyCount} active keys · ${teams.length} teams · ${packages.length} packages · ${attentionCount} attention items`
            ) }}
          </p>
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <UButton
          to="/keys"
          size="xs"
          color="primary"
          icon="i-lucide-key-round"
          :label="text('管理 Virtual Key', 'Virtual Keys')"
        />
        <UButton
          to="/packages"
          size="xs"
          color="neutral"
          variant="outline"
          icon="i-lucide-package"
          :label="text('模型包治理', 'Model Packages')"
        />
        <UButton
          to="/logs"
          size="xs"
          color="neutral"
          variant="outline"
          icon="i-lucide-scroll-text"
          :label="text('审计日志', 'Audit Logs')"
        />
      </div>
    </div>

    <div class="grid gap-5 xl:grid-cols-[minmax(0,1fr)_360px]">
      <div class="space-y-5">
        <!-- Attention Queue (Unhealthy Nodes / Sync Drifts / Failed Tasks) -->
        <VAnalyticsPanel
          :title="text('待处理同步与节点告警', 'Sync & Node Attention Queue')"
          :description="text('支持一键触发重同步、全量对账或重试失败任务，无需跳转多页。', 'Resolve sync drift, reconcile nodes, or retry tasks inline.')"
        >
          <template #actions>
            <UBadge
              :color="attentionCount > 0 ? 'warning' : 'success'"
              variant="subtle"
              size="xs"
              class="tabular-nums"
            >
              {{ attentionCount > 0 ? text(`${attentionCount} 项待关注`, `${attentionCount} open`) : text('全部正常', 'All clear') }}
            </UBadge>
          </template>

          <div v-if="attentionCount > 0" class="divide-y divide-default border-t border-default">
            <div
              v-for="node in problemNodes"
              :key="`node-${node.id}`"
              class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 sm:px-6"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <UBadge color="error" variant="subtle" size="xs">{{ node.healthStatus }}</UBadge>
                  <NuxtLink to="/nodes" class="truncate text-sm font-medium text-highlighted hover:text-primary hover:underline">
                    {{ text('网关节点', 'Gateway Node') }}: {{ node.name }}
                  </NuxtLink>
                </div>
                <p class="mt-0.5 truncate font-mono text-xs text-muted">
                  {{ node.lastError || node.baseUrl }}
                </p>
              </div>
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-refresh-ccw"
                :loading="busyNodeId === node.id"
                :label="text('全量对账', 'Reconcile')"
                @click="reconcileNodeNow(node)"
              />
            </div>

            <div
              v-for="k in problemKeys.slice(0, 5)"
              :key="`key-${k.id}`"
              class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 sm:px-6"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <UBadge color="warning" variant="subtle" size="xs">{{ k.syncStatus }}</UBadge>
                  <NuxtLink to="/keys" class="truncate text-sm font-medium text-highlighted hover:text-primary hover:underline">
                    Key: {{ k.alias }}
                  </NuxtLink>
                </div>
                <p class="mt-0.5 truncate text-xs text-muted">
                  {{ k.userDisplayName }} · {{ k.teamName || text('无团队', 'No team') }}
                  <span v-if="k.lastSyncError" class="text-error"> · {{ k.lastSyncError }}</span>
                </p>
              </div>
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-refresh-cw"
                :loading="busyKeyId === k.id"
                :label="text('重同步', 'Sync')"
                @click="syncKeyNow(k)"
              />
            </div>

            <div
              v-for="t in pendingTasks.slice(0, 5)"
              :key="`task-${t.id}`"
              class="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 sm:px-6"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <UBadge :color="t.status === 'failed' ? 'error' : 'warning'" variant="subtle" size="xs">
                    {{ t.status }} ({{ t.attempts }}/{{ t.maxAttempts }})
                  </UBadge>
                  <span class="truncate text-sm font-medium text-highlighted">
                    #{{ t.id }} {{ t.taskType }}
                  </span>
                </div>
                <p class="mt-0.5 truncate font-mono text-xs text-muted">
                  {{ t.entityType }} #{{ t.entityId }} → node #{{ t.gatewayNodeId }}
                  <span v-if="t.lastError" class="text-error"> · {{ t.lastError }}</span>
                </p>
              </div>
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-rotate-cw"
                :loading="busyTaskId === t.id"
                :label="text('立即重试', 'Retry')"
                @click="retryTaskNow(t)"
              />
            </div>
          </div>

          <div v-else class="border-t border-default px-6 py-10 text-center">
            <UIcon name="i-lucide-shield-check" class="mx-auto size-8 text-success" />
            <p class="mt-2 text-sm font-medium text-highlighted">
              {{ text('全部网关节点与策略同步状态健康', 'All gateway nodes and policy syncs are healthy') }}
            </p>
            <p class="mt-1 text-xs text-muted">
              {{ text('后台对账 Worker 每 15 秒扫描重试队列，每 5 分钟核对全量配置漂移。', 'Reconcile worker scans retry queue every 15s and checks full drift every 5m.') }}
            </p>
          </div>
        </VAnalyticsPanel>

        <!-- Top Active Virtual Keys -->
        <VAnalyticsPanel
          :title="text('高频活跃 Virtual Key（按 Token 排行）', 'Top Active Virtual Keys')"
          :description="text('展示选定时间段内消耗最高的个人 Key 及其缓存命中表现。', 'Highest-volume Virtual Keys and prompt cache efficiency in selected window.')"
        >
          <template #actions>
            <UButton
              to="/keys"
              size="xs"
              color="neutral"
              variant="ghost"
              trailing-icon="i-lucide-arrow-up-right"
              :label="text('全部 Keys', 'All keys')"
            />
          </template>

          <div v-if="overview?.topKeys?.length" class="divide-y divide-default border-t border-default">
            <NuxtLink
              v-for="row in overview.topKeys.slice(0, 6)"
              :key="row.key"
              to="/keys"
              class="flex items-center justify-between gap-3 px-5 py-3 transition-colors hover:bg-muted/40 sm:px-6"
            >
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="truncate text-sm font-medium text-highlighted">{{ row.label }}</span>
                  <UBadge
                    :color="row.cacheHitRate >= 0.6 ? 'success' : 'neutral'"
                    variant="subtle"
                    size="xs"
                    class="tabular-nums"
                  >
                    {{ text('缓存', 'Hit') }} {{ formatPercent(row.cacheHitRate) }}
                  </UBadge>
                </div>
                <p class="mt-0.5 truncate text-xs text-muted">
                  {{ row.subLabel || '—' }} · {{ row.requests.toLocaleString() }} {{ text('次请求', 'reqs') }}
                </p>
              </div>
              <div class="shrink-0 text-end font-mono text-xs tabular-nums">
                <div class="font-semibold text-highlighted">{{ formatTokens(row.totalTokens) }}</div>
                <div class="text-[11px] text-muted">{{ formatUsd(row.costUsd) }}</div>
              </div>
            </NuxtLink>
          </div>
          <p v-else class="border-t border-default px-6 py-10 text-center text-xs text-muted">
            {{ text('所选时间段暂无活跃 Key 统计', 'No active key telemetry in this period') }}
          </p>
        </VAnalyticsPanel>
      </div>

      <!-- Right Column: Quick Workspace Navigation -->
      <VAnalyticsPanel :title="text('全站工作区入口', 'Workspace Navigation')">
        <nav :aria-label="text('工作区快捷入口', 'Workspace shortcuts')" class="divide-y divide-default border-t border-default">
          <NuxtLink
            v-for="item in shortcuts"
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
</template>
