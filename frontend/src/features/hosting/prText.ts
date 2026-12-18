import type { PullRequest, PullRequestPage, RepoInfo } from '../../api/types'

/** Open | Draft | Closed | Merged (a closed draft is Closed). */
export function prStateLabel(pr: Pick<PullRequest, 'state' | 'draft'>): string {
  if (pr.state === 'merged') return 'Merged'
  if (pr.state === 'closed') return 'Closed'
  return pr.draft ? 'Draft' : 'Open'
}

/** `prev` plus the pull requests of `next` it does not have yet; a repeated number takes the newer data in its old place. */
export function mergePages(prev: PullRequest[], next: PullRequestPage): PullRequest[] {
  const fresh = new Map(next.items.map(p => [p.number, p]))
  const out = prev.map(p => fresh.get(p.number) ?? p)
  const have = new Set(prev.map(p => p.number))
  for (const p of next.items) if (!have.has(p.number)) { have.add(p.number); out.push(p) }
  return out
}

/** pr/<n>, then pr/<n>-2, pr/<n>-3, … (never a name in `existing`). */
export function defaultPrBranch(n: number, existing: string[]): string {
  const taken = new Set(existing.map(b => b.toLowerCase()))
  if (!taken.has(`pr/${n}`)) return `pr/${n}`
  for (let i = 2; ; i++) if (!taken.has(`pr/${n}-${i}`)) return `pr/${n}-${i}`
}

/** Why a branch name cannot be used ('' when it can). Git's own rules are checked by Go; this refuses the obvious and an existing name (case-insensitive: branches collide on case-folding file systems). */
export function branchProblem(name: string, existing: string[]): string {
  const n = name.trim()
  if (!n) return 'Enter a branch name'
  if (n.startsWith('-')) return 'A branch name cannot start with "-"'
  if (existing.some(b => b.toLowerCase() === n.toLowerCase())) return `A branch named "${n}" already exists`
  return ''
}

/** The list accumulated so far: `pages` is the number of pages that arrived (not the number requested). */
export type PrList = PagedList<PullRequest>

/** A list built page by page: `pages` is the number of pages that arrived (not the number requested). */
export interface PagedList<T> { key: string; pages: number; items: T[]; hasMore: boolean }

/**
 * The list after page `pageNumber` of list `key` arrived. Page 1 always starts a fresh list; any other page
 * counts only as the very next page of the same list (a repeat, a skipped page or another list is ignored).
 * `merge(old, incoming)` combines the items.
 */
export function accumulatePages<T>(
  prev: PagedList<T> | null, key: string, pageNumber: number, page: { items: T[]; hasMore: boolean },
  merge: (old: T[], incoming: T[]) => T[],
): PagedList<T> {
  if (pageNumber === 1) return { key, pages: 1, items: merge([], page.items), hasMore: page.hasMore }
  if (!prev || prev.key !== key || pageNumber !== prev.pages + 1) return prev ?? { key, pages: 0, items: [], hasMore: false }
  return { key, pages: pageNumber, items: merge(prev.items, page.items), hasMore: page.hasMore }
}

/** The list after page `pageNumber` of pull request list `key` arrived (see accumulatePages). */
export function accumulate(prev: PrList | null, key: string, pageNumber: number, page: PullRequestPage): PrList {
  return accumulatePages(prev, key, pageNumber, page, (old, items) => mergePages(old, { items, hasMore: page.hasMore }))
}

/** The page to request next: one after what was accumulated for `key`, else 1 (a failed page is asked for again). */
export function nextPage(acc: { key: string; pages: number } | null, key: string): number {
  return acc && acc.key === key ? acc.pages + 1 : 1
}

/** The newest result of a load, as tagged with its key. A null value with no error is a load the user cancelled. */
export interface LoadResult<T> { key: string; value: T | null; error: string }

/** What a load shows for `key`: a result of another key never counts, and a disabled load shows nothing. */
export function pick<T>(r: LoadResult<T> | null, key: string, enabled: boolean): { value: T | null; error: string; loading: boolean } {
  if (!enabled) return { value: null, error: '', loading: false }
  if (!r || r.key !== key) return { value: null, error: '', loading: true }
  return { value: r.value, error: r.error, loading: false }
}

/** The repositories whose pull requests can be listed: the remote's own and, for a fork, its parent. */
export function repoChoices(own: string, info: RepoInfo | null): string[] {
  return info?.parent ? [own, info.parent.fullName] : [own]
}

/** The clone address of `repo` (owner/name) as the repository info reports it, else ''. */
export function cloneUrlFor(repo: string, info: RepoInfo | null): string {
  const want = repo.toLowerCase()
  for (let r: RepoInfo | null = info; r; r = r.parent) if (r.fullName.toLowerCase() === want) return r.cloneUrl
  return ''
}

/** "path:line" of a review comment, "path" without a line, '' for a conversation comment. */
export function reviewLocation(c: { path: string; line: number }): string {
  if (!c.path) return ''
  return c.line > 0 ? `${c.path}:${c.line}` : c.path
}
