<script setup lang="ts">
const props = defineProps<{
  alias: string
  plaintextKey: string
  reason: 'created' | 'rotated'
}>()

const open = defineModel<boolean>('open', { required: true })
const { text } = useLibraryLocale()
const toast = useToast()

const snippetTab = ref<'openai' | 'anthropic'>('openai')

const origin = computed(() =>
  import.meta.client ? window.location.origin : 'http://localhost:18080'
)

const curlSnippet = computed(() => {
  if (snippetTab.value === 'anthropic') {
    return `curl -X POST ${origin.value}/v1/messages \\
  -H "x-api-key: ${props.plaintextKey}" \\
  -H "anthropic-version: 2023-06-01" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"anthropic/claude-sonnet-4-5","max_tokens":256,"messages":[{"role":"user","content":"Hello"}]}'`
  }
  return `curl -X POST ${origin.value}/v1/chat/completions \\
  -H "Authorization: Bearer ${props.plaintextKey}" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"mock-openai/model-a","messages":[{"role":"user","content":"Hello"}]}'`
})

async function copySnippet() {
  const ok = await writeClipboardText(curlSnippet.value)
  if (ok) {
    toast.add({ title: text('调用示例已复制', 'cURL snippet copied'), color: 'success', icon: 'i-lucide-check' })
  } else {
    toast.add({ title: text('复制失败', 'Failed to copy'), color: 'error' })
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :dismissible="false"
    :title="reason === 'rotated'
      ? text('Virtual Key 已轮换（明文仅展示一次）', 'Virtual Key Rotated (Shown Once)')
      : text('Virtual Key 签发成功（明文仅展示一次）', 'Virtual Key Issued (Shown Once)')"
    :ui="{ content: 'sm:max-w-xl' }"
  >
    <template #body>
      <div class="space-y-4">
        <UAlert
          color="warning"
          variant="soft"
          icon="i-lucide-shield-alert"
          :title="text('请立即复制并妥善保存此明文密钥', 'Copy and save this secret key now')"
          :description="text('控制面数据库仅持久化 SHA-256 哈希与脱敏前缀，关闭此对话框后将无法再次查看明文。', 'Only the SHA-256 hash and masked prefix are persisted; closing this modal hides the secret permanently.')"
        />

        <div class="space-y-1.5 rounded-lg border border-default bg-muted/25 p-3.5">
          <div class="flex items-center justify-between text-xs text-muted">
            <span>{{ text('Key 别名', 'Key Alias') }}</span>
            <span class="font-mono font-medium text-highlighted">{{ alias }}</span>
          </div>
          <div class="pt-1">
            <VSensitiveText
              :value="plaintextKey"
              default-visible
              copyable
              mono
              class="text-sm font-semibold text-highlighted"
            />
          </div>
        </div>

        <div class="overflow-hidden rounded-lg border border-default">
          <div class="flex items-center justify-between gap-2 border-b border-default bg-muted/30 px-3 py-1.5">
            <div class="flex items-center gap-1">
              <UButton
                size="xs"
                :color="snippetTab === 'openai' ? 'primary' : 'neutral'"
                :variant="snippetTab === 'openai' ? 'soft' : 'ghost'"
                label="OpenAI /v1/chat/completions"
                @click="snippetTab = 'openai'"
              />
              <UButton
                size="xs"
                :color="snippetTab === 'anthropic' ? 'primary' : 'neutral'"
                :variant="snippetTab === 'anthropic' ? 'soft' : 'ghost'"
                label="Anthropic /v1/messages"
                @click="snippetTab = 'anthropic'"
              />
            </div>
            <UButton
              size="xs"
              color="neutral"
              variant="ghost"
              icon="i-lucide-copy"
              :label="text('复制命令', 'Copy')"
              @click="copySnippet"
            />
          </div>
          <pre class="overflow-x-auto bg-default p-3 font-mono text-[11px] leading-5 text-toned whitespace-pre-wrap break-all">{{ curlSnippet }}</pre>
        </div>
      </div>
    </template>
    <template #footer>
      <div class="flex w-full justify-end">
        <UButton color="primary" icon="i-lucide-check" :label="text('我已妥善保存', 'I have saved this key')" @click="open = false" />
      </div>
    </template>
  </UModal>
</template>
