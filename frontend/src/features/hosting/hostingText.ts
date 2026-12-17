import type { AccountView, Branch, HostedRemote, HostKind, TokenKind, WebTarget } from '../../api/types'

export const HOST_LABEL: Record<HostKind, string> = {
  github: 'GitHub', gitlab: 'GitLab', azure: 'Azure DevOps', bitbucket: 'Bitbucket', gitea: 'Gitea',
}

/** Account kinds (a Jenkins server has an account but is not a Git host). */
export const TOKEN_KIND_LABEL: Record<TokenKind, string> = { github: 'GitHub', gitlab: 'GitLab', azure: 'Azure DevOps', jenkins: 'Jenkins' }

/** "GitHub (api.github.com) · octo". */
export function accountLabel(a: AccountView): string {
  let host = a.origin
  try { host = new URL(a.origin).host } catch { /* keep the origin text */ }
  return `${TOKEN_KIND_LABEL[a.kind]} (${host})${a.login ? ` · ${a.login}` : a.user ? ` · ${a.user}` : ''}`
}

/** The remote the hosting actions use: the default remote when hosted, else origin, else the first hosted one. */
export function pickHostedRemote(list: HostedRemote[], defaultRemote: string): HostedRemote | null {
  return list.find(h => h.remote === defaultRemote) ?? list.find(h => h.remote === 'origin') ?? list[0] ?? null
}

export interface BrowserTarget { label: string; remote: string; target: WebTarget }

const target = (kind: WebTarget['kind'], ref: string): WebTarget => ({ kind, ref, path: '', line: 0, base: '' })

/** The "Open in browser" entries for a commit: the commit, then each branch, remote branch and tag on it. */
export function browserTargets(refs: { name: string; kind: string }[], hash: string, hosted: HostedRemote[], defaultRemote: string): BrowserTarget[] {
  const main = pickHostedRemote(hosted, defaultRemote)
  if (!main) return []
  const out: BrowserTarget[] = [{ label: 'Commit', remote: main.remote, target: target('commit', hash) }]
  for (const r of refs) {
    if (r.kind === 'branch') out.push({ label: `Branch ${r.name}`, remote: main.remote, target: target('branch', r.name) })
    else if (r.kind === 'tag') out.push({ label: `Tag ${r.name}`, remote: main.remote, target: target('tag', r.name) })
    else if (r.kind === 'remote' && !r.name.endsWith('/HEAD')) {
      const h = hosted.filter(x => r.name.startsWith(x.remote + '/')).sort((a, b) => b.remote.length - a.remote.length)[0]
      if (!h) continue
      const branch = r.name.slice(h.remote.length + 1)
      out.push({ label: `Branch ${branch} on ${h.remote}`, remote: h.remote, target: target('branch', branch) })
    }
  }
  return out
}

/** A name for the remote of a fork: the owner, else fork, fork-2, … (never one that exists). */
export function forkRemoteName(owner: string, existing: string[]): string {
  if (owner && !existing.includes(owner)) return owner
  if (!existing.includes('fork')) return 'fork'
  for (let n = 2; ; n++) if (!existing.includes(`fork-${n}`)) return `fork-${n}`
}

/** Whether the head branch of a pull request is on the remote (no network: from the branch list). */
export function prHeadState(branches: Branch[], head: string, remote: string): { kind: 'missing' | 'ahead' | 'ok'; ahead: number } {
  const ref = `${remote}/${head}`
  if (!branches.some(b => b.isRemote && b.name === ref)) return { kind: 'missing', ahead: 0 }
  const local = branches.find(b => !b.isRemote && b.name === head)
  if (local && local.upstream === ref && local.ahead > 0) return { kind: 'ahead', ahead: local.ahead }
  return { kind: 'ok', ahead: 0 }
}

/** The remote whose repository is `prRepo` (owner/name), else ''. */
export function fetchSourceFor(prRepo: string, hosted: HostedRemote[]): string {
  return hosted.find(h => `${h.repo.owner}/${h.repo.name}` === prRepo)?.remote ?? ''
}
