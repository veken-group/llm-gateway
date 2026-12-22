<script setup lang="ts">
import type { NuxtError } from '#app'

const props = defineProps<{ error: NuxtError }>()
const { text } = useLibraryLocale()
const statusCode = computed(() => props.error?.statusCode || 500)
const title = computed(() =>
  statusCode.value === 403
    ? text('暂无访问权限', 'Access denied')
    : statusCode.value === 404
      ? text('页面不存在', 'Page not found')
      : text('服务暂时异常', 'Something went wrong')
)
</script>

<template>
  <UApp>
    <VStatusPage
      full-height
      :status="statusCode"
      :code="`HTTP ${statusCode}`"
      :title="title"
      :description="props.error?.statusMessage"
    >
      <template #actions>
        <UButton
          color="primary"
          icon="i-lucide-layout-dashboard"
          :label="text('返回概览大盘', 'Back to overview')"
          @click="clearError({ redirect: '/' })"
        />
      </template>
    </VStatusPage>
  </UApp>
</template>
