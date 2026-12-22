<script setup lang="ts">
import * as z from 'zod'
import type { DropdownMenuItem, TableColumn } from '@nuxt/ui'
import type { ResourceCardView } from '#v/types'
import type { DescriptionItem } from '#v/components/data/DescriptionList.vue'
import type { TeamDTO, UserDTO } from '~/types/api'

defineOptions({ name: 'CloseAiUsersPage' })

const { text } = useLibraryLocale()
const route = useRoute()
const api = useCloseAiApi()
const toast = useToast()

const users = ref<UserDTO[]>([])
const teams = ref<TeamDTO[]>([])
const statusTab = ref<'all' | 'active' | 'disabled'>('all')
const quickFacets = ref<Record<string, any>>(
  route.query.teamId ? { teamId: [Number(route.query.teamId)] } : {}
)
const quickSearch = ref('')
const tableRef = useTemplateRef<{ refresh: (reload?: boolean) => Promise<void> }>('tableRef')

const detailOpen = ref(false)
const detailRow = ref<UserDTO | null>(null)

const formOpen = ref(false)
const editingUser = ref<UserDTO | null>(null)
const saving = ref(false)
const formState = reactive({
  username: '',
  displayName: '',
  email: '',
  teamId: null as number | null,
  isActive: true
})

const formSchema = computed(() =>
  z.object({
    username: z.string().trim().min(1, text('请输入用户名', 'Username is required')),
    displayName: z.string().trim().min(1, text('请输入姓名', 'Display name is required')),
    email: z.string().trim().refine(v => !v || /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(v), text('请输入有效邮箱', 'Invalid email'))
  })
)

const avatarTones = [
  'bg-sky-500/[0.11] text-sky-700 dark:bg-sky-400/[0.14] dark:text-sky-300',
  'bg-violet-500/[0.11] text-violet-700 dark:bg-violet-400/[0.14] dark:text-violet-300',
  'bg-emerald-500/[0.11] text-emerald-700 dark:bg-emerald-400/[0.14] dark:text-emerald-300',
  'bg-amber-500/[0.12] text-amber-700 dark:bg-amber-400/[0.14] dark:text-amber-300',
  'bg-rose-500/[0.11] text-rose-700 dark:bg-rose-400/[0.14] dark:text-rose-300',
  'bg-slate-500/[0.12] text-slate-700 dark:bg-slate-400/[0.15] dark:text-slate-300'
] as const

function avatarClass(id: number): string {
  return avatarTones[Math.abs(id) % avatarTones.length]!
}

function userInitial(u: UserDTO): string {
  return (u.displayName || u.username || '?').trim().slice(0, 1).toUpperCase()
}

async function fetchUsers() {
  const [uRes, tRes] = await Promise.all([api.listUsers(), api.listTeams()])
  users.value = uRes.items || []
  teams.value = tRes.items || []
}

const filteredRows = computed(() => {
  const q = quickSearch.value.trim().toLowerCase()
  const teamIds = quickFacets.value.teamId as number[] | undefined
  return users.value.filter((u) => {
    if (statusTab.value === 'active' && !u.isActive) return false
    if (statusTab.value === 'disabled' && u.isActive) return false
    if (teamIds?.length && (!u.teamId || !teamIds.includes(u.teamId))) return false
    if (!q) return true
    return (
      u.username.toLowerCase().includes(q)
      || u.displayName.toLowerCase().includes(q)
      || u.email.toLowerCase().includes(q)
      || (u.teamName || '').toLowerCase().includes(q)
    )
  })
})

const fields = [
  makeFieldMeta('displayName', 'string'),
  makeFieldMeta('username', 'string'),
  makeFieldMeta('email', 'string'),
  makeFieldMeta('teamName', 'enum'),
  makeFieldMeta('keyCount', 'number'),
  makeFieldMeta('isActive', 'boolean'),
  makeFieldMeta('createdAt', 'datetime')
]

const source = createCloseAiLocalSource<UserDTO>({
  resource: 'closeai-users',
  rows: filteredRows,
  fields,
  onLoad: fetchUsers,
  onDelete: async (id) => {
    await api.deleteUser(id)
    await fetchUsers()
    toast.add({ title: text('人员已删除', 'User deleted'), color: 'success' })
  }
})

async function reloadTable() {
  try {
    await tableRef.value?.refresh(true)
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  }
}

watch([statusTab, quickFacets, quickSearch], () => {
  void tableRef.value?.refresh()
}, { deep: true })

const statusTabs = computed(() => [
  { value: 'all', label: text('全部', 'All'), count: users.value.length },
  { value: 'active', label: text('正常', 'Active'), count: users.value.filter(u => u.isActive).length },
  { value: 'disabled', label: text('停用', 'Disabled'), count: users.value.filter(u => !u.isActive).length }
])

const teamOptions = computed(() => [
  { label: text('未绑定团队', 'No Team'), value: null },
  ...teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
])

const quickFilterFacets = computed(() => [
  {
    key: 'teamId',
    label: text('默认团队', 'Team'),
    icon: 'i-lucide-users',
    multiple: true,
    options: teams.value.map(t => ({ label: `${t.name} (${t.code})`, value: t.id }))
  }
])

const filterChoices = computed(() => ({
  teamName: teams.value.map(t => ({ label: t.name, value: t.name })),
  isActive: [
    { label: text('正常', 'Active'), value: true },
    { label: text('停用', 'Disabled'), value: false }
  ]
}))

const columns = computed<TableColumn<UserDTO>[]>(() => [
  { accessorKey: 'displayName', header: text('人员 / 账号', 'User'), size: 220 },
  { accessorKey: 'email', header: text('邮箱', 'Email'), size: 220 },
  { accessorKey: 'teamName', header: text('默认团队', 'Default Team'), size: 170 },
  { accessorKey: 'keyCount', header: text('名下 Key 数', 'Keys'), size: 110 },
  { accessorKey: 'isActive', header: text('状态', 'Status'), size: 100 },
  { accessorKey: 'createdAt', header: text('创建时间', 'Created'), size: 170 }
])

const cardView = computed<ResourceCardView>(() => ({
  defaultLayout: 'table',
  columns: 3,
  gap: 12,
  density: 'standard',
  titleField: 'displayName',
  statusField: 'isActive',
  statusColor: ({ value }) => value ? 'success' : 'neutral',
  fields: ['username', 'email', 'teamName', 'keyCount']
}))

const detailItems = computed<DescriptionItem<UserDTO>[]>(() => [
  { key: 'displayName', label: text('姓名', 'Display Name') },
  { key: 'username', label: text('用户名', 'Username') },
  { key: 'email', label: text('邮箱', 'Email'), span: 2 },
  { key: 'teamName', label: text('默认团队', 'Default Team') },
  { key: 'keyCount', label: text('Virtual Key 数', 'Virtual Keys') },
  { key: 'isActive', label: text('状态', 'Active') },
  { key: 'createdAt', label: text('创建时间', 'Created'), format: v => formatTime(String(v || '')) }
])

function openCreate() {
  editingUser.value = null
  Object.assign(formState, {
    username: '',
    displayName: '',
    email: '',
    teamId: null,
    isActive: true
  })
  formOpen.value = true
}

function openEdit(u: UserDTO) {
  editingUser.value = u
  Object.assign(formState, {
    username: u.username,
    displayName: u.displayName,
    email: u.email,
    teamId: u.teamId,
    isActive: u.isActive
  })
  formOpen.value = true
}

function openDetail(u: UserDTO) {
  detailRow.value = u
  detailOpen.value = true
}

async function saveUser() {
  saving.value = true
  try {
    if (editingUser.value) {
      await api.updateUser(editingUser.value.id, {
        displayName: formState.displayName.trim(),
        email: formState.email.trim(),
        teamId: formState.teamId,
        isActive: formState.isActive
      })
      toast.add({ title: text('人员信息已更新', 'User updated'), color: 'success' })
    } else {
      await api.createUser({
        username: formState.username.trim(),
        displayName: formState.displayName.trim(),
        email: formState.email.trim(),
        teamId: formState.teamId,
        isActive: formState.isActive
      })
      toast.add({ title: text('人员已创建', 'User created'), color: 'success' })
    }
    formOpen.value = false
    await reloadTable()
  } catch (err) {
    toast.add({ title: extractErrorMessage(err), color: 'error' })
  } finally {
    saving.value = false
  }
}

function rowMenuItems(row: UserDTO): DropdownMenuItem[] {
  return [
    {
      label: text('查看名下 Virtual Keys', 'View Virtual Keys'),
      icon: 'i-lucide-key-round',
      to: `/keys?userId=${row.id}`
    }
  ]
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-hidden bg-default">
    <VResourceTable
      ref="tableRef"
      :source="source"
      :columns="columns"
      :title="text('人员台账', 'Users Directory')"
      settings-key="closeai:users"
      :card-view="cardView"
      :search-fields="['displayName', 'username', 'email', 'teamName']"
      :filter-choices="filterChoices"
      :row-menu-items="rowMenuItems"
      :display-fn-in-delete-modal="(row: UserDTO) => `${row.displayName} (@${row.username})`"
      :default-page-size="20"
      fill
      row-dblclick-action="detail"
      @create="openCreate"
      @edit="openEdit"
      @detail="openDetail"
    >
      <template #quick-filters>
        <VQuickFilterBar
          v-model:active-tab="statusTab"
          v-model:filters="quickFacets"
          v-model:search="quickSearch"
          :tabs="statusTabs"
          :facets="quickFilterFacets"
          searchable
          :search-placeholder="text('检索姓名 / 账号 / 邮箱...', 'Search name / username / email...')"
        >
          <template #right>
            <UButton
              to="/keys"
              size="xs"
              color="neutral"
              variant="outline"
              icon="i-lucide-key-round"
              :label="text('Virtual Keys', 'Virtual Keys')"
            />
          </template>
        </VQuickFilterBar>
      </template>

      <template #displayName-cell="{ row }">
        <div class="flex min-w-0 items-center gap-2.5" :class="!row.original.isActive && 'opacity-50'">
          <span
            class="flex size-7 shrink-0 items-center justify-center rounded-full text-xs font-semibold"
            :class="avatarClass(row.original.id)"
          >
            {{ userInitial(row.original) }}
          </span>
          <div class="min-w-0">
            <div class="truncate font-medium text-highlighted">{{ row.original.displayName }}</div>
            <div class="truncate font-mono text-xs text-muted">@{{ row.original.username }}</div>
          </div>
        </div>
      </template>

      <template #email-cell="{ row }">
        <VTableCellText :text="row.original.email || '—'" class="text-xs text-muted" />
      </template>

      <template #teamName-cell="{ row }">
        <VTableCellBadge
          v-if="row.original.teamName"
          color="info"
          variant="soft"
          :label="row.original.teamName"
        />
        <span v-else class="text-xs text-dimmed">—</span>
      </template>

      <template #keyCount-cell="{ row }">
        <NuxtLink
          :to="`/keys?userId=${row.original.id}`"
          class="font-mono text-xs font-medium tabular-nums"
          :class="row.original.keyCount > 0 ? 'text-primary hover:underline' : 'text-dimmed'"
          @click.stop
        >
          {{ row.original.keyCount }}
        </NuxtLink>
      </template>

      <template #isActive-cell="{ row }">
        <VTableCellBadge
          :color="row.original.isActive ? 'success' : 'neutral'"
          variant="subtle"
          :label="row.original.isActive ? text('正常', 'Active') : text('停用', 'Disabled')"
        />
      </template>

      <template #createdAt-cell="{ row }">
        <VTableCellText :text="formatTime(row.original.createdAt)" :copyable="false" class="text-xs text-muted tabular-nums" />
      </template>

      <template #card="{ row }">
        <div class="space-y-2.5" :class="!row.original.isActive && 'opacity-60'">
          <div class="flex items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2.5">
              <span
                class="flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold"
                :class="avatarClass(row.original.id)"
              >
                {{ userInitial(row.original) }}
              </span>
              <div class="min-w-0">
                <p class="truncate text-sm font-semibold text-highlighted">{{ row.original.displayName }}</p>
                <p class="truncate font-mono text-xs text-muted">@{{ row.original.username }}</p>
              </div>
            </div>
            <VTableCellBadge
              :color="row.original.isActive ? 'success' : 'neutral'"
              variant="subtle"
              :label="row.original.isActive ? text('正常', 'Active') : text('停用', 'Disabled')"
            />
          </div>
          <div class="flex items-center justify-between border-t border-default pt-2 text-xs">
            <span class="truncate text-muted">{{ row.original.teamName || text('未绑定团队', 'No team') }}</span>
            <NuxtLink :to="`/keys?userId=${row.original.id}`" class="font-mono text-primary hover:underline tabular-nums" @click.stop>
              {{ row.original.keyCount }} Keys
            </NuxtLink>
          </div>
        </div>
      </template>
    </VResourceTable>

    <VDetailDrawer
      v-model:open="detailOpen"
      :title="detailRow ? `${detailRow.displayName} (@${detailRow.username})` : text('人员详情', 'User Details')"
      :data="detailRow"
      :items="detailItems"
      :columns="2"
    >
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton
            v-if="detailRow"
            :to="`/keys?userId=${detailRow.id}`"
            color="neutral"
            variant="outline"
            icon="i-lucide-key-round"
            :label="text('查看名下 Keys', 'View Keys')"
          />
          <UButton
            v-if="detailRow"
            color="primary"
            icon="i-lucide-pencil"
            :label="text('编辑', 'Edit')"
            @click="() => { detailOpen = false; openEdit(detailRow!) }"
          />
        </div>
      </template>
    </VDetailDrawer>

    <USlideover
      v-model:open="formOpen"
      :title="editingUser ? text('编辑人员信息', 'Edit User') : text('新增人员', 'Add User')"
      :ui="{ content: 'w-full max-w-md' }"
    >
      <template #body>
        <UForm
          id="user-form"
          :schema="formSchema"
          :state="formState"
          class="space-y-4"
          @submit="saveUser"
        >
          <UFormField name="username" :label="text('用户名 (username)', 'Username')" required>
            <UInput v-model="formState.username" :disabled="!!editingUser" placeholder="e.g. zhangsan" class="w-full font-mono" />
          </UFormField>
          <UFormField name="displayName" :label="text('姓名 / 昵称', 'Display Name')" required>
            <UInput v-model="formState.displayName" placeholder="e.g. 张三" class="w-full" />
          </UFormField>
          <UFormField name="email" :label="text('工作邮箱', 'Email')">
            <UInput v-model="formState.email" type="email" placeholder="zhangsan@company.com" class="w-full" />
          </UFormField>
          <UFormField name="teamId" :label="text('默认所属团队', 'Default Team')">
            <USelectMenu
              v-model="formState.teamId"
              value-key="value"
              virtualize
              :items="teamOptions"
              :placeholder="text('搜索并选择团队...', 'Search & select team...')"
              class="w-full"
            />
          </UFormField>
          <div class="rounded-lg border border-default bg-muted/20 p-3.5">
            <USwitch v-model="formState.isActive" :label="text('启用账号', 'Active')" />
          </div>
        </UForm>
      </template>
      <template #footer>
        <div class="flex w-full justify-end gap-2">
          <UButton color="neutral" variant="outline" :label="text('取消', 'Cancel')" @click="formOpen = false" />
          <UButton type="submit" form="user-form" color="primary" :loading="saving" :label="text('保存', 'Save')" />
        </div>
      </template>
    </USlideover>
  </div>
</template>
