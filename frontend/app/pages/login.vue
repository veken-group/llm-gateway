<script setup lang="ts">
definePageMeta({ layout: false })

const { text } = useLibraryLocale()
const route = useRoute()
const session = useCloseAiSession()
const toast = useToast()

const form = reactive({
  username: 'admin',
  password: ''
})
const loading = ref(false)
const errorMsg = ref('')

async function onSubmit() {
  errorMsg.value = ''
  if (!form.username.trim() || !form.password) {
    errorMsg.value = text('请输入用户名和密码', 'Please enter username and password')
    return
  }
  loading.value = true
  try {
    await session.login({
      username: form.username.trim(),
      password: form.password
    })
    toast.add({
      title: text('登录成功', 'Signed in'),
      color: 'success'
    })
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/'
    await navigateTo(redirect)
  } catch (err) {
    errorMsg.value = extractErrorMessage(err, text('登录失败，请检查账号密码', 'Sign-in failed'))
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <VLayoutLogin
    variant="centered"
    brand-name="CloseAI"
    brand-icon="i-lucide-sparkles"
    :title="text('算力网关管理平台', 'CloseAI Compute Gateway')"
    :subtitle="text('Bifrost OSS 数据面 · 多团队模型包与单 Key 并集治理控制台', 'Bifrost OSS Data Plane · Multi-Team Package & Key Union Governance')"
    :footer-text="text('企业级 AI 算力网关控制面', 'Enterprise AI Gateway Control Plane')"
  >
    <form class="space-y-4" @submit.prevent="onSubmit">
      <UAlert
        v-if="errorMsg"
        color="error"
        variant="soft"
        icon="i-lucide-alert-circle"
        :title="errorMsg"
      />

      <UFormField :label="text('管理员账号', 'Admin Username')" required>
        <UInput
          v-model="form.username"
          icon="i-lucide-user"
          autocomplete="username"
          :placeholder="text('输入管理员用户名', 'Enter admin username')"
          class="w-full"
        />
      </UFormField>

      <UFormField :label="text('密码', 'Password')" required>
        <UInput
          v-model="form.password"
          type="password"
          icon="i-lucide-lock"
          autocomplete="current-password"
          :placeholder="text('输入登录密码', 'Enter password')"
          class="w-full"
        />
      </UFormField>

      <UButton
        type="submit"
        color="primary"
        block
        size="lg"
        :loading="loading"
        icon="i-lucide-log-in"
        :label="text('登录控制台', 'Sign In')"
      />
    </form>
  </VLayoutLogin>
</template>
