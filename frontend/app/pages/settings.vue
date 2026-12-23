<script setup lang="ts">
import type { ContentNavigationLink } from '@nuxt/ui'

defineOptions({ name: 'LlmGatewaySettingsPage' })

type SectionKey = 'appearance' | 'account' | 'endpoints'

const { text, locale } = useLibraryLocale()
const { setLocale } = useI18n()
const session = useGatewaySession()
const app = useApp()
const config = useRuntimeConfig()

const activeSection = ref<SectionKey>('appearance')
const searchTerm = ref('')

const sectionsMeta = computed<Record<SectionKey, { title: string, desc: string }>>(() => ({
  appearance: {
    title: text('外观与多布局偏好', 'Appearance & layout'),
    desc: text('与外壳「偏好设置」抽屉实时双向同步，自定义主色、中性色、圆角、四态导航布局与切换动效。', 'Bidirectionally synced with the shell Theme Editor for colors, radius, layouts & motion.')
  },
  account: {
    title: text('当前管理员会话与安全', 'Account & session'),
    desc: text('查看当前控制面管理员身份、语言偏好、快速锁屏与会话退出控制。', 'Inspect signed-in admin identity, language preference, lock screen and sign-out controls.')
  },
  endpoints: {
    title: text('数据面 SDK 与客户端接入指南', 'Data Plane SDK Endpoints'),
    desc: text('复制 OpenAI SDK、Claude Code 与 Anthropic SDK 所需的统一网关接入地址。', 'Copy unified Bifrost OSS gateway endpoints for OpenAI SDK, Claude Code & Anthropic SDK.')
  }
}))

const navSchema = computed(() => [
  {
    path: '#group-console',
    title: text('控制台偏好', 'Console Preferences'),
    items: [
      { key: 'appearance' as SectionKey, title: text('外观与布局', 'Appearance & layout'), keywords: 'theme dark light color primary radius layout 主题 颜色 圆角 布局' },
      { key: 'account' as SectionKey, title: text('账号与会话', 'Account & session'), keywords: 'admin user session locale lock logout 账号 会话 锁屏 语言' }
    ]
  },
  {
    path: '#group-gateway',
    title: text('算力网关', 'Compute Gateway'),
    items: [
      { key: 'endpoints' as SectionKey, title: text('SDK 与客户端接入', 'SDK & Client Setup'), keywords: 'openai anthropic claude code curl base url endpoint 接入' }
    ]
  }
])

const filteredNavigation = computed<ContentNavigationLink[]>(() => {
  const q = searchTerm.value.trim().toLowerCase()
  return navSchema.value
    .map(group => ({
      title: group.title,
      path: group.path,
      children: group.items
        .filter(item => !q || item.title.toLowerCase().includes(q) || item.keywords.toLowerCase().includes(q))
        .map(item => ({
          title: item.title,
          path: '',
          active: activeSection.value === item.key,
          onClick: () => {
            activeSection.value = item.key
          }
        }))
    }))
    .filter(group => group.children.length > 0)
})

const mobileSectionOptions = computed(() =>
  navSchema.value.flatMap(g => g.items.map(i => ({ value: i.key, label: `${g.title} · ${i.title}` })))
)

const origin = computed(() =>
  import.meta.client ? window.location.origin : 'http://localhost:18080'
)

const claudeCodeEnvSnippet = computed(() =>
  `export ANTHROPIC_BASE_URL="${origin.value}"
export ANTHROPIC_API_KEY="sk-bf-your-virtual-key"`
)

async function handleLogout() {
  try {
    await session.logout()
  } catch {
    session.clear()
  }
  await navigateTo('/login')
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default lg:flex-row">
    <!-- Left Settings Navigation -->
    <aside class="hidden w-60 shrink-0 flex-col border-e border-default bg-default lg:flex">
      <div class="p-3 pb-2">
        <UInput
          v-model="searchTerm"
          size="sm"
          variant="soft"
          icon="i-lucide-search"
          :placeholder="text('检索设置项...', 'Search settings...')"
          class="w-full"
        >
          <template v-if="searchTerm" #trailing>
            <UButton size="xs" color="neutral" variant="ghost" square icon="i-lucide-x" @click="searchTerm = ''" />
          </template>
        </UInput>
      </div>
      <VScrollArea class="min-h-0 flex-1" viewport-class="px-4 pt-2 pb-5" :enable-horizontal="false">
        <UContentNavigation
          v-if="filteredNavigation.length"
          :collapsible="false"
          :navigation="filteredNavigation"
          highlight
          :ui="{ trigger: 'cursor-default', link: 'cursor-pointer' }"
        />
        <p v-else class="py-8 text-center text-xs text-muted">
          {{ text('未找到匹配的设置项', 'No matching settings') }}
        </p>
      </VScrollArea>
    </aside>

    <!-- Mobile Switcher -->
    <div class="flex shrink-0 items-center justify-between gap-2 border-b border-default bg-default px-4 py-2 lg:hidden">
      <span class="text-xs font-medium text-muted">{{ text('设置分组', 'Section') }}</span>
      <USelect
        :model-value="activeSection"
        size="xs"
        class="w-60"
        :items="mobileSectionOptions"
        @update:model-value="val => { activeSection = val as SectionKey }"
      />
    </div>

    <!-- Main Settings Canvas -->
    <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-muted/25 dark:bg-default">
      <VScrollArea class="min-h-0 flex-1" viewport-class="px-5 py-6 pb-16 sm:px-8" :enable-horizontal="false">
        <div class="mx-auto w-full max-w-3xl space-y-7">
          <header class="space-y-1">
            <h1 class="text-lg font-semibold tracking-tight text-highlighted sm:text-xl">
              {{ sectionsMeta[activeSection].title }}
            </h1>
            <p class="text-xs leading-5 text-muted sm:text-sm">
              {{ sectionsMeta[activeSection].desc }}
            </p>
          </header>

          <!-- 1. Appearance & Multi-Layout ThemeEditor -->
          <div v-if="activeSection === 'appearance'">
            <VLayoutThemeEditor embedded />
          </div>

          <!-- 2. Admin Account & Session -->
          <div v-else-if="activeSection === 'account'" class="space-y-6">
            <VSettingsSection
              :title="text('当前登录身份', 'Signed-in Administrator')"
              :description="text('基于 ronannnn/infra JWT 短令牌与数据库刷新会话管理。', 'Backed by JWT access token and DB refresh session rotation.')"
            >
              <VSettingsRow :label="text('管理员账号', 'Username')">
                <span class="font-mono text-sm font-medium text-highlighted">{{ session.user.value?.username || 'admin' }}</span>
              </VSettingsRow>
              <VSettingsRow :label="text('显示昵称', 'Display Name')">
                <span class="text-sm text-highlighted">{{ session.user.value?.nickname || 'Administrator' }}</span>
              </VSettingsRow>
              <VSettingsRow :label="text('控制面 API 前缀', 'Control Plane API Base')">
                <VCopyableText :value="String(config.public.apiBase || '/api/v1')" mono always-show-icon class="text-xs" />
              </VSettingsRow>
              <VSettingsRow :label="text('界面语言', 'Interface Language')">
                <UToggleGroup
                  :model-value="locale"
                  :items="[
                    { value: 'zh-CN', label: '简体中文' },
                    { value: 'en', label: 'English' }
                  ]"
                  size="xs"
                  color="neutral"
                  active-color="neutral"
                  active-variant="outline"
                  class="gap-0.5 rounded-md bg-muted p-0.5"
                  @update:model-value="val => { if (val === 'zh-CN' || val === 'en') void setLocale(val) }"
                />
              </VSettingsRow>
            </VSettingsSection>

            <VSettingsSection
              :title="text('终端安全操作', 'Session Controls')"
              :description="text('临时离开工位时可锁定控制台，或直接吊销当前刷新会话退出登录。', 'Lock screen temporarily or revoke your current refresh session.')"
            >
              <VSettingsRow
                :label="text('锁定工作台屏幕', 'Lock Console Screen')"
                :description="text('快捷键 Alt + L，支持 6 位 PIN 或密码解锁', 'Shortcut Alt+L with PIN or password unlock')"
              >
                <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-lock" :label="text('立即锁屏', 'Lock Now')" @click="app.lockScreen()" />
              </VSettingsRow>
              <VSettingsRow
                :label="text('退出当前会话', 'Sign Out')"
                :description="text('调用 /api/v1/auth/logout 吊销服务端刷新令牌', 'Calls /api/v1/auth/logout to revoke server refresh token')"
              >
                <UButton size="xs" color="error" variant="soft" icon="i-lucide-log-out" :label="text('退出登录', 'Sign Out')" @click="handleLogout" />
              </VSettingsRow>
            </VSettingsSection>
          </div>

          <!-- 3. Data Plane SDK Endpoints -->
          <div v-else class="space-y-6">
            <VSettingsSection
              :title="text('统一推理接入端点（Bifrost OSS 数据面）', 'Unified Inference Endpoints')"
              :description="text('所有推理请求经 Nginx 零缓冲反代直连 Bifrost OSS，携带 Virtual Key 即可按并集策略放行。', 'Inference traffic routes directly to Bifrost OSS with SSE zero-buffering and Virtual Key enforcement.')"
            >
              <VSettingsRow
                label="OpenAI Compatible Base URL"
                :description="text('支持 /v1/chat/completions 与 /v1/responses', 'Supports /v1/chat/completions & /v1/responses')"
              >
                <VCopyableText :value="`${origin}/v1`" mono always-show-icon class="text-xs" />
              </VSettingsRow>
              <VSettingsRow
                label="Anthropic Messages Endpoint"
                :description="text('兼容 Claude Code 与 Anthropic 官方 SDK', 'Compatible with Claude Code & Anthropic SDK')"
              >
                <VCopyableText :value="`${origin}/v1/messages`" mono always-show-icon class="text-xs" />
              </VSettingsRow>
              <VSettingsRow
                :label="text('鉴权 Header', 'Auth Headers')"
                :description="text('任选其一携带 Virtual Key (sk-bf-...)', 'Send Virtual Key using any supported header')"
              >
                <div class="flex flex-wrap justify-end gap-1.5 font-mono text-[11px]">
                  <UBadge color="neutral" variant="subtle" size="xs">Authorization: Bearer</UBadge>
                  <UBadge color="neutral" variant="subtle" size="xs">x-api-key</UBadge>
                  <UBadge color="neutral" variant="subtle" size="xs">x-bf-vk</UBadge>
                </div>
              </VSettingsRow>
            </VSettingsSection>

            <VSettingsSection
              :title="text('Claude Code 快速配置示例', 'Claude Code Quick Setup')"
              :description="text('在终端导出以下环境变量即可接入 llm-gateway 算力网关。', 'Export these environment variables in your shell to connect Claude Code.')"
            >
              <div class="py-4">
                <pre class="overflow-x-auto rounded-lg border border-default bg-muted/30 p-3.5 font-mono text-xs leading-6 text-highlighted">{{ claudeCodeEnvSnippet }}</pre>
              </div>
            </VSettingsSection>
          </div>
        </div>
      </VScrollArea>
    </div>
  </div>
</template>
