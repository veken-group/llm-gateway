<script setup lang="ts">
import { en, zh_cn } from '@nuxt/ui/locale'
import type { RouteLocationNormalizedLoaded } from 'vue-router'

const resolveTabKey = (pageRoute: RouteLocationNormalizedLoaded) => pageRoute.path
const shouldTrackTab = (pageRoute: RouteLocationNormalizedLoaded) =>
  !pageRoute.path.startsWith('/login')

const layoutTabs = useLayoutTabs({
  pinnedPaths: ['/'],
  resolveTabKey,
  shouldTrack: shouldTrackTab
})

const pageKey = (pageRoute: RouteLocationNormalizedLoaded) => layoutTabs.getPageKey(pageRoute)
const route = useRoute()
const keepaliveConfig = computed(() =>
  shouldTrackTab(route)
    ? { include: layoutTabs.keepAliveInclude.value, max: 16 }
    : false
)

const app = useApp()
const { locale } = useI18n()
watch(locale, value => app.updateLocale(value as 'zh-CN' | 'en'), { immediate: true })
const uiLocale = computed(() => locale.value === 'en' ? en : zh_cn)
</script>

<template>
  <UTheme
    :props="{
      toaster: { position: 'bottom-right', expand: false, progress: false, duration: 3500 },
      tooltip: { delayDuration: 250, disableHoverableContent: true }
    }"
  >
    <UApp :locale="uiLocale">
      <NuxtLoadingIndicator color="var(--ui-primary)" :height="2" />
      <div class="flex h-full">
        <div class="h-full min-w-0 flex-1 overflow-hidden">
          <NuxtLayout>
            <NuxtPage
              :page-key="pageKey"
              :keepalive="keepaliveConfig"
            />
          </NuxtLayout>
        </div>
      </div>
    </UApp>
  </UTheme>
</template>
