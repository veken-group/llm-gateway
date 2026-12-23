<script setup lang="ts">
import * as z from 'zod'

definePageMeta({ layout: false })

const { text, locale } = useLibraryLocale()
const { setLocale } = useI18n()
const theme = useTheme()
const route = useRoute()
const session = useGatewaySession()
const toast = useToast()

const form = reactive({
  username: 'admin',
  password: ''
})
const showPassword = ref(false)
const loading = ref(false)
const errorMsg = ref('')

const loginSchema = computed(() =>
  z.object({
    username: z.string().trim().min(1, text('请输入管理员账号', 'Enter admin username')),
    password: z.string().min(1, text('请输入登录密码', 'Enter password'))
  })
)

async function onSubmit() {
  errorMsg.value = ''
  loading.value = true
  try {
    await session.login({
      username: form.username.trim(),
      password: form.password
    })
    toast.add({
      title: text('登录成功，正在进入控制台', 'Signed in to llm-gateway Console'),
      icon: 'i-lucide-check-circle-2',
      color: 'success'
    })
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/'
    await navigateTo(redirect)
  } catch (err) {
    errorMsg.value = extractErrorMessage(err, text('登录失败，请检查账号或密码', 'Sign-in failed, please verify credentials'))
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <VLayoutLogin
    variant="centered"
    brand-name="llm-gateway"
    brand-icon="i-lucide-sparkles"
    :title="text('llm-gateway · 算力网关控制台', 'llm-gateway · Compute Gateway')"
  >
    <template #logo>
      <div class="flex items-center gap-2">
        <span class="flex size-7 items-center justify-center rounded-lg bg-primary text-inverted">
          <UIcon name="i-lucide-sparkles" class="size-4" />
        </span>
        <span class="text-sm font-semibold tracking-tight text-highlighted">llm-gateway</span>
      </div>
    </template>

    <template #header-extra>
      <div class="inline-flex items-center gap-0.5 rounded-full border border-default/80 bg-default/85 p-1 shadow-xs backdrop-blur-md">
        <UButton
          size="xs"
          color="neutral"
          variant="ghost"
          :icon="theme.mode.value === 'dark' ? 'i-lucide-sun' : 'i-lucide-moon'"
          :aria-label="text('切换明暗模式', 'Toggle color mode')"
          class="rounded-full"
          @click="theme.mode.value = theme.mode.value === 'dark' ? 'light' : 'dark'"
        />
        <UButton
          size="xs"
          color="neutral"
          variant="ghost"
          icon="i-lucide-languages"
          :label="locale === 'en' ? '中文' : 'EN'"
          class="rounded-full"
          @click="setLocale(locale === 'en' ? 'zh-CN' : 'en')"
        />
      </div>
    </template>

    <div class="space-y-5">
      <div>
        <h3 class="text-[15px] font-semibold tracking-tight text-highlighted">
          {{ text('管理员账号登录', 'Administrator sign in') }}
        </h3>
        <p class="mt-0.5 text-xs text-muted">
          {{ text('Bifrost OSS 数据面 · 多团队模型包与单 Key 并集治理平台', 'Bifrost OSS Data Plane · Multi-Team Package & Key Union Governance') }}
        </p>
      </div>

      <UAlert
        v-if="errorMsg"
        color="error"
        variant="soft"
        icon="i-lucide-circle-alert"
        :title="errorMsg"
      />

      <UForm
        :schema="loginSchema"
        :state="form"
        class="space-y-4"
        @submit="onSubmit"
      >
        <UFormField
          name="username"
          :label="text('管理员账号', 'Admin Username')"
          required
        >
          <UInput
            v-model="form.username"
            size="lg"
            icon="i-lucide-user-round"
            autocomplete="username"
            class="w-full"
            :placeholder="text('输入管理员用户名', 'Enter admin username')"
          />
        </UFormField>

        <UFormField
          name="password"
          :label="text('密码', 'Password')"
          required
        >
          <UInput
            v-model="form.password"
            size="lg"
            icon="i-lucide-lock"
            autocomplete="current-password"
            :type="showPassword ? 'text' : 'password'"
            class="w-full"
            :placeholder="text('输入登录密码', 'Enter password')"
          >
            <template #trailing>
              <UButton
                size="xs"
                color="neutral"
                variant="link"
                :icon="showPassword ? 'i-lucide-eye-off' : 'i-lucide-eye'"
                :aria-label="text('切换密码可见性', 'Toggle password visibility')"
                @click="showPassword = !showPassword"
              />
            </template>
          </UInput>
        </UFormField>

        <UButton
          type="submit"
          block
          size="lg"
          color="primary"
          trailing-icon="i-lucide-arrow-right"
          :loading="loading"
          :label="text('登录控制台', 'Sign in to console')"
        />
      </UForm>
    </div>

    <template #footer>
      <p class="text-[11px] text-dimmed">
        {{ text('企业级 AI 算力网关控制面 · JWT + 会话轮换鉴权', 'Enterprise AI Compute Gateway · JWT + Session Rotation') }}
      </p>
    </template>
  </VLayoutLogin>
</template>
