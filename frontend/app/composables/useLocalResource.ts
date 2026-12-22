import type { MaybeRefOrGetter } from 'vue'
import { createLocalQuerySource, type FieldMetadata, type QueryRequest, type QuerySource, type ResourcePermission } from 'v-nuxt-ui/infra'

export function makeFieldMeta(
  key: string,
  type: FieldMetadata['type'] = 'string',
  operators?: string[]
): FieldMetadata {
  const defaultOps = type === 'number'
    ? ['eq', 'ne', 'gt', 'gte', 'lt', 'lte', 'between']
    : type === 'boolean'
      ? ['eq']
      : type === 'enum'
        ? ['eq', 'ne', 'in', 'not_in']
        : type === 'datetime' || type === 'date'
          ? ['gte', 'lte', 'between']
          : ['contains', 'eq', 'ne', 'starts_with']

  return {
    key,
    type,
    nullable: true,
    filterable: true,
    sortable: true,
    readable: true,
    aggregatable: type === 'number',
    groupable: type === 'string' || type === 'enum' || type === 'boolean',
    operators: operators ?? defaultOps
  }
}

export interface CloseAiLocalSourceOptions<Row extends Record<string, any>> {
  resource: string
  rows: MaybeRefOrGetter<Row[]>
  fields: FieldMetadata[]
  actions?: Partial<ResourcePermission['actions']>
  onLoad?: () => Promise<void>
  onDelete?: (id: number) => Promise<void>
}

export function createCloseAiLocalSource<Row extends Record<string, any>>(
  options: CloseAiLocalSourceOptions<Row>
): QuerySource<Row> & {
  exportAll: (req: QueryRequest, onItem: (item: Row) => void, signal?: AbortSignal) => Promise<number>
  delete?: (id: number) => Promise<void>
  batchDelete?: (ids: number[]) => Promise<void>
} {
  let inflightLoad: Promise<void> | null = null

  async function runLoad() {
    if (!options.onLoad) return
    if (!inflightLoad) {
      inflightLoad = options.onLoad().finally(() => {
        inflightLoad = null
      })
    }
    await inflightLoad
  }

  const columnGrant = {
    view: true,
    create: true,
    edit: true,
    filter: true,
    sort: true,
    export: true
  }

  const base = createLocalQuerySource<Row>({
    resource: options.resource,
    rows: options.rows,
    fields: options.fields,
    permissions: {
      resource: options.resource,
      controlled: false,
      rowControlled: false,
      actions: {
        view: true,
        create: options.actions?.create ?? true,
        edit: options.actions?.edit ?? true,
        delete: options.actions?.delete ?? Boolean(options.onDelete),
        export: options.actions?.export ?? true
      },
      columns: Object.fromEntries(options.fields.map(f => [f.key, columnGrant]))
    }
  })

  return {
    ...base,
    // useResourceQuery calls metadata() on initial load and on toolbar Refresh (refresh(true)),
    // while local filter/sort/pagination only calls query() — keeping local interactions instant
    // and toolbar Refresh wired directly to live backend reloads!
    async metadata() {
      await runLoad()
      return base.metadata()
    },
    ...(options.onDelete
      ? {
          delete: async (id: number) => {
            await options.onDelete!(id)
          },
          batchDelete: async (ids: number[]) => {
            for (const id of ids) {
              await options.onDelete!(id)
            }
          }
        }
      : {})
  }
}
