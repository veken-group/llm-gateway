import type { TeamDTO } from '~/types/api'

const PATH_SEP_RE = /\s+\/\s+/
const DIRECT_SUFFIX_RE = /[（(]直属[）)]$/

export function splitTeamPath(fullName?: string | null): string[] {
  const raw = (fullName || '').trim()
  if (!raw) return []
  return raw.split(PATH_SEP_RE).map(s => s.trim()).filter(Boolean)
}

export function isDirectTeam(fullName?: string | null): boolean {
  const segs = splitTeamPath(fullName)
  if (!segs.length) return false
  return DIRECT_SUFFIX_RE.test(segs[segs.length - 1]!)
}

/**
 * Returns ONLY the last segment (leaf node name) of a hierarchical team path.
 * E.g. "维科技术 / 东莞基地 / 东莞PACK厂 / SMT / 品质科" -> "品质科"
 *      "维科技术 / 东莞基地 / 东莞PACK厂 / SMT（直属）" -> "SMT"
 */
export function teamLeafName(fullName?: string | null, stripDirectSuffix = true): string {
  const segs = splitTeamPath(fullName)
  if (!segs.length) return ''
  const last = segs[segs.length - 1]!
  if (!stripDirectSuffix) return last
  return last.replace(DIRECT_SUFFIX_RE, '').trim() || last
}

/**
 * Returns the ancestor path before the leaf segment (empty if top-level).
 * Useful for subtle breadcrumbs and disambiguation tooltips when multiple branches share a leaf name.
 */
export function teamParentPath(fullName?: string | null): string {
  const segs = splitTeamPath(fullName)
  if (segs.length <= 1) return ''
  return segs.slice(0, -1).join(' / ')
}

export interface TeamTreeNode {
  id: string
  label: string
  fullPath: string
  depth: number
  team: TeamDTO | null
  children: TeamTreeNode[]
  subtreeTeamCount: number
  subtreeMemberCount: number
  subtreeKeyCount: number
  subtreeBoundPackageTeams: number
  subtreeTeams: TeamDTO[]
}

export interface BuiltTeamTree {
  roots: TeamTreeNode[]
  nodeById: Map<string, TeamTreeNode>
  teamIdToNodeId: Map<number, string>
  ancestorIdsByTeamId: Map<number, string[]>
  totalMatchedTeams: number
}

export function buildTeamTree(
  teams: TeamDTO[],
  opts: {
    search?: string
    statusFilter?: 'all' | 'active' | 'disabled'
  } = {}
): BuiltTeamTree {
  const statusFilter = opts.statusFilter ?? 'all'
  const query = (opts.search || '').trim().toLowerCase()

  const filtered = teams.filter((t) => {
    if (statusFilter === 'active' && !t.isActive) return false
    if (statusFilter === 'disabled' && t.isActive) return false
    if (!query) return true
    const leaf = teamLeafName(t.name).toLowerCase()
    return (
      leaf.includes(query)
      || t.name.toLowerCase().includes(query)
      || t.code.toLowerCase().includes(query)
      || (t.description || '').toLowerCase().includes(query)
    )
  })

  const rootMap = new Map<string, TeamTreeNode>()
  const nodeById = new Map<string, TeamTreeNode>()
  const teamIdToNodeId = new Map<number, string>()
  const ancestorIdsByTeamId = new Map<number, string[]>()

  function getOrCreateChild(
    parentChildren: TeamTreeNode[],
    parentMap: Map<string, TeamTreeNode>,
    parentId: string,
    parentFullPath: string,
    segment: string,
    depth: number
  ): TeamTreeNode {
    const id = parentId ? `${parentId}::${segment}` : segment
    const existing = parentMap.get(id)
    if (existing) return existing
    const fullPath = parentFullPath ? `${parentFullPath} / ${segment}` : segment
    const node: TeamTreeNode = {
      id,
      label: segment,
      fullPath,
      depth,
      team: null,
      children: [],
      subtreeTeamCount: 0,
      subtreeMemberCount: 0,
      subtreeKeyCount: 0,
      subtreeBoundPackageTeams: 0,
      subtreeTeams: []
    }
    parentMap.set(id, node)
    parentChildren.push(node)
    nodeById.set(id, node)
    return node
  }

  const childMaps = new Map<string, Map<string, TeamTreeNode>>()
  const rootList: TeamTreeNode[] = []

  for (const team of filtered) {
    const rawSegs = splitTeamPath(team.name)
    const segs = rawSegs.length ? [...rawSegs] : [team.name || team.code]
    const lastIdx = segs.length - 1
    const rawLast = segs[lastIdx]!
    const normalizedLast = rawLast.replace(DIRECT_SUFFIX_RE, '').trim() || rawLast
    segs[lastIdx] = normalizedLast

    let currentChildren = rootList
    let currentMap = rootMap
    let parentId = ''
    let parentFullPath = ''
    const ancestors: string[] = []
    let targetNode: TeamTreeNode | null = null

    for (let i = 0; i < segs.length; i++) {
      const seg = segs[i]!
      const node = getOrCreateChild(currentChildren, currentMap, parentId, parentFullPath, seg, i)
      if (i < segs.length - 1) {
        ancestors.push(node.id)
      }
      targetNode = node
      parentId = node.id
      parentFullPath = node.fullPath
      let nextMap = childMaps.get(node.id)
      if (!nextMap) {
        nextMap = new Map<string, TeamTreeNode>()
        childMaps.set(node.id, nextMap)
      }
      currentMap = nextMap
      currentChildren = node.children
    }

    if (targetNode) {
      if (targetNode.team) {
        // Defensive fallback if two teams ever share the exact canonical path
        ancestors.push(targetNode.id)
        const dupSeg = rawLast !== normalizedLast ? rawLast : `${normalizedLast} (${team.code})`
        const child = getOrCreateChild(currentChildren, currentMap, parentId, parentFullPath, dupSeg, segs.length)
        child.team = team
        targetNode = child
      } else {
        targetNode.team = team
      }
      teamIdToNodeId.set(team.id, targetNode.id)
      ancestorIdsByTeamId.set(team.id, ancestors)
    }
  }

  function finalize(nodes: TeamTreeNode[]) {
    for (const node of nodes) {
      finalize(node.children)
      let teamCount = 0
      let memberCount = 0
      let keyCount = 0
      let boundPkgTeams = 0
      const subtreeTeams: TeamDTO[] = []

      if (node.team) {
        teamCount += 1
        memberCount += node.team.memberCount
        keyCount += node.team.keyCount
        if (node.team.packages.length > 0) boundPkgTeams += 1
        subtreeTeams.push(node.team)
      }
      for (const ch of node.children) {
        teamCount += ch.subtreeTeamCount
        memberCount += ch.subtreeMemberCount
        keyCount += ch.subtreeKeyCount
        boundPkgTeams += ch.subtreeBoundPackageTeams
        subtreeTeams.push(...ch.subtreeTeams)
      }
      node.subtreeTeamCount = teamCount
      node.subtreeMemberCount = memberCount
      node.subtreeKeyCount = keyCount
      node.subtreeBoundPackageTeams = boundPkgTeams
      node.subtreeTeams = subtreeTeams
    }

    nodes.sort((a, b) => {
      const aBranch = a.children.length > 0 ? 1 : 0
      const bBranch = b.children.length > 0 ? 1 : 0
      if (aBranch !== bBranch) return bBranch - aBranch
      return a.label.localeCompare(b.label, 'zh-CN')
    })
  }

  finalize(rootList)

  return {
    roots: rootList,
    nodeById,
    teamIdToNodeId,
    ancestorIdsByTeamId,
    totalMatchedTeams: filtered.length
  }
}

export interface VisibleTeamTreeRow {
  node: TeamTreeNode
  hasChildren: boolean
  expanded: boolean
}

export function flattenVisibleTeamTree(
  roots: TeamTreeNode[],
  expandedIds: Set<string>,
  forceExpandAll = false
): VisibleTeamTreeRow[] {
  const rows: VisibleTeamTreeRow[] = []
  function walk(nodes: TeamTreeNode[]) {
    for (const node of nodes) {
      const hasChildren = node.children.length > 0
      const expanded = hasChildren && (forceExpandAll || expandedIds.has(node.id))
      rows.push({ node, hasChildren, expanded })
      if (expanded) {
        walk(node.children)
      }
    }
  }
  walk(roots)
  return rows
}
