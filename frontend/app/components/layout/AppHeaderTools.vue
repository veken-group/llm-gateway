<script setup lang="ts">
import type { ButtonProps } from '@nuxt/ui'
import type { LayoutMode } from '#v/types/app'
import type { NotificationCenterItem } from '#v/components/feedback/NotificationCenter.vue'

const props = withDefaults(defineProps<{
  inSidebar?: boolean
  popoverSide?: 'top' | 'right' | 'bottom' | 'left'
  needsSearch?: boolean
  size?: ButtonProps['size']
}>(), {
  popoverSide: undefined,
  size: 'sm'
})

const { text, locale } = useLibraryLocale()
const { setLocale } = useI18n()
const { allLinks } = useGatewayNavigation()
const { items: alertItems, refreshAlerts, markRead, markAllRead, clearRead } = useGatewayAlerts()
const app = useApp()
const theme = useTheme()

const commandOpen = useState<boolean>('llm-gateway-command-open', () => false)
const shortcutsOpen = useState<boolean>('llm-gateway-shortcuts-open', () => false)
const changelogOpen = useState<boolean>('llm-gateway-changelog-open', () => false)

const notificationCategories = computed(() => [
  { key: 'node', label: text('节点', 'Nodes') },
  { key: 'sync', label: text('同步', 'Sync') },
  { key: 'key', label: text('密钥', 'Keys') }
])

const showSearchButton = computed(() =>
  props.needsSearch
  ?? (theme.layoutMode.value === 'header'
    || theme.layoutMode.value === 'mixed'
    || app.sidebarCollapsed.value
    || app.isSidebarMobile.value)
)

const verticalTools = computed(() =>
  Boolean(props.inSidebar) && (app.sidebarCollapsed.value || theme.layoutMode.value === 'sidebar-mixed')
)

function handleSelectNotification(item: NotificationCenterItem) {
  markRead(item.id)
  if (item.to) void navigateTo(item.to)
}

function switchLayout(mode: LayoutMode) {
  theme.layoutMode.value = mode
  commandOpen.value = false
}

const commandGroups = computed(() => [
  {
    id: 'pages',
    label: text('页面导航', 'Pages'),
    items: allLinks.value.map(link => ({
      id: `page-${link.to}`,
      label: link.label,
      icon: link.icon,
      suffix: link.to,
      onSelect: () => {
        commandOpen.value = false
        void navigateTo(link.to)
      }
    }))
  },
  {
    id: 'layouts',
    label: text('布局与外观', 'Layouts & appearance'),
    items: [
      { id: 'layout-sidebar', label: text('布局：垂直侧栏 (Sidebar)', 'Layout: Vertical sidebar'), icon: 'i-lucide-panel-left', onSelect: () => switchLayout('sidebar') },
      { id: 'layout-sidebar-mixed', label: text('布局：双列侧栏 (Double Rail)', 'Layout: Double rail sidebar'), icon: 'i-lucide-columns-2', onSelect: () => switchLayout('sidebar-mixed') },
      { id: 'layout-header', label: text('布局：顶部导航 (Top Nav)', 'Layout: Top navigation'), icon: 'i-lucide-panel-top', onSelect: () => switchLayout('header') },
      { id: 'layout-mixed', label: text('布局：混合导航 (Mixed)', 'Layout: Mixed header & sidebar'), icon: 'i-lucide-layout-template', onSelect: () => switchLayout('mixed') },
      {
        id: 'toggle-dark',
        label: theme.mode.value === 'dark' ? text('切换至浅色模式', 'Switch to light mode') : text('切换至深色模式', 'Switch to dark mode'),
        icon: theme.mode.value === 'dark' ? 'i-lucide-sun' : 'i-lucide-moon',
        onSelect: () => {
          theme.mode.value = theme.mode.value === 'dark' ? 'light' : 'dark'
          commandOpen.value = false
        }
      },
      {
        id: 'toggle-locale',
        label: locale.value === 'en' ? '语言：切换到简体中文' : 'Language: Switch to English',
        icon: 'i-lucide-languages',
        onSelect: () => {
          void setLocale(locale.value === 'en' ? 'zh-CN' : 'en')
          commandOpen.value = false
        }
      },
      {
        id: 'lock-screen',
        label: text('锁定屏幕', 'Lock screen'),
        icon: 'i-lucide-lock',
        kbds: ['Alt', 'L'],
        onSelect: () => {
          commandOpen.value = false
          app.lockScreen()
        }
      }
    ]
  },
  {
    id: 'quick',
    label: text('快捷操作', 'Quick actions'),
    items: [
      {
        id: 'refresh-alerts',
        label: text('刷新网关告警状态', 'Refresh gateway alerts'),
        icon: 'i-lucide-refresh-cw',
        onSelect: () => {
          commandOpen.value = false
          void refreshAlerts()
        }
      },
      {
        id: 'shortcuts-guide',
        label: text('查看键盘快捷键清单', 'Keyboard shortcuts'),
        icon: 'i-lucide-keyboard',
        kbds: ['?'],
        onSelect: () => {
          commandOpen.value = false
          shortcutsOpen.value = true
        }
      },
      {
        id: 'release-changelog',
        label: text('查看平台更新日志', 'Platform changelog'),
        icon: 'i-lucide-sparkles',
        onSelect: () => {
          commandOpen.value = false
          changelogOpen.value = true
        }
      }
    ]
  }
])

const shortcutGroups = computed(() => [
  {
    title: text('全局工作台', 'Global workspace'),
    items: [
      { keys: ['meta', 'K'], label: text('打开全局命令与搜索面板', 'Open command palette') },
      { keys: ['meta', 'B'], label: text('展开 / 收起侧边栏', 'Toggle sidebar') },
      { keys: ['Alt', 'L'], label: text('立即锁定工作台屏幕', 'Lock workspace screen') },
      { keys: ['?'], label: text('显示本快捷键指南', 'Show keyboard shortcuts') }
    ]
  },
  {
    title: text('页签与表格', 'Tabs & tables'),
    items: [
      { keys: ['Alt', 'W'], label: text('关闭当前页签', 'Close current tab') },
      { keys: ['Alt', 'R'], label: text('刷新当前页签实例', 'Refresh active tab') },
      { keys: ['J', 'K'], label: text('表格上下行键盘聚焦导航', 'Move focused table row') },
      { keys: ['Enter'], label: text('打开当前聚焦行详情', 'Open focused row detail') },
      { keys: ['Esc'], label: text('退出内容区最大化 / 清空表格选中', 'Restore workspace / clear selection') }
    ]
  }
])

defineShortcuts({
  meta_k: () => {
    commandOpen.value = !commandOpen.value
  },
  meta_b: () => {
    app.sidebarCollapsed.value = !app.sidebarCollapsed.value
  },
  alt_l: () => {
    app.lockScreen()
  },
  '?': () => {
    shortcutsOpen.value = !shortcutsOpen.value
  }
})

onMounted(() => {
  void refreshAlerts()
})
</script>

<template>
  <div
    class="flex shrink-0 items-center"
    :class="verticalTools ? 'flex-col gap-1' : 'gap-0.5'"
  >
    <UTooltip
      v-if="showSearchButton"
      :text="text('全局命令与搜索 (⌘K)', 'Command palette (⌘K)')"
    >
      <UButton
        icon="i-lucide-search"
        :size="props.size"
        color="neutral"
        variant="ghost"
        square
        class="hover:bg-accented/75 active:bg-accented dark:hover:bg-white/10 dark:active:bg-white/15"
        :aria-label="text('全局命令与搜索', 'Command palette')"
        :ui="{ leadingIcon: 'size-4' }"
        @click="commandOpen = true"
      />
    </UTooltip>

    <VNotificationCenter
      :items="alertItems"
      :categories="notificationCategories"
      :side="inSidebar ? (popoverSide ?? 'right') : 'bottom'"
      :size="props.size"
      :title="text('网关告警与通知', 'Gateway Alerts')"
      @select="handleSelectNotification"
      @mark-read="markRead"
      @mark-all-read="markAllRead"
      @clear-read="clearRead"
    />

    <VCommandCenter
      v-model:open="commandOpen"
      :groups="commandGroups"
      :show-trigger="false"
      :enable-meta-k="false"
      :placeholder="text('输入页面名称、布局模式或快捷操作...', 'Search pages, layouts, or actions...')"
    />

    <VShortcutHelp
      v-model:open="shortcutsOpen"
      :groups="shortcutGroups"
      :enable-question-key="false"
    />
  </div>
</template>
