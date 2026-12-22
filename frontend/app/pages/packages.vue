<script setup lang="ts">
import type { ModelDTO, ModelPackageDTO, PackageImpactPreviewDTO } from '~/types/api'

defineOptions({ name: 'CloseAiPackagesPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const loading = ref(false)
const packages = ref<ModelPackageDTO[]>([])
const allModels = ref<ModelDTO[]>([])

// Create / Edit basic info modal
const formModalOpen = ref(false)
const editingPkg = ref<ModelPackageDTO | null>(null)
const savingPkg = ref(false)
const pkgForm = reactive({
  code: '',
  name: '',
  description: '',
  modelIds: [] as number[],
  isActive: true
})

// Edit Package Models + Impact Preview Slideover
const modelsDrawerOpen = ref(false)
const activePkg = ref<ModelPackageDTO | null>(null)
const selectedModelIds = ref<number[]>([])
const impactPreview = ref<PackageImpactPreviewDTO | null>(null)
const loadingPreview = ref(false)
const savingModels = ref(false)

async function loadAll() {
  loading.value = true
  try {
    const [pRes, mRes] = await Promise.all([api.listPackages(), api.listModels()])
    packages.value = pRes.items || []
    allModels.value = mRes.items || []
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingPkg.value = null
  Object.assign(pkgForm, {
    code: '',
    name: '',
    description: '',
    modelIds: [],
    isActive: true
  })
  formModalOpen.value = true
}

function openEdit(pkg: ModelPackageDTO) {
  editingPkg.value = pkg
  Object.assign(pkgForm, {
    code: pkg.code,
    name: pkg.name,
    description: pkg.description,
    modelIds: pkg.models.map(m => m.id),
    isActive: pkg.isActive
  })
  formModalOpen.value = true
}

async function savePkg() {
  if (!pkgForm.code.trim() || !pkgForm.name.trim()) {
    toast.add({ title: text('请填写模型包编码和名称', 'Code and name are required'), color: 'warning' })
    return
  }
  savingPkg.value = true
  try {
    if (editingPkg.value) {
      const res = await api.updatePackage(editingPkg.value.id, {
        name: pkgForm.name.trim(),
        description: pkgForm.description.trim(),
        isActive: pkgForm.isActive
      })
      toast.add({
        title: text('模型包已更新', 'Package updated'),
        description: text(`受影响 Key: ${res.affectedKeyCount}`, `Affected keys: ${res.affectedKeyCount}`),
        color: 'success'
      })
    } else {
      await api.createPackage({
        code: pkgForm.code.trim(),
        name: pkgForm.name.trim(),
        description: pkgForm.description.trim(),
        modelIds: pkgForm.modelIds,
        isActive: pkgForm.isActive
      })
      toast.add({ title: text('模型包已创建', 'Package created'), color: 'success' })
    }
    formModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingPkg.value = false
  }
}

async function openModelsDrawer(pkg: ModelPackageDTO) {
  activePkg.value = pkg
  selectedModelIds.value = pkg.models.map(m => m.id)
  impactPreview.value = null
  modelsDrawerOpen.value = true
  await refreshImpactPreview()
}

function toggleModelInList(list: number[], id: number): number[] {
  return list.includes(id) ? list.filter(x => x !== id) : [...list, id]
}

async function toggleSelectedModel(id: number) {
  selectedModelIds.value = toggleModelInList(selectedModelIds.value, id)
  await refreshImpactPreview()
}

async function refreshImpactPreview() {
  if (!activePkg.value) return
  loadingPreview.value = true
  try {
    impactPreview.value = await api.previewPackageImpact(activePkg.value.id, selectedModelIds.value)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loadingPreview.value = false
  }
}

async function savePackageModels() {
  if (!activePkg.value) return
  savingModels.value = true
  try {
    const res = await api.updatePackageModels(activePkg.value.id, selectedModelIds.value)
    toast.add({
      title: text('模型包已更新并自动同步至 Bifrost', 'Package models updated & synced'),
      description: text(
        `影响 ${res.affectedTeamCount} 个团队 / ${res.affectedKeyCount} 个 Key（节点成功 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
        `Affected ${res.affectedTeamCount} teams / ${res.affectedKeyCount} keys (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    modelsDrawerOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingModels.value = false
  }
}

async function handleDelete(pkg: ModelPackageDTO) {
  try {
    await api.deletePackage(pkg.id)
    toast.add({ title: text('模型包已删除', 'Package deleted'), color: 'success' })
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
        <div class="flex items-center gap-2.5">
          <UIcon name="i-lucide-package" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('模型包治理（模型 → 模型包 → 团队）', 'Model Packages (Model → Package → Team)') }}</span>
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :loading="loading" @click="loadAll" />
          <UButton size="xs" color="primary" icon="i-lucide-plus" :label="text('新建模型包', 'New Package')" @click="openCreate" />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <UAlert
          color="info"
          variant="soft"
          icon="i-lucide-shield-check"
          :title="text('并集权限不变量保障', 'Union Permission Invariant Guarantee')"
          :description="text('调整模型包内模型时，系统仅重算绑定团队成员 Key 的继承部分并自动同步至 Bifrost；任何 Key 单独追加的个人额外模型 (extra_models) 绝不会被覆盖或丢失。', 'Updating package models recomputes only inherited team access and auto-syncs to Bifrost; per-key extra_models are never overwritten or lost.')"
        />

        <div v-if="!packages.length && !loading">
          <UCard>
            <UEmpty
              icon="i-lucide-package"
              :title="text('暂无模型包', 'No model packages yet')"
              :description="text('将多个上游模型打包成可复用的模型包（如 pkg-rd），再批量分配给团队', 'Bundle multiple models into reusable packages and assign them to teams')"
            >
              <template #actions>
                <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新建模型包', 'New Package')" @click="openCreate" />
              </template>
            </UEmpty>
          </UCard>
        </div>

        <div v-else class="grid grid-cols-1 gap-4 xl:grid-cols-2">
          <UCard v-for="pkg in packages" :key="pkg.id">
            <template #header>
              <div class="flex items-start justify-between gap-3">
                <div class="min-w-0">
                  <div class="flex items-center gap-2">
                    <span class="font-semibold">{{ pkg.name }}</span>
                    <UBadge color="neutral" variant="outline" size="xs" class="font-mono">{{ pkg.code }}</UBadge>
                    <UBadge :color="pkg.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                      {{ pkg.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
                    </UBadge>
                  </div>
                  <p v-if="pkg.description" class="mt-1 text-xs text-muted">{{ pkg.description }}</p>
                </div>
                <div class="flex shrink-0 items-center gap-1">
                  <UButton
                    size="xs"
                    color="primary"
                    variant="soft"
                    icon="i-lucide-sliders-horizontal"
                    :label="text('编排模型', 'Edit Models')"
                    @click="openModelsDrawer(pkg)"
                  />
                  <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEdit(pkg)" />
                  <VButtonConfirm
                    :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                    :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Confirm') }"
                    @confirm="handleDelete(pkg)"
                  />
                </div>
              </div>
            </template>

            <div class="space-y-3">
              <!-- Models in package -->
              <div>
                <div class="mb-1.5 flex items-center justify-between text-xs text-muted">
                  <span>{{ text('包内包含模型', 'Included Models') }}</span>
                  <span class="tabular-nums">{{ pkg.models.length }}</span>
                </div>
                <div v-if="pkg.models.length" class="flex flex-wrap gap-1.5">
                  <UBadge
                    v-for="m in pkg.models"
                    :key="m.id"
                    :color="m.isActive ? 'primary' : 'neutral'"
                    variant="soft"
                    size="sm"
                    class="font-mono"
                  >
                    {{ m.fullModelName }}
                  </UBadge>
                </div>
                <p v-else class="text-xs text-muted">{{ text('暂无模型，点击「编排模型」添加', 'No models assigned') }}</p>
              </div>

              <!-- Assigned teams mapping -->
              <div class="border-t border-default pt-3">
                <div class="mb-1.5 flex items-center justify-between text-xs text-muted">
                  <span>{{ text('已分配团队 → 影响成员 Key', 'Assigned Teams → Affected Keys') }}</span>
                  <span class="font-medium text-default tabular-nums">
                    {{ pkg.assignedTeams.length }} {{ text('团队', 'teams') }} · {{ pkg.affectedKeyCount }} Keys
                  </span>
                </div>
                <div v-if="pkg.assignedTeams.length" class="flex flex-wrap gap-1.5">
                  <UBadge
                    v-for="t in pkg.assignedTeams"
                    :key="t.id"
                    color="info"
                    variant="outline"
                    size="sm"
                  >
                    {{ t.name }} ({{ t.keyCount }} Keys)
                  </UBadge>
                </div>
                <p v-else class="text-xs text-muted">{{ text('暂未分配给任何团队', 'Not assigned to any team yet') }}</p>
              </div>
            </div>
          </UCard>
        </div>
      </div>
    </VScrollArea>

    <!-- Create / Edit Basic Info Modal -->
    <UModal v-model:open="formModalOpen" :title="editingPkg ? text('编辑模型包信息', 'Edit Package') : text('新建模型包', 'New Model Package')">
      <template #body>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('编码 (code)', 'Code')" required>
              <UInput v-model="pkgForm.code" :disabled="!!editingPkg" placeholder="e.g. pkg-rd" class="w-full" />
            </UFormField>
            <UFormField :label="text('名称', 'Name')" required>
              <UInput v-model="pkgForm.name" placeholder="e.g. 研发基础模型包" class="w-full" />
            </UFormField>
          </div>
          <UFormField :label="text('描述', 'Description')">
            <UTextarea v-model="pkgForm.description" :rows="2" class="w-full" />
          </UFormField>
          <div v-if="!editingPkg">
            <div class="mb-1.5 text-xs font-medium">{{ text('初始包含模型', 'Initial Models') }}</div>
            <div class="max-h-48 space-y-1.5 overflow-y-auto rounded-md border border-default p-2.5">
              <label
                v-for="m in allModels"
                :key="m.id"
                class="flex cursor-pointer items-center justify-between rounded px-2 py-1 text-xs hover:bg-elevated"
              >
                <div class="flex items-center gap-2">
                  <UCheckbox
                    :model-value="pkgForm.modelIds.includes(m.id)"
                    @update:model-value="pkgForm.modelIds = toggleModelInList(pkgForm.modelIds, m.id)"
                  />
                  <span class="font-medium">{{ m.displayName }}</span>
                  <span class="font-mono text-muted">{{ m.fullModelName }}</span>
                </div>
                <UBadge :color="m.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                  {{ m.isActive ? text('启用', 'Active') : text('停用', 'Off') }}
                </UBadge>
              </label>
            </div>
          </div>
          <USwitch v-model="pkgForm.isActive" :label="text('启用模型包', 'Active')" />
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formModalOpen = false" />
        <UButton color="primary" :loading="savingPkg" :label="text('保存', 'Save')" @click="savePkg" />
      </template>
    </UModal>

    <!-- Edit Package Models + Impact Preview Slideover -->
    <USlideover
      v-model:open="modelsDrawerOpen"
      :title="activePkg ? `${text('编排模型包', 'Edit Package Models')}: ${activePkg.name} (${activePkg.code})` : ''"
      :ui="{ content: 'max-w-xl' }"
    >
      <template #body>
        <div class="space-y-4">
          <div>
            <div class="mb-2 flex items-center justify-between text-xs font-medium">
              <span>{{ text('勾选包内生效模型', 'Select Models in Package') }}</span>
              <span class="text-muted tabular-nums">{{ selectedModelIds.length }} {{ text('已选', 'selected') }}</span>
            </div>
            <div class="max-h-64 space-y-1.5 overflow-y-auto rounded-lg border border-default p-2.5">
              <div
                v-for="m in allModels"
                :key="m.id"
                class="flex cursor-pointer items-center justify-between rounded-md px-2.5 py-2 text-xs hover:bg-elevated"
                @click="toggleSelectedModel(m.id)"
              >
                <div class="flex items-center gap-2.5">
                  <UCheckbox :model-value="selectedModelIds.includes(m.id)" @click.stop @update:model-value="toggleSelectedModel(m.id)" />
                  <div>
                    <div class="font-medium">{{ m.displayName }}</div>
                    <div class="font-mono text-[11px] text-muted">{{ m.fullModelName }}</div>
                  </div>
                </div>
                <UBadge :color="m.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                  {{ m.isActive ? text('启用', 'Active') : text('停用', 'Off') }}
                </UBadge>
              </div>
            </div>
          </div>

          <!-- Real-time Impact Preview -->
          <UCard>
            <template #header>
              <div class="flex items-center justify-between">
                <div class="flex items-center gap-2 text-xs font-semibold">
                  <UIcon name="i-lucide-radar" class="size-4 text-primary" />
                  <span>{{ text('实时变更影响预览', 'Live Impact Preview') }}</span>
                </div>
                <UIcon v-if="loadingPreview" name="i-lucide-loader-2" class="size-3.5 animate-spin text-muted" />
              </div>
            </template>

            <div v-if="impactPreview" class="space-y-3 text-xs">
              <div class="grid grid-cols-3 gap-2">
                <div class="rounded-md bg-elevated p-2.5">
                  <div class="text-muted">{{ text('受影响团队', 'Affected Teams') }}</div>
                  <div class="mt-0.5 text-lg font-semibold tabular-nums">{{ impactPreview.affectedTeams.length }}</div>
                </div>
                <div class="rounded-md bg-elevated p-2.5">
                  <div class="text-muted">{{ text('自动同步 Key', 'Keys to Sync') }}</div>
                  <div class="mt-0.5 text-lg font-semibold text-primary tabular-nums">{{ impactPreview.affectedKeyCount }}</div>
                </div>
                <div class="rounded-md bg-elevated p-2.5">
                  <div class="text-muted">{{ text('个人额外保留', 'Kept via Extra') }}</div>
                  <div class="mt-0.5 text-lg font-semibold text-success tabular-nums">{{ impactPreview.keysRetainingRemovedViaExtra }}</div>
                </div>
              </div>

              <div v-if="impactPreview.addedModels.length">
                <div class="mb-1 text-muted">{{ text('本次新增模型', 'Models Added') }}</div>
                <div class="flex flex-wrap gap-1">
                  <UBadge v-for="m in impactPreview.addedModels" :key="m.id" color="success" variant="soft" size="xs" class="font-mono">
                    + {{ m.fullModelName }}
                  </UBadge>
                </div>
              </div>

              <div v-if="impactPreview.removedModels.length">
                <div class="mb-1 text-muted">{{ text('本次移除模型', 'Models Removed') }}</div>
                <div class="flex flex-wrap gap-1">
                  <UBadge v-for="m in impactPreview.removedModels" :key="m.id" color="error" variant="soft" size="xs" class="font-mono">
                    - {{ m.fullModelName }}
                  </UBadge>
                </div>
              </div>

              <div v-if="!impactPreview.addedModels.length && !impactPreview.removedModels.length" class="text-muted">
                {{ text('与当前模型包配置一致，无变更。', 'No changes compared to current package.') }}
              </div>
            </div>
          </UCard>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="modelsDrawerOpen = false" />
          <UButton color="primary" :loading="savingModels" icon="i-lucide-check" :label="text('确认更新并自动同步受影响 Key', 'Save & Auto-Sync Keys')" @click="savePackageModels" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
