<script setup lang="ts">
import type { AuditLogDetailDTO } from '~/types/api'

const props = defineProps<{
  logId: string | null
}>()

const open = defineModel<boolean>('open', { required: true })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const loading = ref(false)
const detail = ref<AuditLogDetailDTO | null>(null)
const redactSecrets = ref(true)
const expandedSystemBlocks = ref<Record<number, boolean>>({})
const toolsExpanded = ref(false)

async function fetchDetail(id: string) {
  loading.value = true
  try {
    detail.value = await api.getLogDetail(id, redactSecrets.value)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

watch(
  () => [open.value, props.logId] as const,
  ([isOpen, id]) => {
    if (isOpen && id) {
      detail.value = null
      expandedSystemBlocks.value = {}
      toolsExpanded.value = false
      void fetchDetail(id)
    }
  }
)

watch(redactSecrets, () => {
  if (open.value && props.logId) {
    void fetchDetail(props.logId)
  }
})
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="detail ? `${text('请求与回答审计详情', 'Audit Log Detail')} · ${detail.model}` : text('加载审计详情...', 'Loading audit detail...')"
    :description="detail ? `${detail.keyAlias || detail.externalVkId || '—'} · ${formatTime(detail.timestamp)}` : undefined"
    :ui="{ content: 'w-full max-w-3xl' }"
  >
    <template #body>
      <div v-if="loading" class="space-y-4 py-4">
        <USkeleton class="h-20 w-full" />
        <USkeleton class="h-32 w-full" />
        <USkeleton class="h-44 w-full" />
      </div>

      <div v-else-if="detail" class="space-y-5 text-xs">
        <!-- 4-Column Hairline Metadata Strip + Redaction Switch -->
        <div class="space-y-3">
          <dl class="grid grid-cols-2 divide-y divide-default overflow-hidden rounded-lg border border-default bg-muted/20 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
            <div class="px-3.5 py-2.5">
              <dt class="text-[11px] text-dimmed">{{ text('调用状态 / 延迟', 'Status / Latency') }}</dt>
              <dd class="mt-1 flex items-center gap-1.5">
                <UBadge :color="detail.status === 'success' ? 'success' : 'error'" variant="subtle" size="xs">
                  {{ detail.status }}
                </UBadge>
                <span class="font-mono font-medium text-highlighted tabular-nums">{{ formatLatency(detail.latencyMs) }}</span>
              </dd>
            </div>
            <div class="px-3.5 py-2.5">
              <dt class="text-[11px] text-dimmed">{{ text('新增输入 / 缓存', 'Input / Cached') }}</dt>
              <dd class="mt-1 font-mono font-medium tabular-nums">
                <span class="text-highlighted">{{ formatTokens(detail.inputTokens) }}</span>
                <span class="mx-1 text-dimmed">/</span>
                <span class="text-success">{{ formatTokens(detail.cachedTokens) }}</span>
              </dd>
            </div>
            <div class="px-3.5 py-2.5">
              <dt class="text-[11px] text-dimmed">{{ text('输出 / 缓存命中', 'Output / Cache Hit') }}</dt>
              <dd class="mt-1 font-mono font-medium tabular-nums">
                <span class="text-primary">{{ formatTokens(detail.outputTokens) }}</span>
                <span class="ms-1.5 text-[11px] text-muted">({{ formatPercent(detail.cacheHitRate) }})</span>
              </dd>
            </div>
            <div class="px-3.5 py-2.5">
              <dt class="text-[11px] text-dimmed">{{ text('费用 / 协议', 'Cost / Mode') }}</dt>
              <dd class="mt-1 flex items-center gap-1.5 font-mono font-medium text-highlighted tabular-nums">
                <span>{{ formatUsd(detail.costUsd) }}</span>
                <UBadge v-if="detail.stream" color="info" variant="subtle" size="xs">SSE</UBadge>
              </dd>
            </div>
          </dl>

          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-default bg-default px-3.5 py-2">
            <div class="flex flex-wrap items-center gap-3 text-[11px] text-muted">
              <span :title="detail.teamName || undefined">{{ text('团队', 'Team') }}: <strong class="text-highlighted">{{ detail.teamName ? teamLeafName(detail.teamName) : '—' }}</strong></span>
              <span v-if="detail.messageFingerprint" class="inline-flex items-center gap-1">
                <span>{{ text('消息指纹', 'Fingerprint') }}:</span>
                <VCopyableText :value="detail.messageFingerprint" mono always-show-icon />
              </span>
            </div>
            <USwitch
              v-model="redactSecrets"
              size="xs"
              :label="text('敏感 Key/Token 脱敏', 'Redact Secrets')"
            />
          </div>
        </div>

        <!-- 1. System Prompt Blocks (Collapsed by default for 130k-200k long context!) -->
        <section v-if="detail.systemBlocks?.length" class="overflow-hidden rounded-xl border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-4 py-2.5">
            <div class="flex items-center gap-2 font-semibold text-highlighted">
              <UIcon name="i-lucide-file-code-2" class="size-4 text-primary" />
              <span>{{ text('System Prompt 块（超长上下文默认折叠）', 'System Prompt Blocks (Collapsed by default)') }}</span>
            </div>
            <UBadge color="neutral" variant="soft" size="xs" class="tabular-nums">{{ detail.systemBlocks.length }}</UBadge>
          </header>
          <div class="divide-y divide-default">
            <div v-for="blk in detail.systemBlocks" :key="blk.index">
              <button
                type="button"
                class="flex w-full cursor-pointer items-center justify-between gap-2 px-4 py-2.5 text-left transition-colors hover:bg-muted/40"
                @click="expandedSystemBlocks[blk.index] = !expandedSystemBlocks[blk.index]"
              >
                <div class="flex min-w-0 items-center gap-2">
                  <UIcon
                    :name="expandedSystemBlocks[blk.index] ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'"
                    class="size-3.5 shrink-0 text-muted"
                  />
                  <span class="shrink-0 font-medium text-highlighted">System #{{ blk.index + 1 }}</span>
                  <UBadge color="neutral" variant="outline" size="xs" class="shrink-0 font-mono tabular-nums">
                    {{ blk.charLength.toLocaleString() }} chars
                  </UBadge>
                  <span v-if="!expandedSystemBlocks[blk.index]" class="truncate text-muted">{{ blk.preview }}</span>
                </div>
                <span class="shrink-0 text-[11px] font-medium text-primary">
                  {{ expandedSystemBlocks[blk.index] ? text('收起', 'Collapse') : text('展开全文', 'Expand') }}
                </span>
              </button>
              <pre
                v-if="expandedSystemBlocks[blk.index]"
                class="max-h-96 overflow-auto border-t border-default bg-muted/25 p-4 font-mono text-[11px] leading-5 text-default whitespace-pre-wrap break-words"
              >{{ blk.content }}</pre>
            </div>
          </div>
        </section>

        <!-- 2. Tool Definitions (Collapsed by default!) -->
        <section v-if="detail.tools?.length" class="overflow-hidden rounded-xl border border-default bg-default">
          <button
            type="button"
            class="flex w-full cursor-pointer items-center justify-between bg-muted/20 px-4 py-2.5 text-left transition-colors hover:bg-muted/35"
            @click="toolsExpanded = !toolsExpanded"
          >
            <div class="flex items-center gap-2 font-semibold text-highlighted">
              <UIcon :name="toolsExpanded ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'" class="size-3.5 text-muted" />
              <span>{{ text('Tools 工具定义（默认折叠）', 'Tool Definitions (Collapsed by default)') }}</span>
              <UBadge color="warning" variant="soft" size="xs" class="tabular-nums">{{ detail.tools.length }} tools</UBadge>
            </div>
            <span class="text-[11px] font-medium text-primary">
              {{ toolsExpanded ? text('收起', 'Collapse') : text('展开 JSON Schema', 'Expand JSON Schema') }}
            </span>
          </button>
          <div v-if="toolsExpanded" class="border-t border-default p-3">
            <VJsonViewer :value="detail.tools" title="tools" max-height="22rem" />
          </div>
        </section>

        <!-- 3. Request Messages -->
        <section class="overflow-hidden rounded-xl border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-4 py-2.5">
            <div class="flex items-center gap-2 font-semibold text-highlighted">
              <UIcon name="i-lucide-message-square-text" class="size-4 text-primary" />
              <span>{{ text('请求消息序列 (Prompt)', 'Request Messages') }}</span>
            </div>
            <UBadge color="neutral" variant="soft" size="xs" class="tabular-nums">{{ detail.messages?.length || 0 }}</UBadge>
          </header>
          <div v-if="detail.messages?.length" class="divide-y divide-default">
            <div v-for="(msg, idx) in detail.messages" :key="idx" class="space-y-2 p-4">
              <div class="flex items-center justify-between">
                <UBadge
                  :color="msg.role === 'user' ? 'primary' : msg.role === 'tool' ? 'warning' : 'neutral'"
                  variant="soft"
                  size="xs"
                >
                  {{ msg.role }}
                </UBadge>
                <span class="font-mono text-[10px] text-dimmed tabular-nums">{{ msg.charLength.toLocaleString() }} chars</span>
              </div>
              <pre v-if="msg.content" class="max-h-72 overflow-auto font-mono text-[11px] leading-5 text-default whitespace-pre-wrap break-words">{{ msg.content }}</pre>
              <VJsonViewer v-if="msg.toolCalls?.length" :value="msg.toolCalls" title="tool_calls" max-height="14rem" />
            </div>
          </div>
          <p v-else class="p-4 text-muted">{{ text('无独立非系统消息或内容未记录', 'No non-system messages recorded') }}</p>
        </section>

        <!-- 4. Assistant Response / Error Details -->
        <section class="overflow-hidden rounded-xl border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-4 py-2.5">
            <div class="flex items-center gap-2 font-semibold text-highlighted">
              <UIcon name="i-lucide-bot" class="size-4 text-success" />
              <span>{{ text('模型回答 (Response)', 'Assistant Response') }}</span>
            </div>
            <UBadge v-if="detail.stream" color="info" variant="subtle" size="xs">{{ text('流式拼装结果', 'Assembled SSE') }}</UBadge>
          </header>
          <div class="p-4">
            <div v-if="detail.responseMessage" class="space-y-3">
              <pre
                v-if="detail.responseMessage.content"
                class="max-h-96 overflow-auto rounded-lg border border-default bg-muted/20 p-3.5 font-mono text-[11px] leading-5 text-default whitespace-pre-wrap break-words"
              >{{ detail.responseMessage.content }}</pre>
              <VJsonViewer
                v-if="detail.responseMessage.toolCalls?.length"
                :value="detail.responseMessage.toolCalls"
                title="Tool Calls"
                max-height="16rem"
              />
            </div>
            <div v-else-if="detail.errorDetails" class="space-y-2.5">
              <UAlert color="error" variant="soft" icon="i-lucide-circle-alert" :title="text('推理请求失败详情', 'Inference Error Details')" />
              <VJsonViewer :value="detail.errorDetails" title="error_details" max-height="16rem" />
            </div>
            <p v-else class="text-muted">{{ text('无响应内容', 'No response payload') }}</p>
          </div>
        </section>
      </div>
    </template>
  </USlideover>
</template>
