<script setup lang="ts">
import type { ModelDTO, VirtualKeyDTO } from '~/types/api'

const props = defineProps<{
  virtualKey: VirtualKeyDTO | null
  models: ModelDTO[]
}>()

const emit = defineEmits<{
  updated: [key: VirtualKeyDTO]
  sync: [key: VirtualKeyDTO]
}>()

const open = defineModel<boolean>('open', { required: true })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const extraDraftIds = ref<number[]>([])
const modelSearch = ref('')
const saving = ref(false)

watch(
  () => [open.value, props.virtualKey?.id, props.virtualKey?.updatedAt] as const,
  ([isOpen]) => {
    if (isOpen && props.virtualKey) {
      extraDraftIds.value = props.virtualKey.extraModels.map(m => m.id)
      modelSearch.value = ''
    }
  },
  { immediate: true }
)

const savedExtraSet = computed(() => new Set((props.virtualKey?.extraModels || []).map(m => m.id)))
const inheritedSet = computed(() => new Set((props.virtualKey?.inheritedModels || []).map(m => m.id)))

const isDirty = computed(() => {
  if (!props.virtualKey) return false
  if (extraDraftIds.value.length !== savedExtraSet.value.size) return true
  return extraDraftIds.value.some(id => !savedExtraSet.value.has(id))
})

const filteredModels = computed(() => {
  const q = modelSearch.value.trim().toLowerCase()
  if (!q) return props.models
  return props.models.filter(m =>
    m.displayName.toLowerCase().includes(q)
    || m.modelKey.toLowerCase().includes(q)
    || m.fullModelName.toLowerCase().includes(q)
    || m.providerName.toLowerCase().includes(q)
  )
})

// Live computed effective union: Union(TeamPackages) ∪ ExtraModels
const liveEffective = computed(() => {
  if (!props.virtualKey) return []
  const extraSet = new Set(extraDraftIds.value)
  return props.models
    .filter(m => m.isActive && (inheritedSet.value.has(m.id) || extraSet.has(m.id)))
    .map(m => ({
      ...m,
      fromTeam: inheritedSet.value.has(m.id),
      fromExtra: extraSet.has(m.id)
    }))
})

function toggleExtra(id: number) {
  if (props.virtualKey?.revokedAt) return
  extraDraftIds.value = extraDraftIds.value.includes(id)
    ? extraDraftIds.value.filter(x => x !== id)
    : [...extraDraftIds.value, id]
}

function syncBadgeColor(status: string): 'success' | 'warning' | 'error' | 'neutral' {
  if (status === 'synced') return 'success'
  if (status === 'partial_failed' || status === 'pending') return 'warning'
  if (status === 'failed') return 'error'
  return 'neutral'
}

async function saveExtraModels() {
  if (!props.virtualKey) return
  saving.value = true
  try {
    const res = await api.updateKeyExtraModels(props.virtualKey.id, extraDraftIds.value)
    toast.add({
      title: text('个人额外模型已更新并同步至 Bifrost', 'Extra models updated & synced'),
      description: text(
        `当前生效并集共 ${res.key.effectiveModels.length} 个模型（不影响团队其他成员）`,
        `${res.key.effectiveModels.length} effective models active (other team members unaffected)`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    emit('updated', res.key)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <USlideover
    v-model:open="open"
    :title="virtualKey ? `${text('并集权限与额外模型', 'Model Union & Extra Models')} · ${virtualKey.alias}` : ''"
    :description="text('EffectiveModels(Key) = Union(TeamPackages) ∪ KeyExtraModels', 'EffectiveModels(Key) = Union(TeamPackages) ∪ KeyExtraModels')"
    :ui="{ content: 'w-full max-w-2xl' }"
  >
    <template #body>
      <div v-if="virtualKey" class="space-y-5 text-xs">
        <!-- 3-Col Summary Strip -->
        <dl class="grid grid-cols-3 divide-x divide-default overflow-hidden rounded-lg border border-default bg-muted/20">
          <div class="px-3.5 py-2.5">
            <dt class="text-[11px] text-dimmed">{{ text('团队继承 (只读)', 'Team Inherited') }}</dt>
            <dd class="mt-0.5 font-mono text-base font-semibold text-info tabular-nums">
              {{ virtualKey.inheritedModels.length }}
            </dd>
          </div>
          <div class="px-3.5 py-2.5">
            <dt class="text-[11px] text-dimmed">{{ text('个人额外 (独立)', 'Personal Extra') }}</dt>
            <dd class="mt-0.5 font-mono text-base font-semibold text-warning tabular-nums">
              +{{ extraDraftIds.length }}
            </dd>
          </div>
          <div class="px-3.5 py-2.5">
            <dt class="text-[11px] text-dimmed">{{ text('最终生效并集', 'Effective Union') }}</dt>
            <dd class="mt-0.5 font-mono text-base font-semibold text-success tabular-nums">
              {{ liveEffective.length }}
            </dd>
          </div>
        </dl>

        <!-- 1. Inherited Models (Read-Only) -->
        <section class="overflow-hidden rounded-lg border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-3.5 py-2">
            <div class="flex items-center gap-1.5 font-semibold text-highlighted">
              <UIcon name="i-lucide-lock" class="size-3.5 text-info" />
              <span>{{ text('1. 团队默认继承模型', '1. Team Inherited Models') }}</span>
            </div>
            <span class="text-[11px] text-muted" :title="virtualKey.teamName || undefined">{{ virtualKey.teamName ? teamLeafName(virtualKey.teamName) : text('未绑定团队', 'No team') }}</span>
          </header>
          <div class="p-3.5">
            <div v-if="virtualKey.inheritedModels.length" class="flex flex-wrap gap-1.5">
              <UBadge
                v-for="m in virtualKey.inheritedModels"
                :key="m.id"
                color="info"
                variant="subtle"
                size="sm"
                class="font-mono"
              >
                {{ m.fullModelName }}
                <span v-if="m.sourcePackageCodes?.length" class="ms-1 opacity-70">[{{ m.sourcePackageCodes.join(', ') }}]</span>
              </UBadge>
            </div>
            <p v-else class="text-muted">
              {{ text('当前团队尚未分配模型包，或该 Key 未绑定团队。', 'No models inherited from team packages.') }}
            </p>
          </div>
        </section>

        <!-- 2. Personal Extra Models (Editable & Orthogonal) -->
        <section class="overflow-hidden rounded-lg border border-default bg-default">
          <header class="flex flex-wrap items-center justify-between gap-2 border-b border-default bg-muted/20 px-3.5 py-2">
            <div class="flex items-center gap-1.5 font-semibold text-highlighted">
              <UIcon name="i-lucide-plus-circle" class="size-3.5 text-warning" />
              <span>{{ text('2. 个人额外追加模型（改包/换团永不丢失）', '2. Personal Extra Models (Orthogonal)') }}</span>
            </div>
            <UInput
              v-model="modelSearch"
              size="xs"
              icon="i-lucide-search"
              :placeholder="text('过滤模型...', 'Filter...')"
              class="w-40"
            />
          </header>
          <VScrollArea class="max-h-56" :enable-horizontal="false">
            <div class="divide-y divide-default/70">
              <div
                v-for="m in filteredModels"
                :key="m.id"
                role="button"
                tabindex="0"
                class="flex items-center justify-between gap-2 px-3.5 py-2 transition-colors"
                :class="[
                  virtualKey.revokedAt ? 'cursor-not-allowed opacity-60' : 'cursor-pointer hover:bg-muted/40',
                  !m.isActive && 'opacity-50'
                ]"
                @click="toggleExtra(m.id)"
              >
                <div class="flex min-w-0 items-center gap-2.5">
                  <UCheckbox
                    :model-value="extraDraftIds.includes(m.id)"
                    :disabled="!!virtualKey.revokedAt"
                    @click.stop
                    @update:model-value="toggleExtra(m.id)"
                  />
                  <div class="min-w-0">
                    <span class="font-medium text-highlighted">{{ m.displayName }}</span>
                    <span class="ms-2 font-mono text-[11px] text-muted">{{ m.fullModelName }}</span>
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <UBadge v-if="inheritedSet.has(m.id)" color="info" variant="subtle" size="xs">
                    {{ text('团队已含', 'In team') }}
                  </UBadge>
                  <UBadge v-if="extraDraftIds.includes(m.id)" color="warning" variant="soft" size="xs">
                    extra
                  </UBadge>
                  <UBadge v-if="!m.isActive" color="neutral" variant="outline" size="xs">
                    {{ text('已停用', 'Off') }}
                  </UBadge>
                </div>
              </div>
            </div>
          </VScrollArea>
        </section>

        <!-- 3. Final Effective Union Preview -->
        <section class="overflow-hidden rounded-lg border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-3.5 py-2">
            <div class="flex items-center gap-1.5 font-semibold text-highlighted">
              <UIcon name="i-lucide-check-circle-2" class="size-3.5 text-success" />
              <span>{{ text('3. 最终生效并集（下发至 Bifrost 节点）', '3. Final Effective Model Union') }}</span>
            </div>
            <UBadge color="success" variant="soft" size="xs" class="tabular-nums">{{ liveEffective.length }}</UBadge>
          </header>
          <div class="p-3.5">
            <div v-if="liveEffective.length" class="flex flex-wrap gap-1.5">
              <UBadge
                v-for="m in liveEffective"
                :key="m.id"
                color="success"
                variant="soft"
                size="sm"
                class="font-mono"
              >
                {{ m.fullModelName }}
                <span class="ms-1 text-[10px] opacity-75">
                  ({{ m.fromTeam && m.fromExtra ? text('团队+个人', 'team+extra') : m.fromTeam ? text('团队', 'team') : text('个人', 'extra') }})
                </span>
              </UBadge>
            </div>
            <UAlert
              v-else
              color="warning"
              variant="soft"
              icon="i-lucide-ban"
              :title="text('生效并集为空：Bifrost 将按默认拒绝策略拦截全部模型请求 (HTTP 403)', 'Empty union: Bifrost denies all model calls (HTTP 403)')"
            />
          </div>
        </section>

        <!-- 4. Gateway Node Bindings -->
        <section class="overflow-hidden rounded-lg border border-default bg-default">
          <header class="flex items-center justify-between border-b border-default bg-muted/20 px-3.5 py-2">
            <span class="font-semibold text-highlighted">{{ text('多节点同步状态', 'Gateway Node Bindings') }}</span>
            <UButton
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-refresh-cw"
              :label="text('立即重同步', 'Sync Now')"
              @click="emit('sync', virtualKey)"
            />
          </header>
          <div v-if="virtualKey.nodeBindings.length" class="divide-y divide-default">
            <div v-for="b in virtualKey.nodeBindings" :key="b.nodeId" class="px-3.5 py-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="font-medium text-highlighted">{{ b.nodeName }}</span>
                <UBadge :color="syncBadgeColor(b.syncStatus)" variant="subtle" size="xs">{{ b.syncStatus }}</UBadge>
              </div>
              <div class="mt-1 font-mono text-[11px] text-muted">
                VK: {{ b.externalVkId || '—' }} · {{ b.syncedModels.length }} models · {{ formatTime(b.lastSyncedAt) }}
              </div>
              <p v-if="b.lastError" class="mt-1 text-error">{{ b.lastError }}</p>
            </div>
          </div>
          <p v-else class="p-3.5 text-muted">{{ text('暂无网关节点绑定记录', 'No node bindings yet') }}</p>
        </section>
      </div>
    </template>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-2">
        <span v-if="isDirty" class="text-xs font-medium text-warning">
          {{ text('有未保存的额外模型变更', 'Unsaved extra model changes') }}
        </span>
        <span v-else class="text-xs text-muted">
          {{ text('所有更改已与数据库一致', 'In sync with database') }}
        </span>
        <div class="flex items-center gap-2">
          <UButton color="neutral" variant="outline" :label="text('关闭', 'Close')" @click="open = false" />
          <UButton
            color="primary"
            :loading="saving"
            :disabled="!!virtualKey?.revokedAt || !isDirty"
            icon="i-lucide-check"
            :label="text('保存额外模型并同步', 'Save Extra & Sync')"
            @click="saveExtraModels"
          />
        </div>
      </div>
    </template>
  </USlideover>
</template>
