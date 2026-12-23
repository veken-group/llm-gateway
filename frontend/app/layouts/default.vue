<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { setGlobalSidebarMenus } from '#v/composables/useSidebarMenu'

const { text, locale } = useLibraryLocale()
const { setLocale } = useI18n()
const { menus } = useGatewayNavigation()
const session = useGatewaySession()
const app = useApp()

const commandOpen = useState<boolean>('llm-gateway-command-open', () => false)
const shortcutsOpen = useState<boolean>('llm-gateway-shortcuts-open', () => false)
const changelogOpen = useState<boolean>('llm-gateway-changelog-open', () => false)

watch(menus, items => setGlobalSidebarMenus({ bizMenus: items }), { immediate: true })

const currentUser = computed(() => {
  const u = session.user.value
  return {
    nickname: u?.nickname || u?.username || 'Admin',
    username: u?.username || 'admin'
  }
})

const changelogVersions = computed(() => [
  {
    version: 'v2.0.0',
    date: '2026-12-22',
    title: text('全面基于 v-nuxt-ui 体系重构管理控制台', 'Full Console Redesign on v-nuxt-ui'),
    description: text('采用全高贴边资源表格、主从分栏治理工作台、多布局外壳与实时并集权限预览。', 'Rebuilt with full-height resource tables, split governance workbenches, four-mode shell & live union previews.'),
    changes: [
      { type: 'added' as const, text: text('全面接入 VResourceTable（列配置、筛选 AST、排序、密度、卡片/表格切换与导出）', 'Adopted VResourceTable with column settings, AST filters, sorting, density & card views') },
      { type: 'added' as const, text: text('模型包治理与团队管理升级为 VSplitWorkspace 主从分栏工作台，支持 VUnsavedBar 实时保存', 'Upgraded Model Packages & Teams to split master-detail workbenches with VUnsavedBar') },
      { type: 'improved' as const, text: text('集成全局命令面板 (⌘K)、网关告警通知中心、锁屏 (Alt+L) 与四态布局主题编辑器', 'Integrated Command Center (⌘K), live Gateway Alerts, Lock Screen & Theme Editor') }
    ]
  },
  {
    version: 'v1.0.0',
    date: '2026-12-21',
    title: text('llm-gateway 算力网关控制面首版上线', 'llm-gateway Compute Gateway Initial Release'),
    description: text('路线 B：Go 1.26 控制面 + Bifrost OSS v2.9.2 数据面多节点治理与审计闭环。', 'Route B: Go 1.26 control plane + Bifrost OSS v2.9.2 multi-node governance & auditing.'),
    changes: [
      { type: 'added' as const, text: text('实现团队模型包 ∪ 个人额外模型严格正交并集权限计算引擎与自动对账 Worker', 'Shipped orthogonal team-package ∪ key-extra union engine and reconcile worker') },
      { type: 'added' as const, text: text('支持三分项 Token 缓存监控与 130k–200k 长上下文按需折叠审计日志', 'Added 3-bucket token cache analytics and on-demand collapsible audit logs') }
    ]
  }
])

const userMenuItems = computed<DropdownMenuItem[][]>(() => [[
  {
    label: text('系统与外观设置', 'Settings & appearance'),
    icon: 'i-lucide-sliders-horizontal',
    to: '/settings'
  },
  {
    label: text('键盘快捷键 (?)', 'Keyboard shortcuts (?)'),
    icon: 'i-lucide-keyboard',
    onSelect: () => {
      shortcutsOpen.value = true
    }
  },
  {
    label: text('版本更新日志', 'Release changelog'),
    icon: 'i-lucide-sparkles',
    badge: { label: changelogVersions.value[0]?.version ?? '', color: 'neutral', variant: 'subtle' },
    onSelect: () => {
      changelogOpen.value = true
    }
  },
  {
    label: text('锁定屏幕 (Alt+L)', 'Lock screen (Alt+L)'),
    icon: 'i-lucide-lock',
    onSelect: () => app.lockScreen()
  },
  {
    label: locale.value === 'en' ? '切换到中文' : 'Switch to English',
    icon: 'i-lucide-languages',
    onSelect: () => setLocale(locale.value === 'en' ? 'zh-CN' : 'en')
  }
]])

const resolveTabKey = (pageRoute: RouteLocationNormalizedLoaded) => pageRoute.path
const shouldTrackTab = (pageRoute: RouteLocationNormalizedLoaded) =>
  !pageRoute.path.startsWith('/login')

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
    :brand="{ label: 'llm-gateway', icon: 'i-lucide-sparkles' }"
    tabs
    :pinned-tab-paths="['/']"
    :resolve-tab-key="resolveTabKey"
    :should-track-tab="shouldTrackTab"
  >
    <template #sidebar-top>
      <UButton
        size="sm"
        color="neutral"
        variant="soft"
        icon="i-lucide-search"
        block
        class="justify-between text-muted"
        @click="commandOpen = true"
      >
        <span class="truncate text-xs">{{ text('搜索页面或命令...', 'Search / commands...') }}</span>
        <template #trailing>
          <div class="ms-auto flex items-center gap-0.5">
            <UKbd value="meta" size="sm" />
            <UKbd value="K" size="sm" />
          </div>
        </template>
      </UButton>
    </template>

    <template #header-tools="slotProps">
      <LayoutAppHeaderTools v-bind="slotProps" />
    </template>

    <main id="workspace-content" class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
      <slot />
    </main>

    <VChangelogVersion
      v-model:open="changelogOpen"
      hide-trigger
      :page-size="4"
      :versions="changelogVersions"
    />
  </VLayoutDefault>
</template>
