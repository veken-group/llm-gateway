<script setup lang="ts">
import type { AuditLogDetailDTO, AuditLogSummaryDTO, TeamDTO, VirtualKeyDTO } from '~/types/api'

defineOptions({ name: 'CloseAiLogsPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const loading = ref(false)
const logs = ref<AuditLogSummaryDTO[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const keys = ref<VirtualKeyDTO[]>([])
const teams = ref<TeamDTO[]>([])

const rangePreset = ref<'1h' | '24h' | '7d' | '30d'>('24h')
const filterKeyId = ref<number | undefined>(undefined)
const filterTeamId = ref<number | undefined>(undefined)
const filterModel = ref('')
const filterStatus = ref<string | undefined>(undefined)
const searchText = ref('')
const exporting = ref(false)

// On-demand detail drawer
const drawerOpen = ref(false)
const detailLoading = ref(false)
const detail = ref<AuditLogDetailDTO | null>(null)
const redactSecrets = ref(true)
const expandedSystemBlocks = ref<Record<number, boolean>>({})
const toolsExpanded = ref(false)

function computeTimeBounds(): { startTime: string, endTime: string } {
  const now = new Date()
  const msMap: Record<string, number> = {
    '1h': 3600 * 1000,
    '24h': 24 * 3600 * 1000,
    '7d': 7 * 24 * 3600 * 1000,
    '30d': 30 * 24 * 3600 * 1000
  }
  const delta = msMap[rangePreset.value] ?? 24 * 3600 * 1000
  const start = new Date(now.getTime() - delta)
  return { startTime: start.toISOString(), endTime: now.toISOString() }
}

const keyOptions = computed(() => [
  { label: text('全部 Key', 'All Keys'), value: undefined },
  ...keys.value.map(k => ({ label: `${k.alias} (${k.userDisplayName})`, value: k.id }))
])

const teamOptions = computed(() => [
  { label: text('全部团队', 'All Teams'), value: undefined },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
])

async function loadMeta() {
  try {
    const [kRes, tRes] = await Promise.all([api.listKeys(), api.listTeams()])
    keys.value = kRes.items || []
    teams.value = tRes.items || []
  } catch {
    // ignore filter meta errors
  }
}

async function loadLogs(resetPage = false) {
  if (resetPage) page.value = 1
  loading.value = true
  try {
    const { startTime, endTime } = computeTimeBounds()
    const res = await api.listLogs({
      page: page.value,
      pageSize: pageSize.value,
      startTime,
      endTime,
      keyId: filterKeyId.value,
      teamId: filterTeamId.value,
      model: filterModel.value.trim() || undefined,
      status: filterStatus.value,
      search: searchText.value.trim() || undefined
    })
    logs.value = res.items || []
    total.value = res.total || 0
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

async function openDetail(row: AuditLogSummaryDTO) {
  drawerOpen.value = true
  detail.value = null
  expandedSystemBlocks.value = {}
  toolsExpanded.value = false
  await fetchDetail(row.id)
}

async function fetchDetail(id: string) {
  detailLoading.value = true
  try {
    detail.value = await api.getLogDetail(id, redactSecrets.value)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    detailLoading.value = false
  }
}

watch(redactSecrets, () => {
  if (detail.value) {
    void fetchDetail(detail.value.id)
  }
})

async function handleExport(format: 'ndjson' | 'csv') {
  exporting.value = true
  try {
    const { startTime, endTime } = computeTimeBounds()
    await api.downloadLogsExport({
      format,
      startTime,
      endTime,
      keyId: filterKeyId.value,
      teamId: filterTeamId.value,
      model: filterModel.value.trim() || undefined,
      status: filterStatus.value
    })
    toast.add({ title: text(`审计日志已导出 (${format.toUpperCase()})`, `Audit logs exported (${format.toUpperCase()})`), color: 'success' })
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    exporting.value = false
  }
}

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))

onMounted(async () => {
  await loadMeta()
  await loadLogs()
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-2.5">
          <UIcon name="i-lucide-scroll-text" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('请求与回答审计日志', 'Request & Response Audit Logs') }}</span>
          <UBadge color="neutral" variant="soft" size="xs">
            {{ text('列表仅摘要 · 详情按需加载', 'Metadata-only list · On-demand detail') }}
          </UBadge>
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-1.5">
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
          <UButton size="xs" color="primary" icon="i-lucide-refresh-cw" :loading="loading" @click="loadLogs()" />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <!-- Filter Bar -->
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
            @update:model-value="loadLogs(true)"
          />
          <USelect v-model="filterKeyId" size="sm" :items="keyOptions" class="w-48" @update:model-value="loadLogs(true)" />
          <USelect v-model="filterTeamId" size="sm" :items="teamOptions" class="w-44" @update:model-value="loadLogs(true)" />
          <UInput
            v-model="filterModel"
            size="sm"
            :placeholder="text('模型过滤...', 'Filter model...')"
            class="w-40"
            @keyup.enter="loadLogs(true)"
          />
          <USelect
            v-model="filterStatus"
            size="sm"
            :items="[
              { label: text('全部状态', 'All Status'), value: undefined },
              { label: 'success', value: 'success' },
              { label: 'error', value: 'error' }
            ]"
            class="w-32"
            @update:model-value="loadLogs(true)"
          />
          <UInput
            v-model="searchText"
            size="sm"
            icon="i-lucide-search"
            :placeholder="text('摘要关键词...', 'Search summary...')"
            class="w-44"
            @keyup.enter="loadLogs(true)"
          />
          <UButton size="sm" color="primary" variant="soft" :label="text('查询', 'Search')" @click="loadLogs(true)" />
        </div>

        <!-- Metadata-Only Table -->
        <UCard :ui="{ body: 'p-0' }">
          <div v-if="!logs.length && !loading" class="p-8">
            <UEmpty
              icon="i-lucide-scroll-text"
              :title="text('当前筛选条件下暂无审计记录', 'No audit logs match the filters')"
              :description="text('通过 Bifrost 网关发起推理请求后，元信息摘要与完整问答记录将实时呈现于此', 'Inference traffic through Bifrost will appear here with metadata summary and full on-demand payloads')"
            />
          </div>
          <div v-else class="overflow-x-auto">
            <table class="w-full text-left text-xs">
              <thead class="border-b border-default bg-elevated/50 text-muted">
                <tr>
                  <th class="px-3 py-2.5 font-medium">{{ text('时间', 'Time') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ text('Key / 团队', 'Key / Team') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ text('模型', 'Model') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ text('状态 / 延迟', 'Status / Latency') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('Token 拆分 (In / Cache / Out)', 'Tokens (In / Cache / Out)') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('费用', 'Cost') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ text('请求摘要', 'Summary') }}</th>
                  <th class="px-3 py-2.5 font-medium text-right">{{ text('详情', 'Detail') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-default">
                <tr
                  v-for="row in logs"
                  :key="row.id"
                  class="cursor-pointer hover:bg-elevated/50"
                  @click="openDetail(row)"
                >
                  <td class="whitespace-nowrap px-3 py-2.5 font-mono text-[11px] text-muted">
                    {{ formatTime(row.timestamp) }}
                  </td>
                  <td class="px-3 py-2.5">
                    <div class="font-medium">{{ row.keyAlias || row.externalVkId || '—' }}</div>
                    <div class="text-[11px] text-muted">{{ row.teamName || '—' }}</div>
                  </td>
                  <td class="px-3 py-2.5">
                    <div class="flex items-center gap-1">
                      <span class="font-mono font-medium">{{ row.model }}</span>
                      <UBadge v-if="row.stream" color="info" variant="subtle" size="xs">SSE</UBadge>
                    </div>
                    <div class="text-[11px] text-muted">{{ row.provider }}</div>
                  </td>
                  <td class="px-3 py-2.5">
                    <div class="flex items-center gap-1.5">
                      <UBadge :color="row.status === 'success' ? 'success' : 'error'" variant="subtle" size="xs">
                        {{ row.status }}
                      </UBadge>
                      <span class="font-mono text-muted tabular-nums">{{ formatLatency(row.latencyMs) }}</span>
                    </div>
                  </td>
                  <td class="whitespace-nowrap px-3 py-2.5 text-right font-mono tabular-nums">
                    <span>{{ formatTokens(row.inputTokens) }}</span>
                    <span class="text-muted"> / </span>
                    <span class="text-success">{{ formatTokens(row.cachedTokens) }}</span>
                    <span class="text-muted"> / </span>
                    <span class="text-primary">{{ formatTokens(row.outputTokens) }}</span>
                    <div class="text-[10px] text-muted">
                      hit {{ formatPercent(row.cacheHitRate) }}
                    </div>
                  </td>
                  <td class="whitespace-nowrap px-3 py-2.5 text-right font-mono tabular-nums">
                    {{ formatUsd(row.costUsd) }}
                  </td>
                  <td class="max-w-xs px-3 py-2.5">
                    <div class="truncate text-muted">{{ row.contentSummary || row.errorSummary || '—' }}</div>
                    <div v-if="row.toolCallNames?.length" class="mt-1 flex flex-wrap gap-1">
                      <UBadge v-for="t in row.toolCallNames" :key="t" color="warning" variant="outline" size="xs" class="font-mono">
                        fn:{{ t }}
                      </UBadge>
                    </div>
                  </td>
                  <td class="px-3 py-2.5 text-right">
                    <UButton size="xs" color="primary" variant="ghost" icon="i-lucide-eye" @click.stop="openDetail(row)" />
                  </td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- Pagination Footer -->
          <div v-if="total > 0" class="flex items-center justify-between border-t border-default px-4 py-2.5 text-xs">
            <span class="text-muted tabular-nums">
              {{ text(`共 ${total} 条记录 · 第 ${page}/${totalPages} 页`, `${total} total · Page ${page}/${totalPages}`) }}
            </span>
            <div class="flex items-center gap-1.5">
              <UButton size="xs" color="neutral" variant="outline" :disabled="page <= 1" :label="text('上一页', 'Prev')" @click="page--; loadLogs()" />
              <UButton size="xs" color="neutral" variant="outline" :disabled="page >= totalPages" :label="text('下一页', 'Next')" @click="page++; loadLogs()" />
            </div>
          </div>
        </UCard>
      </div>
    </VScrollArea>

    <!-- Full Request & Response Detail Drawer (On-Demand + Collapsible Long System/Tool Blocks + Secret Redaction) -->
    <USlideover
      v-model:open="drawerOpen"
      :title="detail ? `${text('请求与回答详情', 'Request & Response Detail')} · ${detail.model}` : text('加载中...', 'Loading...')"
      :ui="{ content: 'max-w-3xl' }"
    >
      <template #body>
        <div v-if="detailLoading" class="flex items-center justify-center py-12">
          <UIcon name="i-lucide-loader-2" class="size-6 animate-spin text-primary" />
        </div>

        <div v-else-if="detail" class="space-y-4 text-xs">
          <!-- Header Meta & Redaction Toggle -->
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-default bg-elevated/50 p-3">
            <div class="space-y-1">
              <div class="flex flex-wrap items-center gap-2">
                <UBadge :color="detail.status === 'success' ? 'success' : 'error'" variant="subtle">{{ detail.status }}</UBadge>
                <span class="font-semibold">{{ detail.keyAlias || detail.externalVkId }}</span>
                <span class="text-muted">({{ detail.teamName || '—' }})</span>
                <span class="font-mono text-muted">{{ formatTime(detail.timestamp) }}</span>
              </div>
              <div class="flex flex-wrap items-center gap-3 font-mono text-[11px] text-muted">
                <span>In: {{ detail.inputTokens.toLocaleString() }}</span>
                <span class="text-success">Cached: {{ detail.cachedTokens.toLocaleString() }} ({{ formatPercent(detail.cacheHitRate) }})</span>
                <span class="text-primary">Out: {{ detail.outputTokens.toLocaleString() }}</span>
                <span>Latency: {{ formatLatency(detail.latencyMs) }}</span>
                <span>Cost: {{ formatUsd(detail.costUsd) }}</span>
              </div>
              <div v-if="detail.messageFingerprint" class="flex items-center gap-1.5 text-[11px] text-muted">
                <span>Fingerprint:</span>
                <VCopyableText :value="detail.messageFingerprint" mono />
              </div>
            </div>
            <USwitch v-model="redactSecrets" :label="text('敏感 Key/Token 脱敏', 'Redact Secrets')" />
          </div>

          <!-- Collapsible System Prompt Blocks (Collapsed by default for 130k-200k long context!) -->
          <UCard v-if="detail.systemBlocks?.length">
            <template #header>
              <div class="flex items-center justify-between font-semibold">
                <span>{{ text('System Prompt 块（超长内容默认折叠）', 'System Prompt Blocks (Collapsed by default)') }}</span>
                <UBadge color="neutral" variant="soft" size="xs">{{ detail.systemBlocks.length }}</UBadge>
              </div>
            </template>
            <div class="space-y-2">
              <div v-for="blk in detail.systemBlocks" :key="blk.index" class="rounded-md border border-default">
                <button
                  type="button"
                  class="flex w-full cursor-pointer items-center justify-between px-3 py-2 text-left hover:bg-elevated/60"
                  @click="expandedSystemBlocks[blk.index] = !expandedSystemBlocks[blk.index]"
                >
                  <div class="flex min-w-0 items-center gap-2">
                    <UIcon
                      :name="expandedSystemBlocks[blk.index] ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'"
                      class="size-3.5 shrink-0 text-muted"
                    />
                    <span class="font-medium">System #{{ blk.index + 1 }}</span>
                    <UBadge color="neutral" variant="outline" size="xs" class="tabular-nums">
                      {{ blk.charLength.toLocaleString() }} chars
                    </UBadge>
                    <span v-if="!expandedSystemBlocks[blk.index]" class="truncate text-muted">{{ blk.preview }}</span>
                  </div>
                  <span class="shrink-0 text-[11px] text-primary">
                    {{ expandedSystemBlocks[blk.index] ? text('收起', 'Collapse') : text('展开全文', 'Expand') }}
                  </span>
                </button>
                <pre
                  v-if="expandedSystemBlocks[blk.index]"
                  class="max-h-96 overflow-auto border-t border-default bg-elevated/40 p-3 font-mono text-[11px] whitespace-pre-wrap break-words"
                >{{ blk.content }}</pre>
              </div>
            </div>
          </UCard>

          <!-- Collapsible Tools Definition Block -->
          <UCard v-if="detail.tools?.length">
            <template #header>
              <button
                type="button"
                class="flex w-full cursor-pointer items-center justify-between font-semibold"
                @click="toolsExpanded = !toolsExpanded"
              >
                <div class="flex items-center gap-2">
                  <UIcon :name="toolsExpanded ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" class="size-3.5" />
                  <span>{{ text('Tools 工具定义（默认折叠）', 'Tool Definitions (Collapsed by default)') }}</span>
                  <UBadge color="warning" variant="soft" size="xs">{{ detail.tools.length }} tools</UBadge>
                </div>
                <span class="text-[11px] text-primary">{{ toolsExpanded ? text('收起', 'Collapse') : text('展开', 'Expand') }}</span>
              </button>
            </template>
            <VJsonViewer v-if="toolsExpanded" :value="detail.tools" max-height="22rem" />
            <div v-else class="text-muted">
              {{ text('点击标题展开查看完整 JSON Schema 定义', 'Click header to inspect full tool JSON schemas') }}
            </div>
          </UCard>

          <!-- Request Messages -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between font-semibold">
                <span>{{ text('请求消息序列 (Prompt)', 'Request Messages (Prompt)') }}</span>
                <UBadge color="neutral" variant="soft" size="xs">{{ detail.messages?.length || 0 }}</UBadge>
              </div>
            </template>
            <div v-if="detail.messages?.length" class="space-y-2.5">
              <div v-for="(msg, idx) in detail.messages" :key="idx" class="rounded-md border border-default p-2.5">
                <div class="mb-1 flex items-center justify-between">
                  <UBadge :color="msg.role === 'user' ? 'primary' : msg.role === 'tool' ? 'warning' : 'neutral'" variant="soft" size="xs">
                    {{ msg.role }}
                  </UBadge>
                  <span class="font-mono text-[10px] text-muted tabular-nums">{{ msg.charLength.toLocaleString() }} chars</span>
                </div>
                <pre v-if="msg.content" class="max-h-72 overflow-auto font-mono text-[11px] whitespace-pre-wrap break-words">{{ msg.content }}</pre>
                <div v-if="msg.toolCalls?.length" class="mt-2">
                  <VJsonViewer :value="msg.toolCalls" title="tool_calls" max-height="14rem" />
                </div>
              </div>
            </div>
            <p v-else class="text-muted">{{ text('无独立非系统消息或内容未记录', 'No non-system messages recorded') }}</p>
          </UCard>

          <!-- Assistant Response (including assembled streaming + tool calls) -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between font-semibold">
                <span>{{ text('模型回答 (Response)', 'Assistant Response') }}</span>
                <UBadge v-if="detail.stream" color="info" variant="subtle" size="xs">{{ text('流式拼装结果', 'Assembled SSE') }}</UBadge>
              </div>
            </template>
            <div v-if="detail.responseMessage" class="space-y-2">
              <pre
                v-if="detail.responseMessage.content"
                class="max-h-96 overflow-auto rounded-md bg-elevated/40 p-3 font-mono text-[11px] whitespace-pre-wrap break-words"
              >{{ detail.responseMessage.content }}</pre>
              <div v-if="detail.responseMessage.toolCalls?.length">
                <VJsonViewer :value="detail.responseMessage.toolCalls" title="Tool Calls" max-height="16rem" />
              </div>
            </div>
            <div v-else-if="detail.errorDetails">
              <UAlert color="error" variant="soft" :title="text('请求失败详情', 'Error Details')" />
              <VJsonViewer :value="detail.errorDetails" class="mt-2" max-height="16rem" />
            </div>
            <p v-else class="text-muted">{{ text('无响应内容', 'No response payload') }}</p>
          </UCard>
        </div>
      </template>
    </USlideover>
  </div>
</template>
