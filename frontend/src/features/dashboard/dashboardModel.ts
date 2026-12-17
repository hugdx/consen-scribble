import type { Dashboard, RecentRepoInfo } from '../../api/types'

export interface Section { id: string; title: string; kind: 'pinned' | 'category' | 'recent'; repos: RecentRepoInfo[] }

const MAX_NAME = 100

/** Id of a category's section; the prefix keeps it apart from 'pinned' and 'recent' whatever the user names it. */
export const categoryId = (name: string) => `cat:${name}`

/**
 * The sections of the start page: Pinned, then each category, then the remaining recent repositories. A repository
 * appears once, in the first section that lists it. Empty pinned / recent sections are omitted, an empty category stays.
 */
export function dashboardSections(d: Dashboard, recent: string[], infos: RecentRepoInfo[]): Section[] {
  const byPath = new Map(infos.map(i => [i.path, i]))
  const info = (path: string): RecentRepoInfo => byPath.get(path) ?? { path, branch: '', missing: true }
  const shown = new Set<string>()
  const take = (paths: string[]): RecentRepoInfo[] => {
    const out: RecentRepoInfo[] = []
    for (const p of paths) {
      if (shown.has(p)) continue
      shown.add(p)
      out.push(info(p))
    }
    return out
  }
  const sections: Section[] = []
  const pinned = take(d.pinned)
  if (pinned.length > 0) sections.push({ id: 'pinned', title: 'Pinned', kind: 'pinned', repos: pinned })
  for (const c of d.categories) sections.push({ id: categoryId(c.name), title: c.name, kind: 'category', repos: take(c.repos) })
  const rest = take(recent)
  if (rest.length > 0) sections.push({ id: 'recent', title: 'Recent repositories', kind: 'recent', repos: rest })
  return sections
}

/** Why `name` cannot be a category name, or null. `except` is the category being renamed (it may keep its own name). */
export function categoryNameError(d: Dashboard, name: string, except?: string): string | null {
  const n = name.trim()
  if (n === '') return 'Enter a name'
  if ([...n].length > MAX_NAME) return `The name is too long (at most ${MAX_NAME} characters)`
  const key = n.toLowerCase()
  const skip = except?.trim().toLowerCase()
  if (d.categories.some(c => c.name.toLowerCase() === key && c.name.toLowerCase() !== skip)) return `A category named "${n}" exists`
  return null
}

export function addCategory(d: Dashboard, name: string): Dashboard {
  return { ...d, categories: [...d.categories, { name: name.trim(), repos: [] }] }
}

export function renameCategory(d: Dashboard, from: string, to: string): Dashboard {
  return { ...d, categories: d.categories.map(c => c.name === from ? { ...c, name: to.trim() } : c) }
}

export function deleteCategory(d: Dashboard, name: string): Dashboard {
  return { ...d, categories: d.categories.filter(c => c.name !== name) }
}

/** Moves a repository into the category `name`; null takes it out of its category. A repository is in one category. */
export function moveToCategory(d: Dashboard, path: string, name: string | null): Dashboard {
  return {
    ...d,
    categories: d.categories.map(c => {
      const repos = c.repos.filter(r => r !== path)
      return c.name === name ? { ...c, repos: [...repos, path] } : { ...c, repos }
    }),
  }
}

export function togglePin(d: Dashboard, path: string): Dashboard {
  return { ...d, pinned: d.pinned.includes(path) ? d.pinned.filter(p => p !== path) : [...d.pinned, path] }
}

export function forgetRepo(d: Dashboard, path: string): Dashboard {
  return {
    pinned: d.pinned.filter(p => p !== path),
    categories: d.categories.map(c => ({ ...c, repos: c.repos.filter(r => r !== path) })),
  }
}

/**
 * Reads the collapsed section ids kept in localStorage (UI memory, not a setting). A value that is not a JSON list
 * means nothing is collapsed; it is only a view preference, and the next toggle rewrites it.
 */
export function parseCollapsed(raw: string | null): string[] {
  if (raw === null) return []
  let v: unknown
  try { v = JSON.parse(raw) } catch { return [] }
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []
}

export function toggleCollapsed(collapsed: string[], id: string): string[] {
  return collapsed.includes(id) ? collapsed.filter(x => x !== id) : [...collapsed, id]
}

/** Keeps a renamed category's collapsed state: its key moves from `cat:<from>` to `cat:<to>`. */
export function renameCollapsed(collapsed: string[], from: string, to: string): string[] {
  const old = categoryId(from)
  return collapsed.map(id => id === old ? categoryId(to.trim()) : id)
}

/** Why "Remove from dashboard" is unavailable in read-only mode, or null. Recent-only repositories can always go. */
export function removeBlockedReason(d: Dashboard, path: string, readOnly: boolean): string | null {
  if (!readOnly) return null
  const kept = d.pinned.includes(path) || d.categories.some(c => c.repos.includes(path))
  return kept ? 'The settings file is read-only, so pins and categories cannot change' : null
}
