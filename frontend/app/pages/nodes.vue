<script setup lang="ts">
import type { GatewayNodeDTO, SyncTaskDTO } from '~/types/api'

defineOptions({ name: 'CloseAiNodesPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const activeTab = ref<'nodes' | 'tasks'>('nodes')
const loading = ref(false)
const nodes = ref<GatewayNodeDTO[]>([])
const tasks = ref<SyncTaskDTO[]>([])
const taskTotal = ref(0)
const taskStatusFilter = ref<string | undefined>(undefined)

const checkingNodeId = ref<number | null>(null)
const reconcilingNodeId = ref<number | null>(null)
const retryingTaskId = ref<number | null>(null)

const nodeModalOpen = ref(false)
const editingNode = ref<GatewayNodeDTO | null>(null)
const savingNode = ref(false)
const nodeForm = reactive({
  name: '',
  baseUrl: 'http://bifrost:8080',
  adminUsername: 'admin',
  adminPassword: '',
  isPrimary: false,
  isActive: true
})

const tabItems = computed(() => [
  { label: text('Bifrost OSS 节点', 'Bifrost Nodes'), value: 'nodes', icon: 'i-lucide-network' },
  { label: text('异步同步任务队列', 'Sync Tasks'), value: 'tasks', icon: 'i-lucide-list-checks' }
])

function healthColor(s: string): 'success' | 'error' | 'warning' {
  if (s === 'healthy') return 'success'
  if (s === 'unhealthy') return 'error'
  return 'warning'
}

function taskColor(s: string): 'success' | 'warning' | 'error' | 'info' | 'neutral' {
  if (s === 'succeeded') return 'success'
  if (s === 'failed') return 'error'
  if (s === 'retrying' || s === 'pending') return 'warning'
  if (s === 'running') return 'info'
  return 'neutral'
}

async function loadAll() {
  loading.value = true
  try {
    const [nRes, tRes] = await Promise.all([
      api.listNodes(),
      api.listSyncTasks({ page: 1, pageSize: 50, status: taskStatusFilter.value })
    ])
    nodes.value = nRes.items || []
    tasks.value = tRes.items || []
    taskTotal.value = tRes.total || 0
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function openCreateNode() {
  editingNode.value = null
  Object.assign(nodeForm, {
    name: '',
    baseUrl: 'http://bifrost:8080',
    adminUsername: 'admin',
    adminPassword: '',
    isPrimary: nodes.value.length === 0,
    isActive: true
  })
  nodeModalOpen.value = true
}

function openEditNode(n: GatewayNodeDTO) {
  editingNode.value = n
  Object.assign(nodeForm, {
    name: n.name,
    baseUrl: n.baseUrl,
    adminUsername: n.adminUsername,
    adminPassword: '',
    isPrimary: n.isPrimary,
    isActive: n.isActive
  })
  nodeModalOpen.value = true
}

async function saveNode() {
  if (!nodeForm.name.trim() || !nodeForm.baseUrl.trim()) {
    toast.add({ title: text('请填写节点名称与 Base URL', 'Node name and Base URL are required'), color: 'warning' })
    return
  }
  savingNode.value = true
  try {
    const payload: Record<string, unknown> = {
      name: nodeForm.name.trim(),
      baseUrl: nodeForm.baseUrl.trim(),
      adminUsername: nodeForm.adminUsername.trim(),
      isPrimary: nodeForm.isPrimary,
      isActive: nodeForm.isActive
    }
    if (nodeForm.adminPassword) payload.adminPassword = nodeForm.adminPassword
    if (editingNode.value) {
      await api.updateNode(editingNode.value.id, payload)
      toast.add({ title: text('网关节点已更新', 'Gateway node updated'), color: 'success' })
    } else {
      await api.createNode(payload as Parameters<typeof api.createNode>[0])
      toast.add({ title: text('网关节点已添加', 'Gateway node added'), color: 'success' })
    }
    nodeModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingNode.value = false
  }
}

async function handleHealthCheck(n: GatewayNodeDTO) {
  checkingNodeId.value = n.id
  try {
    const updated = await api.healthCheckNode(n.id)
    toast.add({
      title: `${n.name}: ${updated.healthStatus}`,
      description: updated.lastError || (updated.version ? `Bifrost ${updated.version}` : undefined),
      color: updated.healthStatus === 'healthy' ? 'success' : 'error'
    })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    checkingNodeId.value = null
  }
}

async function handleReconcile(n: GatewayNodeDTO) {
  reconcilingNodeId.value = n.id
  try {
    const res = await api.reconcileNode(n.id)
    toast.add({
      title: text(`节点 ${n.name} 全量对账完成`, `Reconciled ${n.name}`),
      description: text(
        `Providers: ${res.providersSynced}, Teams: ${res.teamsSynced}, Keys: ${res.keysSynced}, 失败: ${res.failedCount}`,
        `Providers: ${res.providersSynced}, Teams: ${res.teamsSynced}, Keys: ${res.keysSynced}, Failed: ${res.failedCount}`
      ),
      color: res.failedCount > 0 ? 'warning' : 'success'
    })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    reconcilingNodeId.value = null
  }
}

async function handleDeleteNode(n: GatewayNodeDTO) {
  try {
    await api.deleteNode(n.id)
    toast.add({ title: text('节点已删除', 'Node deleted'), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

async function handleRetryTask(t: SyncTaskDTO) {
  retryingTaskId.value = t.id
  try {
    await api.retrySyncTask(t.id)
    toast.add({ title: text('已重新调度同步任务', 'Sync task re-queued'), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    retryingTaskId.value = null
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-3">
          <UIcon name="i-lucide-network" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('多节点 Bifrost OSS 网关管理', 'Multi-Node Bifrost OSS Gateways') }}</span>
          <UTabs v-model="activeTab" :items="tabItems" size="xs" variant="pill" :content="false" />
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :loading="loading" @click="loadAll" />
          <UButton size="xs" color="primary" icon="i-lucide-plus" :label="text('添加 Bifrost 节点', 'Add Bifrost Node')" @click="openCreateNode" />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <template v-if="activeTab === 'nodes'">
          <div v-if="!nodes.length && !loading">
            <UCard>
              <UEmpty
                icon="i-lucide-network"
                :title="text('尚未配置 Bifrost OSS 网关节点', 'No Bifrost gateway nodes')"
                :description="text('支持接入 1..N 台独立 Bifrost OSS 节点，通过控制面幂等同步策略规避商业版集群限制', 'Attach 1..N independent Bifrost OSS nodes with idempotent control-plane sync')"
              >
                <template #actions>
                  <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('添加节点', 'Add Node')" @click="openCreateNode" />
                </template>
              </UEmpty>
            </UCard>
          </div>

          <div v-else class="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <UCard v-for="n in nodes" :key="n.id">
              <template #header>
                <div class="flex items-start justify-between gap-2">
                  <div>
                    <div class="flex items-center gap-2">
                      <span class="font-semibold">{{ n.name }}</span>
                      <UBadge v-if="n.isPrimary" color="primary" variant="soft" size="xs">Primary</UBadge>
                      <UBadge :color="healthColor(n.healthStatus)" variant="subtle" size="xs">{{ n.healthStatus }}</UBadge>
                      <UBadge v-if="!n.isActive" color="neutral" variant="outline" size="xs">{{ text('停用', 'Inactive') }}</UBadge>
                    </div>
                    <div class="mt-1 font-mono text-xs text-muted">{{ n.baseUrl }}</div>
                  </div>
                  <div class="flex items-center gap-1">
                    <UButton
                      size="xs"
                      color="neutral"
                      variant="outline"
                      icon="i-lucide-heart-pulse"
                      :loading="checkingNodeId === n.id"
                      :label="text('探测', 'Probe')"
                      @click="handleHealthCheck(n)"
                    />
                    <UButton
                      size="xs"
                      color="primary"
                      variant="soft"
                      icon="i-lucide-refresh-ccw"
                      :loading="reconcilingNodeId === n.id"
                      :label="text('全量对账', 'Reconcile')"
                      @click="handleReconcile(n)"
                    />
                    <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEditNode(n)" />
                    <VButtonConfirm
                      :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                      :confirm-button="{ size: 'xs', color: 'error', label: text('确认移除', 'Remove') }"
                      @confirm="handleDeleteNode(n)"
                    />
                  </div>
                </div>
              </template>

              <div class="space-y-2 text-xs">
                <div class="grid grid-cols-3 gap-2 rounded-md bg-elevated/60 p-2.5">
                  <div>
                    <div class="text-muted">{{ text('已同步 Key', 'Synced Keys') }}</div>
                    <div class="mt-0.5 text-base font-semibold text-success tabular-nums">{{ n.syncedKeyCount }}</div>
                  </div>
                  <div>
                    <div class="text-muted">{{ text('同步异常 Key', 'Failed Keys') }}</div>
                    <div class="mt-0.5 text-base font-semibold tabular-nums" :class="n.failedKeyCount > 0 ? 'text-error' : ''">
                      {{ n.failedKeyCount }}
                    </div>
                  </div>
                  <div>
                    <div class="text-muted">{{ text('版本', 'Version') }}</div>
                    <div class="mt-0.5 font-mono font-medium">{{ n.version || 'v2.9.2' }}</div>
                  </div>
                </div>
                <div class="flex items-center justify-between text-muted">
                  <span>{{ text('管理账号', 'Admin') }}: {{ n.adminUsername || '—' }}</span>
                  <span>{{ text('上次探测', 'Last check') }}: {{ formatTime(n.lastHealthCheckAt) }}</span>
                </div>
                <UAlert v-if="n.lastError" color="error" variant="soft" :title="n.lastError" />
              </div>
            </UCard>
          </div>
        </template>

        <!-- Sync Tasks Queue Tab -->
        <template v-else>
          <div class="flex items-center gap-2">
            <USelect
              v-model="taskStatusFilter"
              size="sm"
              :items="[
                { label: text('全部状态', 'All Status'), value: undefined },
                { label: 'pending', value: 'pending' },
                { label: 'retrying', value: 'retrying' },
                { label: 'failed', value: 'failed' },
                { label: 'succeeded', value: 'succeeded' }
              ]"
              class="w-40"
              @update:model-value="loadAll"
            />
            <UBadge color="neutral" variant="soft" class="tabular-nums">{{ taskTotal }} tasks</UBadge>
          </div>

          <UCard :ui="{ body: 'p-0' }">
            <div v-if="!tasks.length && !loading" class="p-8">
              <UEmpty
                icon="i-lucide-check-circle-2"
                :title="text('同步队列为空', 'No sync tasks')"
                :description="text('当某节点短暂离线导致推送失败时，任务将自动进入指数退避重试队列', 'Failed sync operations enter exponential-backoff retry queue automatically')"
              />
            </div>
            <div v-else class="overflow-x-auto">
              <table class="w-full text-left text-xs">
                <thead class="border-b border-default bg-elevated/50 text-muted">
                  <tr>
                    <th class="px-3 py-2.5 font-medium">ID</th>
                    <th class="px-3 py-2.5 font-medium">{{ text('任务类型 / 实体', 'Task / Entity') }}</th>
                    <th class="px-3 py-2.5 font-medium">{{ text('状态 / 尝试次数', 'Status / Attempts') }}</th>
                    <th class="px-3 py-2.5 font-medium">{{ text('下次重试时间', 'Next Retry') }}</th>
                    <th class="px-3 py-2.5 font-medium">{{ text('最后错误', 'Last Error') }}</th>
                    <th class="px-3 py-2.5 font-medium text-right">{{ text('操作', 'Actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="t in tasks" :key="t.id" class="hover:bg-elevated/40">
                    <td class="px-3 py-2 font-mono">#{{ t.id }}</td>
                    <td class="px-3 py-2">
                      <div class="font-medium">{{ t.taskType }}</div>
                      <div class="font-mono text-[11px] text-muted">{{ t.entityType }} #{{ t.entityId }} → node #{{ t.gatewayNodeId }}</div>
                    </td>
                    <td class="px-3 py-2">
                      <UBadge :color="taskColor(t.status)" variant="subtle" size="xs">{{ t.status }}</UBadge>
                      <span class="ms-2 font-mono text-muted tabular-nums">{{ t.attempts }}/{{ t.maxAttempts }}</span>
                    </td>
                    <td class="px-3 py-2 font-mono text-[11px] text-muted">{{ formatTime(t.nextRetryAt) }}</td>
                    <td class="max-w-sm truncate px-3 py-2 text-error">{{ t.lastError || '—' }}</td>
                    <td class="px-3 py-2 text-right">
                      <UButton
                        v-if="t.status !== 'succeeded'"
                        size="xs"
                        color="primary"
                        variant="soft"
                        icon="i-lucide-rotate-cw"
                        :loading="retryingTaskId === t.id"
                        :label="text('重试', 'Retry')"
                        @click="handleRetryTask(t)"
                      />
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </UCard>
        </template>
      </div>
    </VScrollArea>

    <!-- Node Modal -->
    <UModal v-model:open="nodeModalOpen" :title="editingNode ? text('编辑 Bifrost 节点', 'Edit Bifrost Node') : text('添加 Bifrost OSS 节点', 'Add Bifrost OSS Node')">
      <template #body>
        <div class="space-y-3">
          <UFormField :label="text('节点名称', 'Node Name')" required>
            <UInput v-model="nodeForm.name" placeholder="e.g. bifrost-primary" class="w-full" />
          </UFormField>
          <UFormField :label="text('Base URL', 'Base URL')" required>
            <UInput v-model="nodeForm.baseUrl" placeholder="http://bifrost:8080" class="w-full" />
          </UFormField>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('Bifrost 管理员账号', 'Bifrost Admin User')">
              <UInput v-model="nodeForm.adminUsername" class="w-full" />
            </UFormField>
            <UFormField :label="editingNode ? text('新密码（留空保持不变）', 'New Password (optional)') : text('Bifrost 管理员密码', 'Bifrost Admin Password')">
              <UInput v-model="nodeForm.adminPassword" type="password" class="w-full" />
            </UFormField>
          </div>
          <div class="flex items-center gap-6 pt-1">
            <USwitch v-model="nodeForm.isPrimary" :label="text('设为主节点', 'Primary Node')" />
            <USwitch v-model="nodeForm.isActive" :label="text('参与策略同步', 'Active')" />
          </div>
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="nodeModalOpen = false" />
        <UButton color="primary" :loading="savingNode" :label="text('保存', 'Save')" @click="saveNode" />
      </template>
    </UModal>
  </div>
</template>
