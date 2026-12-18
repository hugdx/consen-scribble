import type { RepoInfo, RepoPage } from '../../api/types'
import { accumulatePages, type PagedList } from './prText'

/** `old` plus the repositories of `incoming` it does not have; a repeated one takes the newer data in its old place. */
function mergeRepos(old: RepoInfo[], incoming: RepoInfo[]): RepoInfo[] {
  const fresh = new Map(incoming.map(r => [r.fullName, r]))
  const out = old.map(r => fresh.get(r.fullName) ?? r)
  const have = new Set(old.map(r => r.fullName))
  for (const r of incoming) if (!have.has(r.fullName)) { have.add(r.fullName); out.push(r) }
  return out
}

/** The search results accumulated so far: `pages` is the number of pages that arrived. */
export type RepoList = PagedList<RepoInfo>

/** The list after page `pageNumber` of list `key` arrived (prText's rules; a repeated repository is kept once, with the newer data). */
export function accumulateRepos(prev: RepoList | null, key: string, pageNumber: number, page: RepoPage): RepoList {
  return accumulatePages(prev, key, pageNumber, page, mergeRepos)
}
