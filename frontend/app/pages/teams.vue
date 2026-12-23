<script setup lang="ts">
import * as z from 'zod'
import type { ModelPackageDTO, TeamDTO, TeamPackagePreviewDTO } from '~/types/api'
import {
  buildTeamTree,
  flattenVisibleTeamTree,
  isDirectTeam,
  teamLeafName,
  teamParentPath,
  type TeamTreeNode
} from '~/utils/teamTree'

defineOptions({ name: 'LlmGatewayTeamsPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useGatewayApi()
const toast = useToast()
const { setTabDirty } = useLayoutTabs()

const teams = ref<TeamDTO[]>([])
const allPackages = ref<ModelPackageDTO[]>([])
const loading = ref(false)
const searchQuery = ref('')
const statusFilter = ref<'all' | 'active' | 'disabled'>('all')
const mobileListOpen = ref(false)

const selectedTeamId = ref<number | undefined>(
  route.query.teamId ? Number(route.query.teamId) : undefined
)
const selectedNodeId = ref<string | undefined>(undefined)
const expandedIds = ref<Set<string>>(new Set())

// Inline Package Assignment + Live Preview
const draftPackageIds = ref<number[]>([])
const previewData = ref<TeamPackagePreviewDTO | null>(null)
const loadingPreview = ref(false)
const savingPackages = ref(false)

// Create / Edit Team Slideover
const formOpen = ref(false)
const editingTeam = ref<TeamDTO | null>(null)
const savingTeam = ref(false)
const teamForm = reactive({
  code: '',
  parentPath: '',
  leafName: '',
  description: '',
  budgetUsd: '',
  budgetResetDuration: '1M',
  tpmLimit: '',
  rpmLimit: '',
  packageIds: [] as number[],
  isActive: true
})

const teamSchema = computed(() =>
  z.object({
    code: z.string().trim().min(1, text('请输入团队编码', 'Team code is required')),
    leafName: z.string().trim().min(1, text('请输入团队名称', 'Team name is required'))
  })
)

const builtTree = computed(() =>
  buildTeamTree(teams.value, {
    search: searchQuery.value,
    statusFilter: statusFilter.value
  })
)

const isSearching = computed(() => searchQuery.value.trim().length > 0)

const visibleTreeRows = computed(() =>
  flattenVisibleTeamTree(builtTree.value.roots, expandedIds.value, isSearching.value)
)

const activeTeam = computed<TeamDTO | null>(() => {
  if (selectedTeamId.value == null) return null
  return teams.value.find(t => t.id === selectedTeamId.value) ?? null
})

const activeFolderNode = computed<TeamTreeNode | null>(() => {
  if (activeTeam.value || !selectedNodeId.value) return null
  return builtTree.value.nodeById.get(selectedNodeId.value) ?? null
})

const activeParentCrumbs = computed(() => {
  const full = activeTeam.value ? teamParentPath(activeTeam.value.name) : teamParentPath(activeFolderNode.value?.fullPath)
  if (!full) return []
  const segs = full.split(' / ').filter(Boolean)
  const crumbs: { id: string, label: string }[] = []
  let acc = ''
  for (const seg of segs) {
    acc = acc ? `${acc}::${seg}` : seg
    crumbs.push({ id: acc, label: seg })
  }
  return crumbs
})

function expandAncestorsForTeam(teamId: number) {
  const ancestors = builtTree.value.ancestorIdsByTeamId.get(teamId)
  if (!ancestors?.length) return
  const next = new Set(expandedIds.value)
  for (const id of ancestors) {
    next.add(id)
  }
  expandedIds.value = next
}

function toggleExpand(nodeId: string) {
  const next = new Set(expandedIds.value)
  if (next.has(nodeId)) {
    next.delete(nodeId)
  } else {
    next.add(nodeId)
  }
  expandedIds.value = next
}

function expandAllNodes() {
  const next = new Set<string>()
  for (const [id, node] of builtTree.value.nodeById.entries()) {
    if (node.children.length > 0) next.add(id)
  }
  expandedIds.value = next
}

function collapseAllNodes() {
  expandedIds.value = new Set()
}

function handleNodeClick(node: TeamTreeNode) {
  if (node.team) {
    selectedTeamId.value = node.team.id
    selectedNodeId.value = node.id
    mobileListOpen.value = false
  } else {
    selectedTeamId.value = undefined
    selectedNodeId.value = node.id
    if (node.children.length > 0) {
      toggleExpand(node.id)
    }
  }
}

function jumpToNodeId(nodeId: string) {
  const node = builtTree.value.nodeById.get(nodeId)
  if (!node) return
  const next = new Set(expandedIds.value)
  // Expand all parent nodes leading to this node and the node itself
  const parts = nodeId.split('::')
  let acc = ''
  for (const p of parts) {
    acc = acc ? `${acc}::${p}` : p
    next.add(acc)
  }
  expandedIds.value = next
  if (node.team) {
    selectedTeamId.value = node.team.id
    selectedNodeId.value = node.id
  } else {
    selectedTeamId.value = undefined
    selectedNodeId.value = node.id
  }
}

async function loadAll() {
  loading.value = true
  try {
    const [tRes, pRes] = await Promise.all([api.listTeams(), api.listPackages()])
    teams.value = tRes.items || []
    allPackages.value = pRes.items || []

    if (selectedTeamId.value && teams.value.some(t => t.id === selectedTeamId.value)) {
      selectedNodeId.value = builtTree.value.teamIdToNodeId.get(selectedTeamId.value)
      expandAncestorsForTeam(selectedTeamId.value)
    } else if (!selectedNodeId.value || !builtTree.value.nodeById.has(selectedNodeId.value)) {
      const firstRoot = builtTree.value.roots[0]
      if (firstRoot?.team) {
        selectedTeamId.value = firstRoot.team.id
        selectedNodeId.value = firstRoot.id
      } else if (firstRoot) {
        selectedTeamId.value = undefined
        selectedNodeId.value = firstRoot.id
        const next = new Set(expandedIds.value)
        next.add(firstRoot.id)
        expandedIds.value = next
      } else {
        selectedTeamId.value = undefined
        selectedNodeId.value = undefined
      }
    }
    syncDraftFromActive()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    loading.value = false
  }
}

function syncDraftFromActive() {
  const team = activeTeam.value
  draftPackageIds.value = team ? team.packages.map(p => p.id) : []
  previewData.value = null
}

watch(activeTeam, (next, prev) => {
  if (next?.id !== prev?.id) {
    syncDraftFromActive()
  }
})

const savedPackageIdSet = computed(() => new Set((activeTeam.value?.packages || []).map(p => p.id)))

const diffCount = computed(() => {
  const draftSet = new Set(draftPackageIds.value)
  let count = 0
  for (const id of draftSet) {
    if (!savedPackageIdSet.value.has(id)) count++
  }
  for (const id of savedPackageIdSet.value) {
    if (!draftSet.has(id)) count++
  }
  return count
})

const isPackagesDirty = computed(() => Boolean(activeTeam.value) && diffCount.value > 0)

watch(isPackagesDirty, dirty => setTabDirty(dirty, route.path))
onBeforeUnmount(() => setTabDirty(false, route.path))

// Live computed inherited model union from draftPackageIds
const draftInheritedModels = computed(() => {
  const modelMap = new Map<number, { id: number, fullModelName: string, displayName: string, sources: string[] }>()
  for (const pkg of allPackages.value) {
    if (!draftPackageIds.value.includes(pkg.id) || !pkg.isActive) continue
    for (const m of pkg.models) {
      if (!m.isActive) continue
      const existing = modelMap.get(m.id)
      if (existing) {
        existing.sources.push(pkg.code)
      } else {
        modelMap.set(m.id, {
          id: m.id,
          fullModelName: m.fullModelName,
          displayName: m.displayName,
          sources: [pkg.code]
        })
      }
    }
  }
  return [...modelMap.values()]
})

let previewToken = 0
async function refreshPreview() {
  if (!activeTeam.value || !isPackagesDirty.value) {
    previewData.value = null
    return
  }
  const current = ++previewToken
  loadingPreview.value = true
  try {
    const res = await api.previewTeamPackages(activeTeam.value.id, draftPackageIds.value)
    if (current === previewToken) previewData.value = res
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    if (current === previewToken) loadingPreview.value = false
  }
}

function toggleDraftPackage(id: number) {
  draftPackageIds.value = draftPackageIds.value.includes(id)
    ? draftPackageIds.value.filter(x => x !== id)
    : [...draftPackageIds.value, id]
  void refreshPreview()
}

async function saveTeamPackages() {
  if (!activeTeam.value) return
  savingPackages.value = true
  try {
    const res = await api.updateTeamPackages(activeTeam.value.id, draftPackageIds.value)
    toast.add({
      title: text('团队模型包已更新并自动同步成员 Key', 'Team packages updated & member keys synced'),
      description: text(
        `同步 ${res.affectedKeyCount} 个成员 Key（节点 ${res.syncSummary.succeeded}/${res.syncSummary.total}）`,
        `Synced ${res.affectedKeyCount} member keys (nodes ${res.syncSummary.succeeded}/${res.syncSummary.total})`
      ),
      color: res.syncSummary.failed > 0 ? 'warning' : 'success'
    })
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingPackages.value = false
  }
}

function parseOptionalNumber(val: string | number): number | null {
  if (val === '' || val === null || val === undefined) return null
  const num = Number(val)
  return Number.isFinite(num) && num >= 0 ? num : null
}

function openCreate(defaultParentPath = '') {
  editingTeam.value = null
  Object.assign(teamForm, {
    code: '',
    parentPath: defaultParentPath,
    leafName: '',
    description: '',
    budgetUsd: '',
    budgetResetDuration: '1M',
    tpmLimit: '',
    rpmLimit: '',
    packageIds: [],
    isActive: true
  })
  formOpen.value = true
}

function openEdit(t: TeamDTO) {
  editingTeam.value = t
  Object.assign(teamForm, {
    code: t.code,
    parentPath: teamParentPath(t.name),
    leafName: teamLeafName(t.name, false),
    description: t.description,
    budgetUsd: t.budgetUsd != null ? String(t.budgetUsd) : '',
    budgetResetDuration: t.budgetResetDuration || '1M',
    tpmLimit: t.tpmLimit != null ? String(t.tpmLimit) : '',
    rpmLimit: t.rpmLimit != null ? String(t.rpmLimit) : '',
    packageIds: t.packages.map(p => p.id),
    isActive: t.isActive
  })
  formOpen.value = true
}

function toggleCreatePkg(id: number) {
  teamForm.packageIds = teamForm.packageIds.includes(id)
    ? teamForm.packageIds.filter(x => x !== id)
    : [...teamForm.packageIds, id]
}

async function saveTeamMeta() {
  savingTeam.value = true
  try {
    const cleanParent = teamForm.parentPath
      .split(/\s*\/\s*/)
      .map(s => s.trim())
      .filter(Boolean)
      .join(' / ')
    const cleanLeaf = teamForm.leafName.trim()
    const fullName = cleanParent ? `${cleanParent} / ${cleanLeaf}` : cleanLeaf

    const payload = {
      name: fullName,
      description: teamForm.description.trim(),
      budgetUsd: parseOptionalNumber(teamForm.budgetUsd),
      budgetResetDuration: teamForm.budgetResetDuration || '1M',
      tpmLimit: parseOptionalNumber(teamForm.tpmLimit),
      rpmLimit: parseOptionalNumber(teamForm.rpmLimit),
      isActive: teamForm.isActive
    }
    if (editingTeam.value) {
      await api.updateTeam(editingTeam.value.id, payload)
      toast.add({ title: text('团队配额与信息已更新', 'Team updated'), color: 'success' })
    } else {
      const res = await api.createTeam({
        code: teamForm.code.trim(),
        packageIds: teamForm.packageIds,
        ...payload
      })
      selectedTeamId.value = res.team.id
      toast.add({ title: text('团队已创建并同步至网关', 'Team created & synced'), color: 'success' })
    }
    formOpen.value = false
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    savingTeam.value = false
  }
}

async function handleDelete(t: TeamDTO) {
  try {
    await api.deleteTeam(t.id)
    toast.add({ title: text('团队已删除', 'Team deleted'), color: 'success' })
    if (selectedTeamId.value === t.id) {
      selectedTeamId.value = undefined
      selectedNodeId.value = undefined
    }
    await loadAll()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

onMounted(() => {
  void loadAll()
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VSplitWorkspace
      v-model:mobile-list-open="mobileListOpen"
      :default-size="32"
      :min-size="25"
      :max-size="45"
      :mobile-title="text('团队组织树', 'Team Tree')"
      :mobile-trigger-label="text('切换团队', 'Switch team')"
    >
      <template #mobile-bar>
        <div v-if="activeTeam" class="flex items-center gap-1.5 text-xs text-muted">
          <span class="font-medium text-highlighted">{{ teamLeafName(activeTeam.name) }}</span>
          <span class="font-mono text-[11px]">({{ activeTeam.code }})</span>
        </div>
        <div v-else-if="activeFolderNode" class="flex items-center gap-1.5 text-xs text-muted">
          <span class="font-medium text-highlighted">{{ activeFolderNode.label }}</span>
          <span class="text-[11px]">({{ activeFolderNode.subtreeTeamCount }} {{ text('团队', 'teams') }})</span>
        </div>
      </template>

      <!-- Left: Collapsible Organizational Tree -->
      <template #list>
        <div class="flex h-full min-h-0 flex-col bg-muted/20 dark:bg-muted/15">
          <!-- Tree Header -->
          <div class="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-default px-3.5">
            <div class="flex min-w-0 items-center gap-1.5">
              <UIcon name="i-lucide-git-fork" class="size-4 shrink-0 text-primary" />
              <span class="truncate text-sm font-semibold text-highlighted">{{ text('团队组织树', 'Team Tree') }}</span>
              <span class="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted tabular-nums">
                {{ builtTree.totalMatchedTeams }}
              </span>
            </div>
            <div class="flex shrink-0 items-center gap-0.5">
              <UButton
                size="xs"
                color="neutral"
                variant="ghost"
                square
                icon="i-lucide-unfold-vertical"
                :title="text('全部展开', 'Expand all')"
                @click="expandAllNodes"
              />
              <UButton
                size="xs"
                color="neutral"
                variant="ghost"
                square
                icon="i-lucide-fold-vertical"
                :title="text('全部折叠', 'Collapse all')"
                @click="collapseAllNodes"
              />
              <UButton
                size="xs"
                color="neutral"
                variant="ghost"
                square
                icon="i-lucide-refresh-cw"
                :loading="loading"
                :title="text('刷新', 'Refresh')"
                @click="loadAll"
              />
              <UButton
                size="xs"
                color="primary"
                variant="soft"
                icon="i-lucide-plus"
                :label="text('新建', 'New')"
                class="ms-1"
                @click="openCreate(activeFolderNode?.fullPath || (activeTeam ? teamParentPath(activeTeam.name) : ''))"
              />
            </div>
          </div>

          <!-- Search + Status Filter -->
          <div class="shrink-0 space-y-2 border-b border-default bg-default/50 px-3 py-2.5">
            <UInput
              v-model="searchQuery"
              size="xs"
              icon="i-lucide-search"
              :placeholder="text('搜索末级部门 / 路径 / 编码...', 'Search team name / path / code...')"
              class="w-full"
            >
              <template v-if="searchQuery" #trailing>
                <UButton
                  size="xs"
                  color="neutral"
                  variant="link"
                  icon="i-lucide-x"
                  class="p-0"
                  @click="searchQuery = ''"
                />
              </template>
            </UInput>

            <div class="flex items-center gap-1">
              <UButton
                v-for="item in [
                  { value: 'all' as const, label: text('全部', 'All'), count: teams.length },
                  { value: 'active' as const, label: text('启用', 'Active'), count: teams.filter(t => t.isActive).length },
                  { value: 'disabled' as const, label: text('停用', 'Off'), count: teams.filter(t => !t.isActive).length }
                ]"
                :key="item.value"
                size="xs"
                :color="statusFilter === item.value ? 'primary' : 'neutral'"
                :variant="statusFilter === item.value ? 'soft' : 'ghost'"
                @click="statusFilter = item.value"
              >
                <span>{{ item.label }}</span>
                <span class="ms-1 text-[11px] opacity-70 tabular-nums">{{ item.count }}</span>
              </UButton>
            </div>
          </div>

          <!-- Tree Rows -->
          <VScrollArea class="min-h-0 flex-1" viewport-class="py-1.5" :enable-horizontal="false">
            <div v-if="loading && !teams.length" class="space-y-2 px-3 py-3">
              <USkeleton v-for="i in 8" :key="i" class="h-8 w-full rounded-md" />
            </div>

            <div v-else-if="visibleTreeRows.length" class="space-y-0.5 px-1.5">
              <div
                v-for="{ node, hasChildren, expanded } in visibleTreeRows"
                :key="node.id"
                role="button"
                tabindex="0"
                class="group flex cursor-pointer items-center gap-1.5 rounded-md py-1.5 pe-2.5 text-[13px] transition-colors outline-none select-none focus-visible:ring-1 focus-visible:ring-primary"
                :style="{ paddingLeft: `${8 + node.depth * 14}px` }"
                :class="[
                  selectedNodeId === node.id
                    ? 'bg-primary/[0.09] font-semibold text-primary dark:bg-primary/[0.15]'
                    : 'text-highlighted hover:bg-muted/60',
                  node.team && !node.team.isActive && 'opacity-55'
                ]"
                :title="node.fullPath"
                @click="handleNodeClick(node)"
                @keydown.enter.prevent="handleNodeClick(node)"
              >
                <!-- Expand / Collapse Chevron -->
                <button
                  v-if="hasChildren"
                  type="button"
                  class="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted transition-colors hover:bg-muted hover:text-highlighted"
                  :aria-label="expanded ? text('折叠', 'Collapse') : text('展开', 'Expand')"
                  @click.stop="toggleExpand(node.id)"
                >
                  <UIcon
                    name="i-lucide-chevron-right"
                    class="size-3.5 transition-transform duration-150"
                    :class="expanded && 'rotate-90'"
                  />
                </button>
                <span v-else class="flex size-5 shrink-0 items-center justify-center">
                  <span
                    class="size-1.5 rounded-full"
                    :class="node.team?.isActive ? 'bg-success' : 'bg-dimmed'"
                  />
                </span>

                <!-- Node Icon -->
                <UIcon
                  v-if="hasChildren"
                  :name="expanded ? 'i-lucide-folder-open' : 'i-lucide-folder'"
                  class="size-3.5 shrink-0"
                  :class="selectedNodeId === node.id ? 'text-primary' : 'text-muted'"
                />

                <!-- Leaf-Only Label -->
                <span class="min-w-0 flex-1 truncate leading-5">
                  {{ node.label }}
                </span>

                <!-- Direct Staff Marker when node is BOTH branch & selectable team -->
                <UBadge
                  v-if="hasChildren && node.team"
                  color="neutral"
                  variant="subtle"
                  size="xs"
                  class="shrink-0 text-[10px]"
                >
                  {{ text('直属', 'Direct') }}
                </UBadge>

                <!-- Compact Right Counters -->
                <div class="flex shrink-0 items-center gap-1.5 text-[11px] tabular-nums">
                  <UBadge
                    v-if="node.team && node.team.packages.length > 0"
                    color="primary"
                    variant="subtle"
                    size="xs"
                    class="font-mono text-[10px]"
                  >
                    {{ node.team.packages.length }} {{ text('包', 'pkg') }}
                  </UBadge>
                  <span
                    v-if="node.team && !hasChildren"
                    class="font-mono text-muted"
                    :title="`${node.team.memberCount} ${text('人', 'users')} · ${node.team.keyCount} Keys`"
                  >
                    {{ node.team.memberCount }}{{ text('人', '') }}
                    <span v-if="node.team.keyCount > 0" class="text-primary">·{{ node.team.keyCount }}K</span>
                  </span>
                  <span
                    v-else-if="hasChildren"
                    class="font-mono text-dimmed"
                    :title="`${node.subtreeTeamCount} ${text('个末级团队', 'teams')} · ${node.subtreeMemberCount} ${text('人', 'users')}`"
                  >
                    {{ node.subtreeMemberCount }}{{ text('人', '') }}
                  </span>
                </div>
              </div>
            </div>

            <div v-else class="px-4 py-10 text-center text-xs text-muted">
              {{ text('未找到匹配的部门或团队', 'No matching teams found') }}
            </div>
          </VScrollArea>
        </div>
      </template>

      <!-- Right: Selected Team Governance OR Folder Overview -->
      <template #detail>
        <!-- Case 1: Selected a concrete TeamDTO (Leaf or Direct-Staff node) -->
        <div v-if="activeTeam" class="relative flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
          <!-- 44px Action Header (Leaf Name Only) -->
          <header class="flex h-11 shrink-0 items-center justify-between gap-3 border-b border-default bg-default px-4 sm:px-6">
            <div class="flex min-w-0 items-center gap-2">
              <span class="truncate text-sm font-semibold text-highlighted" :title="activeTeam.name">
                {{ teamLeafName(activeTeam.name) }}
              </span>
              <UBadge v-if="isDirectTeam(activeTeam.name)" color="neutral" variant="subtle" size="xs">
                {{ text('直属成员', 'Direct') }}
              </UBadge>
              <VCopyableText :value="activeTeam.code" mono always-show-icon class="text-xs text-muted" />
              <UBadge :color="activeTeam.isActive ? 'success' : 'neutral'" variant="subtle" size="xs">
                {{ activeTeam.isActive ? text('启用', 'Active') : text('停用', 'Disabled') }}
              </UBadge>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <UButton
                :to="`/keys?teamId=${activeTeam.id}`"
                size="xs"
                color="neutral"
                variant="ghost"
                icon="i-lucide-users"
                :label="text('成员与 Key', 'Users & Keys')"
              />
              <UButton
                size="xs"
                color="neutral"
                variant="outline"
                icon="i-lucide-pencil"
                :label="text('编辑配额', 'Edit quotas')"
                @click="openEdit(activeTeam)"
              />
              <VButtonConfirm
                :button="{ size: 'xs', color: 'error', variant: 'ghost', icon: 'i-lucide-trash-2' }"
                :confirm-button="{ size: 'xs', color: 'error', label: text('确认删除', 'Delete') }"
                @confirm="handleDelete(activeTeam)"
              />
            </div>
          </header>

          <!-- Main Governance Canvas -->
          <VScrollArea class="min-h-0 flex-1" viewport-class="px-5 py-6 pb-24 sm:px-8" :enable-horizontal="false">
            <div class="mx-auto max-w-4xl space-y-6">
              <!-- Subtle Ancestor Breadcrumb (disambiguates duplicate leaf names without cluttering team title) -->
              <div v-if="activeParentCrumbs.length || activeTeam.description" class="space-y-1">
                <nav v-if="activeParentCrumbs.length" class="flex flex-wrap items-center gap-1 text-xs text-muted">
                  <UIcon name="i-lucide-building-2" class="size-3.5 shrink-0 text-dimmed" />
                  <template v-for="(crumb, idx) in activeParentCrumbs" :key="crumb.id">
                    <span v-if="idx > 0" class="text-dimmed">/</span>
                    <button
                      type="button"
                      class="cursor-pointer hover:text-primary hover:underline"
                      @click="jumpToNodeId(crumb.id)"
                    >
                      {{ crumb.label }}
                    </button>
                  </template>
                </nav>
                <p v-if="activeTeam.description" class="text-xs leading-5 text-muted">
                  {{ activeTeam.description }}
                </p>
              </div>

              <!-- 4-Column Hairline Quota Strip -->
              <dl class="grid grid-cols-2 divide-y divide-default overflow-hidden rounded-lg border border-default bg-muted/20 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('团队预算上限', 'Budget Cap') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.budgetUsd != null ? `¥${activeTeam.budgetUsd} / ${activeTeam.budgetResetDuration}` : text('不限', 'Unlimited') }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">TPM {{ text('限流', 'Limit') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.tpmLimit != null ? formatTokens(activeTeam.tpmLimit) : '∞' }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">RPM {{ text('限流', 'Limit') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold text-highlighted tabular-nums">
                    {{ activeTeam.rpmLimit != null ? activeTeam.rpmLimit.toLocaleString() : '∞' }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('成员 / Virtual Keys', 'Users / Keys') }}</dt>
                  <dd class="mt-1 font-mono text-sm font-semibold tabular-nums">
                    <NuxtLink :to="`/keys?teamId=${activeTeam.id}`" class="text-primary hover:underline">
                      {{ activeTeam.memberCount }} / {{ activeTeam.keyCount }}
                    </NuxtLink>
                  </dd>
                </div>
              </dl>

              <!-- Live Package Swap Impact Preview -->
              <section
                v-if="isPackagesDirty"
                class="overflow-hidden rounded-xl border border-primary/35 bg-primary/[0.035]"
              >
                <header class="flex items-center justify-between gap-2 border-b border-primary/20 px-4 py-2.5">
                  <div class="flex items-center gap-2 text-xs font-semibold text-highlighted">
                    <UIcon name="i-lucide-radar" class="size-4 text-primary" />
                    <span>{{ text('团队换包影响预览（绝不覆盖成员个人额外模型）', 'Package Swap Impact Preview (Extra Models Preserved)') }}</span>
                  </div>
                  <UIcon v-if="loadingPreview" name="i-lucide-loader-circle" class="size-3.5 animate-spin text-primary" />
                </header>
                <div v-if="previewData" class="space-y-3 p-4 text-xs">
                  <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('待自动同步成员 Key', 'Member Keys to Sync') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-primary tabular-nums">
                        {{ previewData.affectedKeyCount }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('个人额外模型保留', 'Retained via Extra') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-success tabular-nums">
                        {{ previewData.keysRetainingRemovedViaExtra }}
                      </div>
                    </div>
                    <div class="rounded-lg border border-default bg-default px-3 py-2">
                      <div class="text-[11px] text-muted">{{ text('调整后继承模型数', 'Resulting Inherited') }}</div>
                      <div class="mt-0.5 font-mono text-base font-semibold text-highlighted tabular-nums">
                        {{ draftInheritedModels.length }}
                      </div>
                    </div>
                  </div>
                  <div v-if="previewData.addedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-success">{{ text('新增继承：', 'Added:') }}</span>
                    <UBadge v-for="m in previewData.addedModels" :key="`add-${m.id}`" color="success" variant="soft" size="xs" class="font-mono">
                      + {{ m.fullModelName }}
                    </UBadge>
                  </div>
                  <div v-if="previewData.removedModels.length" class="flex flex-wrap items-center gap-1.5">
                    <span class="text-[11px] font-medium text-error">{{ text('移除继承：', 'Removed:') }}</span>
                    <UBadge v-for="m in previewData.removedModels" :key="`rm-${m.id}`" color="error" variant="soft" size="xs" class="font-mono">
                      - {{ m.fullModelName }}
                    </UBadge>
                  </div>
                </div>
              </section>

              <!-- Interactive Model Package Assignment Grid -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('分配模型包', 'Assigned Model Packages') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('勾选此团队绑定的模型包，团队成员 Virtual Key 将自动获得全部所选包的模型并集。', 'Select packages bound to this team; member keys automatically inherit their union.') }}
                    </p>
                  </div>
                  <UButton to="/packages" size="xs" color="neutral" variant="ghost" trailing-icon="i-lucide-arrow-up-right" :label="text('管理模型包', 'Packages')" />
                </header>

                <div v-if="allPackages.length" class="grid gap-2.5 p-4 sm:grid-cols-2">
                  <div
                    v-for="pkg in allPackages"
                    :key="pkg.id"
                    role="button"
                    tabindex="0"
                    class="flex cursor-pointer flex-col gap-2 rounded-lg border p-3 text-xs transition-colors"
                    :class="[
                      draftPackageIds.includes(pkg.id)
                        ? 'border-primary/40 bg-primary/[0.04] text-highlighted'
                        : 'border-default/80 bg-default text-muted',
                      !pkg.isActive && 'opacity-55'
                    ]"
                    @click="toggleDraftPackage(pkg.id)"
                    @keydown.enter.prevent="toggleDraftPackage(pkg.id)"
                    @keydown.space.prevent="toggleDraftPackage(pkg.id)"
                  >
                    <div class="flex items-start justify-between gap-2">
                      <div class="flex min-w-0 items-center gap-2">
                        <UCheckbox
                          :model-value="draftPackageIds.includes(pkg.id)"
                          @click.stop
                          @update:model-value="toggleDraftPackage(pkg.id)"
                        />
                        <div class="min-w-0">
                          <span class="font-semibold text-highlighted">{{ pkg.name }}</span>
                          <span class="ms-1.5 font-mono text-[11px] text-muted">{{ pkg.code }}</span>
                        </div>
                      </div>
                      <UBadge :color="pkg.isActive ? 'primary' : 'neutral'" variant="subtle" size="xs" class="tabular-nums">
                        {{ pkg.models.length }} {{ text('模型', 'models') }}
                      </UBadge>
                    </div>
                    <div v-if="pkg.models.length" class="flex flex-wrap gap-1 ps-6">
                      <UBadge
                        v-for="m in pkg.models.slice(0, 6)"
                        :key="m.id"
                        color="neutral"
                        variant="outline"
                        size="xs"
                        class="font-mono"
                      >
                        {{ m.modelKey }}
                      </UBadge>
                      <UBadge v-if="pkg.models.length > 6" color="neutral" variant="soft" size="xs">
                        +{{ pkg.models.length - 6 }}
                      </UBadge>
                    </div>
                    <p v-else class="ps-6 text-[11px] text-dimmed">{{ text('包内暂无模型', 'No models in package') }}</p>
                  </div>
                </div>
                <div v-else class="p-8">
                  <UEmpty
                    icon="i-lucide-package"
                    :title="text('尚未创建模型包', 'No model packages created')"
                    :description="text('先在模型包治理中创建模型包，再分配给团队。', 'Create model packages first before assigning them to teams.')"
                  />
                </div>
              </section>

              <!-- Resulting Inherited Models Union -->
              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">
                      {{ text('团队默认继承模型并集 (Union(TeamPackages))', 'Team Inherited Models Union') }}
                    </h3>
                    <p class="mt-0.5 text-xs text-muted">
                      {{ text('已自动去重并过滤停用模型；每位成员的最终可用模型为「团队继承 ∪ 个人额外」。', 'Deduplicated active models inherited by every member key in this team.') }}
                    </p>
                  </div>
                  <UBadge color="info" variant="soft" size="xs" class="tabular-nums">
                    {{ draftInheritedModels.length }}
                  </UBadge>
                </header>
                <div class="p-4">
                  <div v-if="draftInheritedModels.length" class="flex flex-wrap gap-1.5">
                    <UBadge
                      v-for="m in draftInheritedModels"
                      :key="m.id"
                      color="info"
                      variant="subtle"
                      size="sm"
                      class="font-mono"
                    >
                      {{ m.fullModelName }}
                      <span class="ms-1 text-[10px] opacity-70">[{{ m.sources.join(', ') }}]</span>
                    </UBadge>
                  </div>
                  <p v-else class="text-xs text-muted">
                    {{ text('当前无默认继承模型（未分配有效模型包）。', 'No inherited models (no active packages selected).') }}
                  </p>
                </div>
              </section>
            </div>
          </VScrollArea>

          <VUnsavedBar
            position="sticky"
            :dirty="isPackagesDirty"
            :saving="savingPackages"
            :change-count="diffCount"
            :message="text('团队模型包绑定已修改，保存后将重算并同步全部成员 Key', 'Team package bindings changed — save to recompute & sync member keys')"
            @discard="syncDraftFromActive"
            @save="saveTeamPackages"
          />
        </div>

        <!-- Case 2: Selected an Organizational Folder Node -->
        <div v-else-if="activeFolderNode" class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
          <header class="flex h-11 shrink-0 items-center justify-between gap-3 border-b border-default bg-default px-4 sm:px-6">
            <div class="flex min-w-0 items-center gap-2">
              <UIcon name="i-lucide-folder-open" class="size-4 shrink-0 text-primary" />
              <span class="truncate text-sm font-semibold text-highlighted">{{ activeFolderNode.label }}</span>
              <UBadge color="neutral" variant="subtle" size="xs" class="tabular-nums">
                {{ activeFolderNode.subtreeTeamCount }} {{ text('个子团队', 'teams') }}
              </UBadge>
            </div>
            <UButton
              size="xs"
              color="primary"
              variant="soft"
              icon="i-lucide-plus"
              :label="text('在此节点下新建团队', 'New Child Team')"
              @click="openCreate(activeFolderNode.fullPath)"
            />
          </header>

          <VScrollArea class="min-h-0 flex-1" viewport-class="px-5 py-6 sm:px-8" :enable-horizontal="false">
            <div class="mx-auto max-w-4xl space-y-6">
              <nav v-if="activeParentCrumbs.length" class="flex flex-wrap items-center gap-1 text-xs text-muted">
                <UIcon name="i-lucide-building-2" class="size-3.5 shrink-0 text-dimmed" />
                <template v-for="(crumb, idx) in activeParentCrumbs" :key="crumb.id">
                  <span v-if="idx > 0" class="text-dimmed">/</span>
                  <button type="button" class="cursor-pointer hover:text-primary hover:underline" @click="jumpToNodeId(crumb.id)">
                    {{ crumb.label }}
                  </button>
                </template>
              </nav>

              <dl class="grid grid-cols-2 divide-y divide-default overflow-hidden rounded-lg border border-default bg-muted/20 sm:grid-cols-4 sm:divide-x sm:divide-y-0">
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('下属末级团队', 'Descendant Teams') }}</dt>
                  <dd class="mt-1 font-mono text-base font-semibold text-highlighted tabular-nums">
                    {{ activeFolderNode.subtreeTeamCount }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('汇总人员', 'Total Members') }}</dt>
                  <dd class="mt-1 font-mono text-base font-semibold text-highlighted tabular-nums">
                    {{ activeFolderNode.subtreeMemberCount.toLocaleString() }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('已签发 Key', 'Issued Keys') }}</dt>
                  <dd class="mt-1 font-mono text-base font-semibold text-primary tabular-nums">
                    {{ activeFolderNode.subtreeKeyCount }}
                  </dd>
                </div>
                <div class="px-3.5 py-2.5">
                  <dt class="text-[11px] text-dimmed">{{ text('已配模型包团队', 'Teams with Packages') }}</dt>
                  <dd class="mt-1 font-mono text-base font-semibold text-success tabular-nums">
                    {{ activeFolderNode.subtreeBoundPackageTeams }} / {{ activeFolderNode.subtreeTeamCount }}
                  </dd>
                </div>
              </dl>

              <section class="overflow-hidden rounded-xl border border-default bg-default">
                <header class="flex items-center justify-between border-b border-default px-4 py-3">
                  <div>
                    <h3 class="text-sm font-semibold text-highlighted">{{ text('下级组织节点', 'Direct Sub-Nodes') }}</h3>
                    <p class="mt-0.5 text-xs text-muted">{{ text('点击下级目录继续展开，或点击具体团队进入模型包与限流治理。', 'Click a branch to drill down or select a team to configure packages & limits.') }}</p>
                  </div>
                  <span class="font-mono text-xs text-muted tabular-nums">{{ activeFolderNode.children.length }}</span>
                </header>
                <div class="divide-y divide-default">
                  <button
                    v-for="ch in activeFolderNode.children"
                    :key="ch.id"
                    type="button"
                    class="flex w-full cursor-pointer items-center justify-between gap-3 px-4 py-3 text-left text-xs transition-colors hover:bg-muted/40"
                    @click="jumpToNodeId(ch.id)"
                  >
                    <div class="flex min-w-0 items-center gap-2">
                      <UIcon
                        :name="ch.children.length ? 'i-lucide-folder' : 'i-lucide-users'"
                        class="size-4 shrink-0"
                        :class="ch.children.length ? 'text-muted' : 'text-primary'"
                      />
                      <span class="truncate font-medium text-highlighted">{{ ch.label }}</span>
                      <UBadge v-if="ch.team && ch.team.packages.length > 0" color="primary" variant="subtle" size="xs">
                        {{ ch.team.packages.length }} {{ text('模型包', 'pkgs') }}
                      </UBadge>
                    </div>
                    <div class="flex shrink-0 items-center gap-3 font-mono text-[11px] text-muted tabular-nums">
                      <span v-if="ch.children.length">{{ ch.subtreeTeamCount }} {{ text('团队', 'teams') }}</span>
                      <span>{{ ch.subtreeMemberCount }} {{ text('人', 'users') }}</span>
                      <span>{{ ch.subtreeKeyCount }} Keys</span>
                      <UIcon name="i-lucide-chevron-right" class="size-3.5 text-dimmed" />
                    </div>
                  </button>
                </div>
              </section>
            </div>
          </VScrollArea>
        </div>

        <!-- Case 3: Empty State -->
        <div v-else class="flex flex-1 items-center justify-center p-8">
          <UEmpty
            icon="i-lucide-users"
            :title="text('暂无团队', 'No teams yet')"
            :description="text('创建团队并设置预算上限、TPM/RPM 限流与默认模型包。', 'Create teams with budgets, rate limits, and model packages.')"
          >
            <template #actions>
              <UButton color="primary" size="sm" icon="i-lucide-plus" :label="text('新建团队', 'New Team')" @click="openCreate()" />
            </template>
          </UEmpty>
        </div>
      </template>
    </VSplitWorkspace>

    <!-- Create / Edit Team Slideover -->
    <USlideover
      v-model:open="formOpen"
      :title="editingTeam ? text('编辑团队配额与信息', 'Edit Team') : text('新建团队', 'Create Team')"
      :ui="{ content: 'w-full max-w-lg' }"
    >
      <template #body>
        <UForm
          id="team-meta-form"
          :schema="teamSchema"
          :state="teamForm"
          class="space-y-4"
          @submit="saveTeamMeta"
        >
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="code" :label="text('团队编码 (code)', 'Team Code')" required>
              <UInput v-model="teamForm.code" :disabled="!!editingTeam" placeholder="e.g. team-rd" class="w-full font-mono" />
            </UFormField>
            <UFormField name="leafName" :label="text('团队名称（末级节点）', 'Team Name (Leaf)')" required>
              <UInput v-model="teamForm.leafName" placeholder="e.g. 数智化部" class="w-full" />
            </UFormField>
          </div>
          <UFormField name="parentPath" :label="text('上级组织路径（选填，用 / 分隔层级）', 'Parent Org Path (optional, slash-separated)')">
            <UInput v-model="teamForm.parentPath" placeholder="e.g. 集团总部 / 集团职能部门" class="w-full" />
          </UFormField>
          <UFormField name="description" :label="text('描述', 'Description')">
            <UTextarea v-model="teamForm.description" :rows="2" class="w-full" />
          </UFormField>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="budgetUsd" :label="text('预算上限 (¥，留空不限)', 'Budget (¥)')">
              <UInput v-model="teamForm.budgetUsd" type="number" step="1" placeholder="e.g. 500" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="budgetResetDuration" :label="text('预算重置周期', 'Reset Duration')">
              <USelect
                v-model="teamForm.budgetResetDuration"
                :items="[
                  { label: text('每月 (1M)', 'Monthly (1M)'), value: '1M' },
                  { label: text('每周 (1w)', 'Weekly (1w)'), value: '1w' },
                  { label: text('每天 (1d)', 'Daily (1d)'), value: '1d' },
                  { label: text('每小时 (1h)', 'Hourly (1h)'), value: '1h' }
                ]"
                class="w-full"
              />
            </UFormField>
          </div>

          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <UFormField name="tpmLimit" :label="text('TPM 限流（留空不限）', 'TPM Limit')">
              <UInput v-model="teamForm.tpmLimit" type="number" placeholder="e.g. 2000000" class="w-full tabular-nums" />
            </UFormField>
            <UFormField name="rpmLimit" :label="text('RPM 限流（留空不限）', 'RPM Limit')">
              <UInput v-model="teamForm.rpmLimit" type="number" placeholder="e.g. 600" class="w-full tabular-nums" />
            </UFormField>
          </div>

          <div v-if="!editingTeam && allPackages.length" class="space-y-2">
            <div class="text-xs font-medium text-highlighted">{{ text('初始分配模型包', 'Initial Model Packages') }}</div>
            <div class="max-h-40 space-y-1 overflow-y-auto rounded-lg border border-default p-2">
              <label v-for="p in allPackages" :key="p.id" class="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-xs hover:bg-muted/50">
                <UCheckbox :model-value="teamForm.packageIds.includes(p.id)" @update:model-value="toggleCreatePkg(p.id)" />
                <span class="font-medium text-highlighted">{{ p.name }}</span>
                <span class="font-mono text-muted">({{ p.code }} · {{ p.models.length }})</span>
              </label>
            </div>
          </div>

          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="teamForm.isActive" :label="text('启用团队', 'Active')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="team-meta-form" color="primary" :loading="savingTeam" :label="text('保存并同步', 'Save & Sync')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
