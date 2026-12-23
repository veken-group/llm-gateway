import type { NotificationCenterItem } from '#v/components/feedback/NotificationCenter.vue'

export function useGatewayAlerts() {
  const { text } = useLibraryLocale()
  const api = useGatewayApi()

  const readIds = useState<string[]>('llm-gateway-read-alert-ids', () => [])
  const clearedIds = useState<string[]>('llm-gateway-cleared-alert-ids', () => [])
  const rawItems = useState<NotificationCenterItem[]>('llm-gateway-alert-items', () => [])
  const loading = useState<boolean>('llm-gateway-alert-loading', () => false)

  async function refreshAlerts() {
    if (!api.session.authenticated.value) return
    loading.value = true
    try {
      const [nodesRes, tasksRes, keysRes] = await Promise.allSettled([
        api.listNodes(),
        api.listSyncTasks({ page: 1, pageSize: 20, status: 'failed' }),
        api.listKeys({ syncStatus: 'failed' })
      ])

      const next: NotificationCenterItem[] = []

      if (nodesRes.status === 'fulfilled') {
        for (const n of nodesRes.value.items || []) {
          if (n.healthStatus === 'unhealthy') {
            next.push({
              id: `node-unhealthy-${n.id}`,
              category: 'node',
              title: text(`网关节点异常：${n.name}`, `Unhealthy node: ${n.name}`),
              description: n.lastError || n.baseUrl,
              time: formatTime(n.lastHealthCheckAt),
              icon: 'i-lucide-server-crash',
              read: readIds.value.includes(`node-unhealthy-${n.id}`),
              to: '/nodes',
              tone: 'error'
            })
          }
        }
      }

      if (tasksRes.status === 'fulfilled') {
        for (const t of (tasksRes.value.items || []).slice(0, 6)) {
          next.push({
            id: `task-failed-${t.id}`,
            category: 'sync',
            title: text(`同步任务失败 #${t.id} (${t.taskType})`, `Sync task failed #${t.id}`),
            description: t.lastError || `${t.entityType} #${t.entityId} → node #${t.gatewayNodeId}`,
            time: formatTime(t.updatedAt),
            icon: 'i-lucide-refresh-cw-off',
            read: readIds.value.includes(`task-failed-${t.id}`),
            to: '/sync-tasks',
            tone: 'warning'
          })
        }
      }

      if (keysRes.status === 'fulfilled') {
        for (const k of (keysRes.value.items || []).slice(0, 5)) {
          next.push({
            id: `key-sync-${k.id}`,
            category: 'key',
            title: text(`Virtual Key 同步异常：${k.alias}`, `Key sync issue: ${k.alias}`),
            description: k.lastSyncError || `${k.teamName || 'No team'} · ${k.syncStatus}`,
            time: formatTime(k.updatedAt),
            icon: 'i-lucide-key-round',
            read: readIds.value.includes(`key-sync-${k.id}`),
            to: '/keys',
            tone: 'warning'
          })
        }
      }

      if (!next.length) {
        next.push({
          id: 'system-healthy',
          category: 'system',
          title: text('所有 Bifrost 节点与策略同步正常', 'All Bifrost nodes & policy syncs healthy'),
          description: text('控制面与数据面策略保持一致，后台对账 Worker 正常运行。', 'Control plane and data plane policies are in sync.'),
          time: text('实时', 'Live'),
          icon: 'i-lucide-check-circle-2',
          read: true,
          tone: 'success'
        })
      }

      rawItems.value = next.filter(item => !clearedIds.value.includes(item.id))
    } finally {
      loading.value = false
    }
  }

  function markRead(id: string) {
    if (!readIds.value.includes(id)) {
      readIds.value = [...readIds.value, id]
    }
    rawItems.value = rawItems.value.map(item => item.id === id ? { ...item, read: true } : item)
  }

  function markAllRead() {
    readIds.value = Array.from(new Set([...readIds.value, ...rawItems.value.map(i => i.id)]))
    rawItems.value = rawItems.value.map(item => ({ ...item, read: true }))
  }

  function clearRead() {
    const toClear = rawItems.value.filter(i => i.read && i.id !== 'system-healthy').map(i => i.id)
    clearedIds.value = Array.from(new Set([...clearedIds.value, ...toClear]))
    rawItems.value = rawItems.value.filter(i => !toClear.includes(i.id))
  }

  return {
    items: rawItems,
    loading,
    refreshAlerts,
    markRead,
    markAllRead,
    clearRead
  }
}
