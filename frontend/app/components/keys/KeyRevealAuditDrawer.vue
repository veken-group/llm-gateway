<script setup lang="ts">
import type { KeyRevealAuditDTO } from '~/types/api'

const open = defineModel<boolean>('open', { required: true })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const toast = useToast()

const loading = ref(false)
const items = ref<KeyRevealAuditDTO[]>([])
const total = ref(0)

async function loadAudits() {
  loading.value = true
  try {
    const res = await api.listKeyRevealAudits({ page: 1, pageSize: 50 })
    items.value = res.items || []
    total.value = res.total || 0
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

watch(open, (val) => {
  if (val) void loadAudits()
})

function outcomeColor(outcome: string): 'success' | 'error' | 'warning' | 'neutral' {
  if (outcome === 'succeeded') return 'success'
  if (outcome === 'denied_rate_limit' || outcome === 'denied_password') return 'error'
  if (outcome === 'denied_step_up' || outcome === 'denied_revoked') return 'warning'
  return 'neutral'
}

function outcomeLabel(outcome: string): string {
  const map: Record<string, [string, string]> = {
    succeeded: ['成功', 'Succeeded'],
    denied_password: ['密码错误', 'Wrong Password'],
    denied_step_up: ['鉴权缺失/过期', 'Step-Up Invalid'],
    denied_rate_limit: ['触发限流锁定', 'Rate Limited'],
    denied_revoked: ['Key 已吊销', 'Revoked'],
    denied_unavailable: ['密文不可用', 'Unavailable']
  }
  const pair = map[outcome]
  return pair ? text(pair[0], pair[1]) : outcome
}

function actionLabel(action: string): string {
  if (action === 'step_up_auth') return text('二次鉴权', 'Step-Up Auth')
  if (action === 'reveal_copy') return text('复制明文 Key', 'Reveal / Copy')
  return action
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="text('明文密钥查看与复制安全审计', 'Key Reveal Security Audit')"
    :description="text('记录全部二次鉴权及明文复制操作（永不存储明文密钥）。', 'Audit log of all step-up verifications and plaintext key reveals.')"
    :ui="{ content: 'w-full max-w-2xl' }"
  >
    <template #body>
      <div class="space-y-3">
        <div class="flex items-center justify-between">
          <span class="text-xs text-muted">
            {{ text(`共 ${total} 条审计记录（展示最近 50 条）`, `${total} audit records (latest 50)`) }}
          </span>
          <UButton
            size="xs"
            color="neutral"
            variant="outline"
            icon="i-lucide-refresh-cw"
            :loading="loading"
            :label="text('刷新', 'Refresh')"
            @click="loadAudits"
          />
        </div>

        <div v-if="!loading && !items.length" class="rounded-lg border border-dashed border-default py-12 text-center text-xs text-muted">
          {{ text('暂无密钥查看审计记录', 'No key reveal audit entries yet') }}
        </div>

        <div v-else class="divide-y divide-default overflow-hidden rounded-lg border border-default">
          <div v-for="row in items" :key="row.id" class="flex flex-col gap-1.5 bg-default p-3 text-xs">
            <div class="flex flex-wrap items-center gap-2">
              <UBadge :color="outcomeColor(row.outcome)" variant="subtle" size="xs">
                {{ outcomeLabel(row.outcome) }}
              </UBadge>
              <UBadge color="neutral" variant="outline" size="xs">
                {{ actionLabel(row.action) }}
              </UBadge>
              <span class="font-mono font-medium text-highlighted">{{ row.adminUsername }}</span>
              <span v-if="row.virtualKeyAlias" class="text-muted">
                → <strong class="font-medium text-highlighted">{{ row.virtualKeyAlias }}</strong>
              </span>
              <span class="ms-auto text-[11px] text-muted tabular-nums">{{ formatTime(row.createdAt) }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-3 text-[11px] text-muted">
              <span class="font-mono">IP: {{ row.clientIp || '—' }}</span>
              <span v-if="row.reason" class="truncate text-toned">{{ text('原因：', 'Reason: ') }}{{ row.reason }}</span>
            </div>
          </div>
        </div>
      </div>
    </template>
  </USlideover>
</template>
