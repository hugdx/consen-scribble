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
  const taken = new Set(existing)
  if (!taken.has(`pr/${n}`)) return `pr/${n}`
  for (let i = 2; ; i++) if (!taken.has(`pr/${n}-${i}`)) return `pr/${n}-${i}`
}

/** Why a branch name cannot be used ('' when it can). Git's own rules are checked by Go; this refuses the obvious and an existing name. */
export function branchProblem(name: string, existing: string[]): string {
  const n = name.trim()
  if (!n) return 'Enter a branch name'
  if (n.startsWith('-')) return 'A branch name cannot start with "-"'
  if (existing.includes(n)) return `A branch named "${n}" already exists`
  return ''
}

export interface PrList { key: string; items: PullRequest[]; hasMore: boolean }

/** The list after a page arrived: appended to the list of the same key, else a fresh one. */
export function accumulate(prev: PrList | null, key: string, page: PullRequestPage): PrList {
  return { key, items: mergePages(prev && prev.key === key ? prev.items : [], page), hasMore: page.hasMore }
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
