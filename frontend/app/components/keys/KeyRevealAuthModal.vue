<script setup lang="ts">
import { InfraError } from 'v-nuxt-ui/infra'
import type { VirtualKeyDTO } from '~/types/api'

const props = defineProps<{
  targetKey: VirtualKeyDTO | null
  initialPlaintext?: string
}>()

const emit = defineEmits<{
  copied: [alias: string]
}>()

const open = defineModel<boolean>('open', { required: true })

const { text } = useLibraryLocale()
const api = useGatewayApi()
const stepUp = useStepUpAuth()
const toast = useToast()

const password = ref('')
const reason = ref('')
const submitting = ref(false)
const errorMsg = ref('')
const revealedPlaintext = ref('')
const autoCopied = ref(false)
const clearCountdown = ref(0)

let clearTimer: ReturnType<typeof setInterval> | null = null

function stopClearTimer() {
  if (clearTimer) {
    clearInterval(clearTimer)
    clearTimer = null
  }
}

function resetState() {
  stopClearTimer()
  password.value = ''
  reason.value = ''
  errorMsg.value = ''
  revealedPlaintext.value = ''
  autoCopied.value = false
  clearCountdown.value = 0
}

function startClearCountdown() {
  stopClearTimer()
  clearCountdown.value = 15
  clearTimer = setInterval(() => {
    clearCountdown.value -= 1
    if (clearCountdown.value <= 0) {
      open.value = false
    }
  }, 1000)
}

watch(open, (val) => {
  if (!val) {
    resetState()
    return
  }
  errorMsg.value = ''
  password.value = ''
  if (props.initialPlaintext) {
    revealedPlaintext.value = props.initialPlaintext
    autoCopied.value = false
    startClearCountdown()
  } else {
    revealedPlaintext.value = ''
    autoCopied.value = false
  }
})

onBeforeUnmount(() => {
  stopClearTimer()
})

async function handleVerifyAndReveal() {
  if (!props.targetKey) return
  if (!password.value.trim()) {
    errorMsg.value = text('请输入当前管理员登录密码', 'Please enter your admin password')
    return
  }
  submitting.value = true
  errorMsg.value = ''
  try {
    const stepToken = await stepUp.verify(password.value)
    password.value = ''
    const res = await api.revealKey(props.targetKey.id, stepToken, reason.value.trim())
    revealedPlaintext.value = res.plaintextKey
    const ok = await writeClipboardText(res.plaintextKey)
    autoCopied.value = ok
    startClearCountdown()
    if (ok) {
      emit('copied', props.targetKey.alias)
      toast.add({
        title: text(`已通过二次鉴权并复制「${props.targetKey.alias}」的明文 Key`, `Verified & copied key "${props.targetKey.alias}"`),
        description: text('本次查看已记入安全审计日志；2 分钟内可免密复制其他 Key。', 'Recorded in security audit log; unlocked for 2 minutes.'),
        color: 'success',
        icon: 'i-lucide-shield-check'
      })
    }
  } catch (err) {
    if (err instanceof InfraError && err.reason === 'auth.step_up_required') {
      stepUp.clearLocal()
    }
    errorMsg.value = extractErrorMessage(err, text('二次鉴权失败，请检查密码后重试', 'Verification failed'))
  } finally {
    submitting.value = false
  }
}

async function copyNow() {
  if (!revealedPlaintext.value || !props.targetKey) return
  const ok = await writeClipboardText(revealedPlaintext.value)
  if (ok) {
    autoCopied.value = true
    emit('copied', props.targetKey.alias)
    toast.add({
      title: text(`已复制「${props.targetKey.alias}」完整明文 Key`, `Copied key "${props.targetKey.alias}"`),
      color: 'success',
      icon: 'i-lucide-check'
    })
  } else {
    toast.add({
      title: text('浏览器拦截了自动复制，请手动选中上方明文按 Ctrl+C 复制', 'Copy blocked by browser; please select and press Ctrl+C'),
      color: 'warning'
    })
  }
}
</script>

<template>
  <UModal
    v-model:open="open"
    :title="revealedPlaintext
      ? text('已通过二次鉴权 · 明文密钥临时展示', 'Verified · Temporary Key Reveal')
      : text('敏感操作二次鉴权', 'Step-Up Verification Required')"
    :ui="{ content: 'sm:max-w-md' }"
  >
    <template #body>
      <!-- Phase 1: Re-authentication challenge -->
      <form v-if="!revealedPlaintext" class="space-y-4" @submit.prevent="handleVerifyAndReveal">
        <UAlert
          color="warning"
          variant="soft"
          icon="i-lucide-shield-alert"
          :title="text('查看/复制脱敏 Virtual Key 需验证管理员身份', 'Admin re-authentication required')"
          :description="text('验证通过后签发 2 分钟内存态短期令牌（刷新即失效），每次查看均记录操作人、IP 与时间到安全审计表。', 'Issues a 2-minute memory-only step-up token. Every access is recorded in the security audit log.')"
        />

        <div v-if="targetKey" class="rounded-lg border border-default bg-muted/25 p-3 text-xs">
          <div class="flex items-center justify-between gap-2">
            <span class="text-muted">{{ text('目标 Key', 'Target Key') }}</span>
            <span class="font-semibold text-highlighted">{{ targetKey.alias }}</span>
          </div>
          <div class="mt-1.5 flex items-center justify-between gap-2">
            <span class="text-muted">{{ text('脱敏前缀', 'Masked Prefix') }}</span>
            <span class="font-mono text-toned">{{ targetKey.keyPrefix }}</span>
          </div>
          <div class="mt-1.5 flex items-center justify-between gap-2">
            <span class="text-muted">{{ text('当前操作管理员', 'Admin Account') }}</span>
            <span class="font-mono text-highlighted">{{ api.session.user.value?.username || 'admin' }}</span>
          </div>
        </div>

        <UFormField :label="text('管理员登录密码', 'Admin Password')" required>
          <UInput
            v-model="password"
            type="password"
            autocomplete="current-password"
            autofocus
            icon="i-lucide-lock"
            :placeholder="text('请输入当前管理员密码', 'Enter current admin password')"
            class="w-full"
          />
        </UFormField>

        <UFormField :label="text('查看/复制原因（选填，写入安全审计）', 'Reason (optional, logged to audit)')">
          <UInput
            v-model="reason"
            :placeholder="text('例如：分发给员工本人 / 排查接入问题', 'e.g. Distribute to owner / troubleshoot client')"
            class="w-full"
          />
        </UFormField>

        <UAlert
          v-if="errorMsg"
          color="error"
          variant="soft"
          icon="i-lucide-circle-alert"
          :title="errorMsg"
        />

        <div class="flex justify-end gap-2 pt-1">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="open = false" />
          <UButton
            type="submit"
            color="primary"
            icon="i-lucide-shield-check"
            :loading="submitting"
            :label="text('验证并复制明文 Key', 'Verify & Copy Key')"
          />
        </div>
      </form>

      <!-- Phase 2: Revealed plaintext with guaranteed synchronous copy button -->
      <div v-else class="space-y-4">
        <UAlert
          :color="autoCopied ? 'success' : 'info'"
          variant="soft"
          :icon="autoCopied ? 'i-lucide-check-circle-2' : 'i-lucide-copy'"
          :title="autoCopied
            ? text('明文密钥已复制到剪贴板', 'Plaintext key copied to clipboard')
            : text('鉴权已通过，请点击下方按钮复制明文密钥', 'Verified — click below to copy plaintext key')"
          :description="text(`出于安全考虑，此弹窗将在 ${clearCountdown} 秒后自动关闭并清空内存中的明文。`, `For security, this dialog auto-closes and clears memory in ${clearCountdown}s.`)"
        />

        <div v-if="targetKey" class="space-y-2 rounded-lg border border-default bg-muted/25 p-3.5">
          <div class="flex items-center justify-between text-xs text-muted">
            <span>{{ targetKey.alias }}</span>
            <UBadge color="success" variant="subtle" size="xs" class="tabular-nums">
              {{ clearCountdown }}s
            </UBadge>
          </div>
          <VSensitiveText
            :value="revealedPlaintext"
            default-visible
            copyable
            mono
            class="text-xs font-semibold text-highlighted"
          />
        </div>

        <div class="flex justify-end gap-2">
          <UButton
            color="primary"
            variant="soft"
            icon="i-lucide-copy"
            :label="text('复制明文 Key', 'Copy Plaintext Key')"
            @click="copyNow"
          />
          <UButton color="neutral" variant="outline" :label="text('关闭', 'Close')" @click="open = false" />
        </div>
      </div>
    </template>
  </UModal>
</template>
