<script setup lang="ts">
import type { ModelPackageDTO, TeamDTO, TeamPackagePreviewDTO } from '~/types/api'

defineOptions({ name: 'CloseAiTeamsPage' })

const { text } = useLibraryLocale()
const api = useCloseAiApi()
const toast = useToast()

const loading = ref(false)
const teams = ref<TeamDTO[]>([])
const allPackages = ref<ModelPackageDTO[]>([])

const teamModalOpen = ref(false)
const editingTeam = ref<TeamDTO | null>(null)
const savingTeam = ref(false)
const teamForm = reactive({
  code: '',
  name: '',
  description: '',
  budgetUsd: '',
  budgetResetDuration: '1M',
  tpmLimit: '',
  rpmLimit: '',
  packageIds: [] as number[],
  isActive: true
})

// Assign Packages Slideover
const pkgDrawerOpen = ref(false)
const activeTeam = ref<TeamDTO | null>(null)
const selectedPackageIds = ref<number[]>([])
const previewData = ref<TeamPackagePreviewDTO | null>(null)
const loadingPreview = ref(false)
const savingPackages = ref(false)

async function loadAll() {
  loading.value = true
  try {
    const [tRes, pRes] = await Promise.all([api.listTeams(), api.listPackages()])
    teams.value = tRes.items || []
    allPackages.value = pRes.items || []
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function toggleId(list: number[], id: number): number[] {
  return list.includes(id) ? list.filter(x => x !== id) : [...list, id]
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

function openCreate() {
  editingTeam.value = null
  Object.assign(teamForm, {
    code: '',
    name: '',
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    packageIds: [],
    isActive: true
  })
  teamModalOpen.value = true
}

function openEdit(t: TeamDTO) {
  editingTeam.value = t
  Object.assign(teamForm, {
    code: t.code,
    name: t.name,
    description: t.description,
    budgetUsd: t.budgetUsd != null ? String(t.budgetUsd) : '',
    budgetResetDuration: t.budgetResetDuration || '1M',
    tpmLimit: t.tpmLimit != null ? String(t.tpmLimit) : '',
    rpmLimit: t.rpmLimit != null ? String(t.rpmLimit) : '',
    packageIds: t.packages.map(p => p.id),
    isActive: t.isActive
  })
  teamModalOpen.value = true
}

async function saveTeam() {
  if (!teamForm.code.trim() || !teamForm.name.trim()) {
    toast.add({ title: text('请填写团队编码和名称', 'Team code and name are required'), color: 'warning' })
    return
  }
  savingTeam.value = true
  try {
    const payload = {
      name: teamForm.name.trim(),
      description: teamForm.description.trim(),
      budgetUsd: parseOptionalNumber(teamForm.budgetUsd),
      budgetResetDuration: teamForm.budgetResetDuration || '1M',
      tpmLimit: parseOptionalNumber(teamForm.tpmLimit),
      rpmLimit: parseOptionalNumber(teamForm.rpmLimit),
      isActive: teamForm.isActive
    }
    if (editingTeam.value) {
      await api.updateTeam(editingTeam.value.id, payload)
      toast.add({ title: text('团队信息已更新', 'Team updated'), color: 'success' })
    } else {
      await api.createTeam({
        code: teamForm.code.trim(),
        packageIds: teamForm.packageIds,
        ...payload
      })
      toast.add({ title: text('团队已创建并同步至网关', 'Team created & synced'), color: 'success' })
    }
    teamModalOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingTeam.value = false
  }
}

async function openPackagesDrawer(t: TeamDTO) {
  activeTeam.value = t
  selectedPackageIds.value = t.packages.map(p => p.id)
  previewData.value = null
  pkgDrawerOpen.value = true
  await refreshPreview()
}

async function toggleTeamPkg(id: number) {
  selectedPackageIds.value = toggleId(selectedPackageIds.value, id)
  await refreshPreview()
}

async function refreshPreview() {
  if (!activeTeam.value) return
  loadingPreview.value = true
  try {
    previewData.value = await api.previewTeamPackages(activeTeam.value.id, selectedPackageIds.value)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loadingPreview.value = false
  }
}

async function saveTeamPackages() {
  if (!activeTeam.value) return
  savingPackages.value = true
  try {
    const res = await api.updateTeamPackages(activeTeam.value.id, selectedPackageIds.value)
    toast.add({
      title: text('团队模型包已变更并重算成员 Key 权限', 'Team packages updated & member keys synced'),
      description: text(
        `同步 ${res.affectedKeyCount} 个成员 Key（节点 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
        `Synced ${res.affectedKeyCount} member keys (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    pkgDrawerOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingPackages.value = false
  }
}

async function handleDelete(t: TeamDTO) {
  try {
    await api.deleteTeam(t.id)
    toast.add({ title: text('团队已删除', 'Team deleted'), color: 'success' })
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
          <UIcon name="i-lucide-users" class="size-4 text-primary" />
          <span class="text-sm font-semibold">{{ text('团队管理与模型包分配', 'Teams & Package Assignment') }}</span>
        </div>
      </template>
      <template #right>
        <div class="flex items-center gap-2">
          <UButton size="xs" color="neutral" variant="outline" icon="i-lucide-refresh-cw" :loading="loading" @click="loadAll" />
          <UButton size="xs" color="primary" icon="i-lucide-plus" :label="text('新建团队', 'New Team')" @click="openCreate" />
        </div>
      </template>
    </VPageToolbar>

    <VScrollArea class="min-h-0 flex-1" :enable-horizontal="false">
      <div class="space-y-4 p-4">
        <div v-if="!teams.length && !loading">
          <UCard>
            <UEmpty
              icon="i-lucide-users"
              :title="text('暂无团队', 'No teams yet')"
              :description="text('创建团队并分配模型包、总预算及 TPM/RPM 限流，新绑定该团队的成员 Key 将自动继承全部团队模型', 'Create teams and assign model packages, budgets, and rate limits')"
            >
              <template #actions>
                <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新建团队', 'New Team')" @click="openCreate" />
              </template>
            </UEmpty>
          </UCard>
        </div>

        <div v-else class="grid grid-cols-1 gap-4 xl:grid-cols-2">
          <UCard v-for="t in teams" :key="t.id">
            <template #header>
              <div class="flex items-start justify-between gap-2">
                <div>
                  <div class="flex items-center gap-2">
                    <span class="font-semibold">{{ t.name }}</span>
                    <UBadge color="neutral" variant="outline" size="xs" class="font-mono">{{ t.code }}</UBadge>
                    <UBadge :color="t.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                      {{ t.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
                    </UBadge>
                  </div>
                  <p v-if="t.description" class="mt-1 text-xs text-muted">{{ t.description }}</p>
                </div>
                <div class="flex items-center gap-1">
                  <UButton
                    size="xs"
                    color="primary"
                    variant="soft"
                    icon="i-lucide-package"
                    :label="text('分配模型包', 'Assign Packages')"
                    @click="openPackagesDrawer(t)"
                  />
                  <UButton size="xs" color="neutral" variant="ghost" icon="i-lucide-pencil" @click="openEdit(t)" />
                  <VButtonConfirm
                    :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                    :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Confirm') }"
                    @confirm="handleDelete(t)"
                  />
                </div>
              </div>
            </template>

            <div class="space-y-3 text-xs">
              <!-- Budget & Quotas -->
              <div class="grid grid-cols-4 gap-2 rounded-md bg-elevated/60 p-2.5">
                <div>
                  <div class="text-muted">{{ text('预算上限', 'Budget') }}</div>
                  <div class="mt-0.5 font-medium tabular-nums">
                    {{ t.budgetUsd != null ? `$${t.budgetUsd} / ${t.budgetResetDuration}` : text('不限', 'Unlimited') }}
                  </div>
                </div>
                <div>
                  <div class="text-muted">TPM</div>
                  <div class="mt-0.5 font-medium tabular-nums">{{ t.tpmLimit != null ? formatTokens(t.tpmLimit) : '∞' }}</div>
                </div>
                <div>
                  <div class="text-muted">RPM</div>
                  <div class="mt-0.5 font-medium tabular-nums">{{ t.rpmLimit != null ? t.rpmLimit.toLocaleString() : '∞' }}</div>
                </div>
                <div>
                  <div class="text-muted">{{ text('成员 / Key', 'Users / Keys') }}</div>
                  <div class="mt-0.5 font-medium tabular-nums">
                    <NuxtLink :to="`/keys?teamId=${t.id}`" class="text-primary hover:underline">
                      {{ t.memberCount }} / {{ t.keyCount }}
                    </NuxtLink>
                  </div>
                </div>
              </div>

              <!-- Assigned Packages -->
              <div>
                <div class="mb-1 text-muted">{{ text('已分配模型包', 'Assigned Packages') }}</div>
                <div v-if="t.packages.length" class="flex flex-wrap gap-1.5">
                  <UBadge v-for="p in t.packages" :key="p.id" color="info" variant="soft" size="sm">
                    {{ p.name }} ({{ p.code }} · {{ p.modelCount }})
                  </UBadge>
                </div>
                <span v-else class="text-muted">{{ text('未分配模型包', 'No packages assigned') }}</span>
              </div>

              <!-- Inherited Models Union -->
              <div class="border-t border-default pt-2.5">
                <div class="mb-1 text-muted">
                  {{ text('团队默认继承模型并集', 'Team Inherited Models Union') }} ({{ t.inheritedModels.length }})
                </div>
                <div v-if="t.inheritedModels.length" class="flex flex-wrap gap-1">
                  <UBadge v-for="m in t.inheritedModels" :key="m.id" color="primary" variant="outline" size="xs" class="font-mono">
                    {{ m.fullModelName }}
                  </UBadge>
                </div>
                <span v-else class="text-muted">{{ text('无默认继承模型', 'No inherited models') }}</span>
              </div>
            </div>
          </UCard>
        </div>
      </div>
    </VScrollArea>

    <!-- Create / Edit Team Modal -->
    <UModal v-model:open="teamModalOpen" :title="editingTeam ? text('编辑团队', 'Edit Team') : text('新建团队', 'Create Team')">
      <template #body>
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('团队编码', 'Team Code')" required>
              <UInput v-model="teamForm.code" :disabled="!!editingTeam" placeholder="e.g. team-rd" class="w-full" />
            </UFormField>
            <UFormField :label="text('团队名称', 'Team Name')" required>
              <UInput v-model="teamForm.name" placeholder="e.g. 研发中心" class="w-full" />
            </UFormField>
          </div>
          <UFormField :label="text('描述', 'Description')">
            <UTextarea v-model="teamForm.description" :rows="2" class="w-full" />
          </UFormField>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('预算上限 (USD，留空不限)', 'Budget USD')">
              <UInput v-model="teamForm.budgetUsd" type="number" step="1" placeholder="e.g. 500" class="w-full" />
            </UFormField>
            <UFormField :label="text('预算重置周期', 'Reset Duration')">
              <USelect
                v-model="teamForm.budgetResetDuration"
                :items="[
                  { label: '每月 (1M)', value: '1M' },
                  { label: '每周 (1w)', value: '1w' },
                  { label: '每天 (1d)', value: '1d' },
                  { label: '每小时 (1h)', value: '1h' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <UFormField :label="text('TPM 限流（留空不限）', 'TPM Limit')">
              <UInput v-model="teamForm.tpmLimit" type="number" placeholder="e.g. 2000000" class="w-full" />
            </UFormField>
            <UFormField :label="text('RPM 限流（留空不限）', 'RPM Limit')">
              <UInput v-model="teamForm.rpmLimit" type="number" placeholder="e.g. 600" class="w-full" />
            </UFormField>
          </div>
          <div v-if="!editingTeam && allPackages.length">
            <div class="mb-1 text-xs font-medium">{{ text('初始分配模型包', 'Initial Model Packages') }}</div>
            <div class="max-h-36 space-y-1 overflow-y-auto rounded-md border border-default p-2">
              <label v-for="p in allPackages" :key="p.id" class="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-xs hover:bg-elevated">
                <UCheckbox :model-value="teamForm.packageIds.includes(p.id)" @update:model-value="teamForm.packageIds = toggleId(teamForm.packageIds, p.id)" />
                <span class="font-medium">{{ p.name }}</span>
                <span class="font-mono text-muted">({{ p.code }} · {{ p.models.length }} models)</span>
              </label>
            </div>
          </div>
          <USwitch v-model="teamForm.isActive" :label="text('启用团队', 'Active')" />
        </div>
      </template>
      <template #footer>
        <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="teamModalOpen = false" />
        <UButton color="primary" :loading="savingTeam" :label="text('保存', 'Save')" @click="saveTeam" />
      </template>
    </UModal>

    <!-- Assign Team Packages Slideover -->
    <USlideover
      v-model:open="pkgDrawerOpen"
      :title="activeTeam ? `${text('分配模型包', 'Assign Packages')}: ${activeTeam.name}` : ''"
      :ui="{ content: 'max-w-xl' }"
    >
      <template #body>
        <div class="space-y-4">
          <div class="space-y-1.5 rounded-lg border border-default p-2.5">
            <div
              v-for="p in allPackages"
              :key="p.id"
              class="flex cursor-pointer items-start justify-between rounded-md p-2 text-xs hover:bg-elevated"
              @click="toggleTeamPkg(p.id)"
            >
              <div class="flex items-start gap-2.5">
                <UCheckbox :model-value="selectedPackageIds.includes(p.id)" @click.stop @update:model-value="toggleTeamPkg(p.id)" />
                <div>
                  <div class="font-medium">{{ p.name }} <span class="font-mono text-muted">({{ p.code }})</span></div>
                  <div class="mt-1 flex flex-wrap gap-1">
                    <UBadge v-for="m in p.models" :key="m.id" color="neutral" variant="soft" size="xs" class="font-mono">
                      {{ m.modelKey }}
                    </UBadge>
                  </div>
                </div>
              </div>
              <UBadge color="primary" variant="subtle" size="xs">{{ p.models.length }}</UBadge>
            </div>
          </div>

          <UCard v-if="previewData">
            <template #header>
              <div class="flex items-center justify-between text-xs font-semibold">
                <span>{{ text('团队换包影响预览（保留各成员额外模型）', 'Impact Preview (Extra Models Preserved)') }}</span>
                <UIcon v-if="loadingPreview" name="i-lucide-loader-2" class="size-3.5 animate-spin text-muted" />
              </div>
            </template>
            <div class="space-y-2.5 text-xs">
              <div class="flex items-center gap-4">
                <span>{{ text('待同步成员 Key', 'Keys to sync') }}: <strong class="tabular-nums text-primary">{{ previewData.affectedKeyCount }}</strong></span>
                <span>{{ text('通过个人额外模型保留', 'Retained via extra') }}: <strong class="tabular-nums text-success">{{ previewData.keysRetainingRemovedViaExtra }}</strong></span>
              </div>
              <div v-if="previewData.addedModels.length" class="flex flex-wrap gap-1">
                <UBadge v-for="m in previewData.addedModels" :key="m.id" color="success" variant="soft" size="xs" class="font-mono">+ {{ m.fullModelName }}</UBadge>
              </div>
              <div v-if="previewData.removedModels.length" class="flex flex-wrap gap-1">
                <UBadge v-for="m in previewData.removedModels" :key="m.id" color="error" variant="soft" size="xs" class="font-mono">- {{ m.fullModelName }}</UBadge>
              </div>
            </div>
          </UCard>
        </div>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="pkgDrawerOpen = false" />
          <UButton color="primary" :loading="savingPackages" icon="i-lucide-check" :label="text('确认并同步成员 Key', 'Save & Sync Member Keys')" @click="saveTeamPackages" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
