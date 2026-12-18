import type { RepoInfo, RepoPage } from '../../api/types'

/** The search results accumulated so far: `pages` is the number of pages that arrived. */
export interface RepoList { key: string; pages: number; items: RepoInfo[]; hasMore: boolean }

/** The list after page `pageNumber` of list `key` arrived (the rules of prText's accumulate; a repeated repository is kept once, with the newer data). */
export function accumulateRepos(prev: RepoList | null, key: string, pageNumber: number, page: RepoPage): RepoList {
  const merge = (old: RepoInfo[]): RepoInfo[] => {
    const fresh = new Map(page.items.map(r => [r.fullName, r]))
    const out = old.map(r => fresh.get(r.fullName) ?? r)
    const have = new Set(old.map(r => r.fullName))
    for (const r of page.items) if (!have.has(r.fullName)) { have.add(r.fullName); out.push(r) }
    return out
  }
  if (pageNumber === 1) return { key, pages: 1, items: merge([]), hasMore: page.hasMore }
  if (!prev || prev.key !== key || pageNumber !== prev.pages + 1) return prev ?? { key, pages: 0, items: [], hasMore: false }
  return { key, pages: pageNumber, items: merge(prev.items), hasMore: page.hasMore }
}
