<script setup lang="ts">
defineOptions({ name: 'LlmGatewayUsersRedirectPage' })

const route = useRoute()

onMounted(() => {
  void navigateTo({ path: '/keys', query: route.query }, { replace: true })
})
</script>

<template>
  <div class="flex flex-1 items-center justify-center p-8 text-xs text-muted">
    <UIcon name="i-lucide-loader-circle" class="me-2 size-4 animate-spin text-primary" />
    <span>正在跳转至人员与 Virtual Key...</span>
  </div>
</template>
