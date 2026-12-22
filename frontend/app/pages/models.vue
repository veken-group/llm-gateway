<script setup lang="ts">
import type { ModelDTO, ProviderDTO } from '~/types/api'

defineOptions({ name: 'CloseAiModelsPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const activeTab = ref<'models' | 'providers'>('models')
const loading = ref(false)
const providers = ref<ProviderDTO[]>([])
const models = ref<ModelDTO[]>([])
const search = ref('')
const filterProviderId = ref<number | undefined>(undefined)

// Provider Modal
const providerModalOpen = ref(false)
const editingProvider = ref<ProviderDTO | null>(null)
const savingProvider = ref(false)
const syncingProviderId = ref<number | null>(null)
const providerForm = reactive({
  name: '',
  displayName: '',
  providerType: 'custom' as 'openai' | 'anthropic' | 'custom',
  baseProviderType: 'openai',
  baseUrl: '',
  apiKey: '',
  allowPrivateNetwork: false,
  isActive: true
})

// Model Modal
const modelModalOpen = ref(false)
const editingModel = ref<ModelDTO | null>(null)
const savingModel = ref(false)
const modelForm = reactive({
  providerId: 0,
  modelKey: '',
  displayName: '',
  upstreamModel: '',
  contextWindow: 128000,
  inputPricePer1m: 0,
  cachedPricePer1m: 0,
  outputPricePer1m: 0,
  isActive: true
})

const filteredModels = computed(() => {
  const q = search.value.trim().toLowerCase()
  return models.value.filter((m) => {
    if (filterProviderId.value && m.providerId !== filterProviderId.value) return false
    if (!q) return true
    return (
      m.modelKey.toLowerCase().includes(q)
      || m.displayName.toLowerCase().includes(q)
      || m.fullModelName.toLowerCase().includes(q)
      || m.providerName.toLowerCase().includes(q)
    )
  })
})

const providerOptions = computed(() =>
  providers.value.map(p => ({ label: `${p.displayName} (${p.name})`, value: p.id }))
)

const tabItems = computed(() => [
  { label: text('模型目录', 'Model Catalog'), value: 'models', icon: 'i-lucide-cpu' },
  { label: text('上游 Provider', 'Upstream Providers'), value: 'providers', icon: 'i-lucide-server' }
])

async function loadAll() {
  loading.value = true
  try {
    const [pRes, mRes] = await Promise.all([api.listProviders(), api.listModels()])
    providers.value = pRes.items || []
    models.value = mRes.items || []
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function openCreateProvider() {
  editingProvider.value = null
  Object.assign(providerForm, {
    name: '',
    displayName: '',
    providerType: 'custom',
    baseProviderType: 'openai',
    baseUrl: '',
    apiKey: '',
    allowPrivateNetwork: false,
    isActive: true
  })
  providerModalOpen.value = true
}

function openEditProvider(p: ProviderDTO) {
  editingProvider.value = p
  Object.assign(providerForm, {
    name: p.name,
    displayName: p.displayName,
    providerType: p.providerType,
    baseProviderType: p.baseProviderType || 'openai',
    baseUrl: p.baseUrl,
    apiKey: '',
    allowPrivateNetwork: p.allowPrivateNetwork,
    isActive: p.isActive
  })
  providerModalOpen.value = true
}

async function saveProvider() {
  if (!providerForm.name.trim() || !providerForm.displayName.trim()) {
    toast.add({ title: text('请填写 Provider 标识和显示名称', 'Provider key and display name are required'), color: 'warning' })
    return
  }
  if (!editingProvider.value && !providerForm.apiKey.trim()) {
    toast.add({ title: text('新增 Provider 必须填写 API Key', 'API key is required for new provider'), color: 'warning' })
    return
  }
  savingProvider.value = true
  try {
    if (editingProvider.value) {
      const payload: Record<string, unknown> = {
        displayName: providerForm.displayName.trim(),
        providerType: providerForm.providerType,
        baseProviderType: providerForm.baseProviderType,
        baseUrl: providerForm.baseUrl.trim(),
        allowPrivateNetwork: providerForm.allowPrivateNetwork,
        isActive: providerForm.isActive
      }
      if (providerForm.apiKey.trim()) payload.apiKey = providerForm.apiKey.trim()
      const res = await api.updateProvider(editingProvider.value.id, payload)
      toast.add({
        title: text('Provider 已更新', 'Provider updated'),
        description: text(
          `同步节点: ${res.syncSummary.succeeded}/${res.syncSummary.total}`,
          `Synced nodes: ${res.syncSummary.succeeded}/${res.syncSummary.total}`
        ),
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
    } else {
      const res = await api.createProvider({
        name: providerForm.name.trim(),
        displayName: providerForm.displayName.trim(),
        providerType: providerForm.providerType,
        baseProviderType: providerForm.baseProviderType,
        baseUrl: providerForm.baseUrl.trim(),
        apiKey: providerForm.apiKey.trim(),
        allowPrivateNetwork: providerForm.allowPrivateNetwork,
        isActive: providerForm.isActive
      })
      toast.add({
        title: text('Provider 已接入', 'Provider created'),
        description: text(
          `同步节点: ${res.syncSummary.succeeded}/${res.syncSummary.total}`,
          `Synced nodes: ${res.syncSummary.succeeded}/${res.syncSummary.total}`
        ),
        color: res.syncSummary.failed > 0 ? 'warning' : 'success'
      })
    }
    providerModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingProvider.value = false
  }
}

async function handleSyncProvider(p: ProviderDTO) {
  syncingProviderId.value = p.id
  try {
    const res = await api.syncProvider(p.id)
    toast.add({
      title: text(`Provider ${p.name} 同步完成`, `Synced ${p.name}`),
      description: `${res.succeeded}/${res.total} ${text('节点成功', 'nodes succeeded')}`,
      color: res.failed > 0 ? 'warning' : 'success'
    })
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    syncingProviderId.value = null
  }
}

async function handleDeleteProvider(p: ProviderDTO) {
  try {
    await api.deleteProvider(p.id)
    toast.add({ title: text('Provider 已删除', 'Provider deleted'), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

function openCreateModel() {
  if (!providers.value.length) {
    toast.add({ title: text('请先添加一个上游 Provider', 'Please add an upstream provider first'), color: 'warning' })
    activeTab.value = 'providers'
    return
  }
  editingModel.value = null
  Object.assign(modelForm, {
    providerId: providers.value[0]?.id || 0,
    modelKey: '',
    displayName: '',
    upstreamModel: '',
    contextWindow: 128000,
    inputPricePer1m: 0,
    cachedPricePer1m: 0,
    outputPricePer1m: 0,
    isActive: true
  })
  modelModalOpen.value = true
}

function openEditModel(m: ModelDTO) {
  editingModel.value = m
  Object.assign(modelForm, {
    providerId: m.providerId,
    modelKey: m.modelKey,
    displayName: m.displayName,
    upstreamModel: m.upstreamModel,
    contextWindow: m.contextWindow,
    inputPricePer1m: m.inputPricePer1m,
    cachedPricePer1m: m.cachedPricePer1m,
    outputPricePer1m: m.outputPricePer1m,
    isActive: m.isActive
  })
  modelModalOpen.value = true
}

async function saveModel() {
  if (!modelForm.modelKey.trim() || !modelForm.displayName.trim()) {
    toast.add({ title: text('请填写模型标识与显示名称', 'Model key and display name are required'), color: 'warning' })
    return
  }
  savingModel.value = true
  try {
    if (editingModel.value) {
      await api.updateModel(editingModel.value.id, {
        displayName: modelForm.displayName.trim(),
        upstreamModel: modelForm.upstreamModel.trim() || modelForm.modelKey.trim(),
        contextWindow: Number(modelForm.contextWindow) || 128000,
        inputPricePer1m: Number(modelForm.inputPricePer1m) || 0,
        cachedPricePer1m: Number(modelForm.cachedPricePer1m) || 0,
        outputPricePer1m: Number(modelForm.outputPricePer1m) || 0,
        isActive: modelForm.isActive
      })
      toast.add({ title: text('模型已更新', 'Model updated'), color: 'success' })
    } else {
      await api.createModel({
        providerId: Number(modelForm.providerId),
        modelKey: modelForm.modelKey.trim(),
        displayName: modelForm.displayName.trim(),
        upstreamModel: modelForm.upstreamModel.trim() || modelForm.modelKey.trim(),
        contextWindow: Number(modelForm.contextWindow) || 128000,
        inputPricePer1m: Number(modelForm.inputPricePer1m) || 0,
        cachedPricePer1m: Number(modelForm.cachedPricePer1m) || 0,
        outputPricePer1m: Number(modelForm.outputPricePer1m) || 0,
        isActive: modelForm.isActive
      })
      toast.add({ title: text('模型已创建', 'Model created'), color: 'success' })
    }
    modelModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingModel.value = false
  }
}

async function handleDeleteModel(m: ModelDTO) {
  try {
    await api.deleteModel(m.id)
    toast.add({ title: text('模型已删除', 'Model deleted'), color: 'success' })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

onMounted(loadAll)
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <VPageToolbar>
      <template #leading>
        <div class="flex items-center gap-3">
          <UIcon name="i-lucide-cpu" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('上游 Provider 与模型目录', 'Providers & Model Catalog') }}</span>
          <UTabs v-model="activeTab" :items="tabItems" size="xs" variant="pill" :content="false" />
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <UButton
            size="xs"
            color="neutral"
            variant="outline"
            icon="i-lucide-refresh-cw"
            :loading="loading"
            @click="loadAll"
          />
          <UButton
            v-if="activeTab === 'providers'"
            size="xs"
            color="primary"
            icon="i-lucide-plus"
            :label="text('新增 Provider', 'Add Provider')"
            @click="openCreateProvider"
          />
          <UButton
            v-else
            size="xs"
            color="primary"
            icon="i-lucide-plus"
            :label="text('接入模型', 'Add Model')"
            @click="openCreateModel"
          />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <!-- Models Tab -->
        <template v-if="activeTab === 'models'">
          <div class="flex flex-wrap items-center gap-2">
            <UInput
              v-model="search"
              size="sm"
              icon="i-lucide-search"
              :placeholder="text('搜索模型标识 / 名称 / Provider...', 'Search model key / name / provider...')"
              class="w-72"
            />
            <USelect
              v-model="filterProviderId"
              size="sm"
              :items="[{ label: text('全部 Provider', 'All Providers'), value: undefined }, ...providerOptions]"
              class="w-56"
            />
            <UBadge color="neutral" variant="soft" class="tabular-nums">
              {{ filteredModels.length }} {{ text('个模型', 'models') }}
            </UBadge>
          </div>

          <UCard :ui="{ body: 'p-0' }">
            <div v-if="!filteredModels.length && !loading" class="p-8">
              <UEmpty
                icon="i-lucide-cpu"
                :title="text('暂无已接入模型', 'No models registered yet')"
                :description="text('先配置上游 Provider，再登记模型供模型包和 Key 引用', 'Configure an upstream provider first, then register models')"
              >
                <template #actions>
                  <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('接入模型', 'Add Model')" @click="openCreateModel" />
                </template>
              </UEmpty>
            </div>
            <div v-else class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead class="border-b border-default bg-elevated/50 text-xs text-muted">
                  <tr>
                    <th class="px-4 py-2.5 font-medium">{{ text('模型标识', 'Model Key') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('调用全称', 'Full Name') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('所属 Provider', 'Provider') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('上下文窗口', 'Context') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('定价 ($/1M in/cache/out)', 'Pricing ($/1M)') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('状态', 'Status') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('操作', 'Actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="m in filteredModels" :key="m.id" class="hover:bg-elevated/40">
                    <td class="px-4 py-2.5">
                      <div class="font-medium">{{ m.displayName }}</div>
                      <div class="font-mono text-xs text-muted">{{ m.modelKey }}</div>
                    </td>
                    <td class="px-4 py-2.5">
                      <VCopyableText :value="m.fullModelName" mono />
                    </td>
                    <td class="px-4 py-2.5">
                      <UBadge color="info" variant="soft" size="sm">{{ m.providerName }}</UBadge>
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums">
                      {{ formatTokens(m.contextWindow) }}
                    </td>
                    <td class="px-4 py-2.5 text-right font-mono text-xs tabular-nums">
                      {{ m.inputPricePer1m }} / {{ m.cachedPricePer1m }} / {{ m.outputPricePer1m }}
                    </td>
                    <td class="px-4 py-2.5">
                      <UBadge :color="m.isActive ? 'success' : 'neutral'" variant="subtle" size="sm">
                        {{ m.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
                      </UBadge>
                    </td>
                    <td class="px-4 py-2.5 text-right">
                      <div class="inline-flex items-center gap-1">
                        <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEditModel(m)" />
                        <VButtonConfirm
                          :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                          :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Confirm') }"
                          @confirm="handleDeleteModel(m)"
                        />
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </UCard>
        </template>

        <!-- Providers Tab -->
        <template v-else>
          <UCard :ui="{ body: 'p-0' }">
            <div v-if="!providers.length && !loading" class="p-8">
              <UEmpty
                icon="i-lucide-server"
                :title="text('尚未配置上游 Provider', 'No upstream providers')"
                :description="text('支持标准 OpenAI / Anthropic 及自定义兼容端点（如内部 vLLM / Mock LLM）', 'Supports OpenAI, Anthropic, and custom OpenAI-compatible endpoints')"
              >
                <template #actions>
                  <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新增 Provider', 'Add Provider')" @click="openCreateProvider" />
                </template>
              </UEmpty>
            </div>
            <div v-else class="overflow-x-auto">
              <table class="w-full text-left text-sm">
                <thead class="border-b border-default bg-elevated/50 text-xs text-muted">
                  <tr>
                    <th class="px-4 py-2.5 font-medium">{{ text('Provider 标识', 'Provider') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('协议类型', 'Protocol') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('Base URL', 'Base URL') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('上游凭证（脱敏）', 'API Key (Masked)') }}</th>
                    <th class="px-4 py-2.5 font-medium">{{ text('状态', 'Status') }}</th>
                    <th class="px-4 py-2.5 font-medium text-right">{{ text('操作', 'Actions') }}</th>
                  </tr>
                </thead>
                <tbody class="divide-y divide-default">
                  <tr v-for="p in providers" :key="p.id" class="hover:bg-elevated/40">
                    <td class="px-4 py-2.5">
                      <div class="font-medium">{{ p.displayName }}</div>
                      <div class="font-mono text-xs text-muted">{{ p.name }}</div>
                    </td>
                    <td class="px-4 py-2.5">
                      <div class="flex items-center gap-1.5">
                        <UBadge color="primary" variant="soft" size="sm">{{ p.providerType }}</UBadge>
                        <UBadge v-if="p.providerType === 'custom'" color="neutral" variant="outline" size="sm">
                          base: {{ p.baseProviderType }}
                        </UBadge>
                      </div>
                    </td>
                    <td class="px-4 py-2.5 font-mono text-xs">
                      <span>{{ p.baseUrl || text('官方默认地址', 'Default upstream') }}</span>
                      <UBadge v-if="p.allowPrivateNetwork" color="warning" variant="subtle" size="xs" class="ms-2">
                        LAN/Private
                      </UBadge>
                    </td>
                    <td class="px-4 py-2.5 font-mono text-xs text-muted">
                      {{ p.apiKeyMasked || '—' }}
                    </td>
                    <td class="px-4 py-2.5">
                      <UBadge :color="p.isActive ? 'success' : 'neutral'" variant="subtle" size="sm">
                        {{ p.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
                      </UBadge>
                    </td>
                    <td class="px-4 py-2.5 text-right">
                      <div class="inline-flex items-center gap-1">
                        <UButton
                          size="xs"
                          color="neutral"
                          variant="outline"
                          icon="i-lucide-refresh-cw"
                          :loading="syncingProviderId === p.id"
                          :label="text('同步', 'Sync')"
                          @click="handleSyncProvider(p)"
                        />
                        <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEditProvider(p)" />
                        <VButtonConfirm
                          :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                          :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Confirm') }"
                          @confirm="handleDeleteProvider(p)"
                        />
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </UCard>
        </template>
      </div>
    </VScrollArea>

    <!-- Provider Modal -->
    <UModal v-model:open="providerModalOpen" :title="editingProvider ? text('编辑 Provider', 'Edit Provider') : text('新增上游 Provider', 'Add Upstream Provider')">
      <template #body>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('Provider 标识 (name)', 'Provider Key')" required>
              <UInput v-model="providerForm.name" :disabled="!!editingProvider" placeholder="e.g. mock-openai / openai" class="w-full" />
            </UFormField>
            <UFormField :label="text('显示名称', 'Display Name')" required>
              <UInput v-model="providerForm.displayName" placeholder="e.g. OpenAI Production" class="w-full" />
            </UFormField>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('Provider 类型', 'Provider Type')">
              <USelect
                v-model="providerForm.providerType"
                :items="[
                  { label: 'Custom (OpenAI/Anthropic 兼容)', value: 'custom' },
                  { label: 'OpenAI (标准)', value: 'openai' },
                  { label: 'Anthropic (标准)', value: 'anthropic' }
                ]"
                class="w-full"
              />
            </UFormField>
            <UFormField v-if="providerForm.providerType === 'custom'" :label="text('基础协议', 'Base Protocol')">
              <USelect
                v-model="providerForm.baseProviderType"
                :items="[
                  { label: 'openai', value: 'openai' },
                  { label: 'anthropic', value: 'anthropic' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>
          <UFormField :label="text('Base URL（不含尾部 /v1）', 'Base URL (without trailing /v1)')">
            <UInput v-model="providerForm.baseUrl" placeholder="http://mock-llm:18091" class="w-full" />
          </UFormField>
          <UFormField :label="editingProvider ? text('新 API Key（留空保持不变）', 'New API Key (leave blank to keep)') : text('上游 API Key', 'Upstream API Key')" :required="!editingProvider">
            <UInput v-model="providerForm.apiKey" type="password" placeholder="sk-..." class="w-full" />
          </UFormField>
          <div class="flex items-center gap-6 pt-1">
            <USwitch v-model="providerForm.allowPrivateNetwork" :label="text('允许访问内网/私网地址', 'Allow Private Network')" />
            <USwitch v-model="providerForm.isActive" :label="text('启用', 'Active')" />
          </div>
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="providerModalOpen = false" />
        <UButton color="primary" :loading="savingProvider" :label="text('保存并同步', 'Save & Sync')" @click="saveProvider" />
      </template>
    </UModal>

    <!-- Model Modal -->
    <UModal v-model:open="modelModalOpen" :title="editingModel ? text('编辑模型', 'Edit Model') : text('接入模型', 'Register Model')">
      <template #body>
        <div class="space-y-3">
          <UFormField :label="text('所属 Provider', 'Provider')" required>
            <USelect v-model="modelForm.providerId" :disabled="!!editingModel" :items="providerOptions" class="w-full" />
          </UFormField>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('模型标识 (modelKey)', 'Model Key')" required>
              <UInput v-model="modelForm.modelKey" :disabled="!!editingModel" placeholder="e.g. model-a / claude-sonnet-4-5" class="w-full" />
            </UFormField>
            <UFormField :label="text('显示名称', 'Display Name')" required>
              <UInput v-model="modelForm.displayName" placeholder="e.g. Claude Sonnet 4.5" class="w-full" />
            </UFormField>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('上游模型名（默认同 modelKey）', 'Upstream Model')">
              <UInput v-model="modelForm.upstreamModel" placeholder="Optional" class="w-full" />
            </UFormField>
            <UFormField :label="text('上下文窗口 (Tokens)', 'Context Window')">
              <UInput v-model.number="modelForm.contextWindow" type="number" class="w-full" />
            </UFormField>
          </div>
          <div class="grid grid-cols-3 gap-3">
            <UFormField :label="text('输入单价 ($/1M)', 'Input $/1M')">
              <UInput v-model.number="modelForm.inputPricePer1m" type="number" step="0.01" class="w-full" />
            </UFormField>
            <UFormField :label="text('缓存单价 ($/1M)', 'Cached $/1M')">
              <UInput v-model.number="modelForm.cachedPricePer1m" type="number" step="0.01" class="w-full" />
            </UFormField>
            <UFormField :label="text('输出单价 ($/1M)', 'Output $/1M')">
              <UInput v-model.number="modelForm.outputPricePer1m" type="number" step="0.01" class="w-full" />
            </UFormField>
          </div>
          <USwitch v-model="modelForm.isActive" :label="text('启用（停用将从生效并集自动移除）', 'Active (disabling removes from effective unions)')" />
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="modelModalOpen = false" />
        <UButton color="primary" :loading="savingModel" :label="text('保存', 'Save')" @click="saveModel" />
      </template>
    </UModal>
  </div>
</template>
