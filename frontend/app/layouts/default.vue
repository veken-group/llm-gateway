<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { setGlobalSidebarMenus } from '#v/composables/useSidebarMenu'

const { text, locale } = useLibraryLocale()
const { setLocale } = useI18n()
const session = useCloseAiSession()
const colorMode = useColorMode()

const bizMenus = computed(() => [
  {
    label: text('概览大盘', 'Overview'),
    shortLabel: text('概览', 'Home'),
    icon: 'i-lucide-layout-dashboard',
    to: '/'
  },
  {
    label: text('模型与供给', 'Models & Supply'),
    shortLabel: text('模型', 'Models'),
    icon: 'i-lucide-cpu',
    children: [
      {
        label: text('Provider 与模型', 'Providers & Models'),
        icon: 'i-lucide-server',
        to: '/models'
      },
      {
        label: text('模型包治理', 'Model Packages'),
        icon: 'i-lucide-package',
        to: '/packages'
      }
    ]
  },
  {
    label: text('组织与密钥', 'Org & Keys'),
    shortLabel: text('密钥', 'Keys'),
    icon: 'i-lucide-key-round',
    children: [
      {
        label: text('团队管理', 'Teams'),
        icon: 'i-lucide-users',
        to: '/teams'
      },
      {
        label: text('人员与 Virtual Key', 'Users & Virtual Keys'),
        icon: 'i-lucide-shield-check',
        to: '/keys'
      }
    ]
  },
  {
    label: text('观测与审计', 'Observability'),
    shortLabel: text('监控', 'Observe'),
    icon: 'i-lucide-activity',
    children: [
      {
        label: text('用量监控', 'Usage Analytics'),
        icon: 'i-lucide-bar-chart-3',
        to: '/usage'
      },
      {
        label: text('请求与回答审计', 'Audit Logs'),
        icon: 'i-lucide-scroll-text',
        to: '/logs'
      }
    ]
  },
  {
    label: text('网关节点', 'Gateway Nodes'),
    shortLabel: text('节点', 'Nodes'),
    icon: 'i-lucide-network',
    to: '/nodes'
  }
])

watch(bizMenus, items => setGlobalSidebarMenus({ bizMenus: items }), { immediate: true })

const currentUser = computed(() => {
  const u = session.user.value
  return {
    nickname: u?.nickname || u?.username || 'Admin',
    username: u?.username || 'admin'
  }
})

const userMenuItems = computed<DropdownMenuItem[][]>(() => [[
  {
    label: locale.value === 'en' ? '切换到中文' : 'Switch to English',
    icon: 'i-lucide-languages',
    onSelect: () => setLocale(locale.value === 'en' ? 'zh-CN' : 'en')
  },
  {
    label: colorMode.value === 'dark' ? text('浅色模式', 'Light mode') : text('深色模式', 'Dark mode'),
    icon: colorMode.value === 'dark' ? 'i-lucide-sun' : 'i-lucide-moon',
    onSelect: () => {
      colorMode.preference = colorMode.value === 'dark' ? 'light' : 'dark'
    }
  }
]])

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
  <VLayoutDefault
    :user="currentUser"
    :user-menu-items="userMenuItems"
    :on-logout="handleLogout"
    :brand="{ label: 'CloseAI Gateway', icon: 'i-lucide-sparkles' }"
    tabs
    :pinned-tab-paths="['/']"
    :resolve-tab-key="(r: RouteLocationNormalizedLoaded) => r.path"
    :should-track-tab="(r: RouteLocationNormalizedLoaded) => !r.path.startsWith('/login')"
  >
    <template #header-tools>
      <div class="flex items-center gap-1.5">
        <UButton
          size="xs"
          color="neutral"
          variant="ghost"
          icon="i-lucide-languages"
          :label="locale === 'en' ? 'EN' : '中'"
          @click="setLocale(locale === 'en' ? 'zh-CN' : 'en')"
        />
        <VLayoutButtonThemePicker />
      </div>
    </template>

    <main id="workspace-content" class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <slot />
    </main>
  </VLayoutDefault>
</template>
