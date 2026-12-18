import type { AccountView, Branch, HostedRemote, HostKind, HostServer, RepoInfo, TokenKind, WebTarget } from '../../api/types'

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

/** The title suggested for a pull request: the subject of its only commit, else the branch name as words. */
export function defaultPrTitle(branch: string, subjects: string[]): string {
  if (subjects.length === 1 && subjects[0].trim()) return subjects[0].trim()
  const words = branch.replace(/[-_]+/g, ' ').trim()
  return words.charAt(0).toUpperCase() + words.slice(1)
}

const GITHUB_API = 'https://api.github.com'
const trimSlash = (u: string) => u.trim().replace(/\/+$/, '')

/** The API base of a configured GitHub server (mirror of Go's GitHubAPIBase for a known server). */
export function githubApiBase(server: HostServer): string {
  return trimSlash(server.apiUrl) || `${trimSlash(server.webUrl)}/api/v3`
}

export interface SearchServer { label: string; apiUrl: string }

const hostOf = (u: string) => { try { return new URL(u).host } catch { return u } }

/** The servers the repository search offers: github.com (apiUrl ''), then the configured GitHub servers. */
export function searchServers(servers: HostServer[]): SearchServer[] {
  return [
    { label: 'github.com', apiUrl: '' },
    ...servers.filter(s => s.kind === 'github').map(s => ({ label: hostOf(s.webUrl), apiUrl: githubApiBase(s) })),
  ]
}

/** The address a search result is cloned from ('' when the server gave none that Go accepted). */
export function cloneUrlOf(info: Pick<RepoInfo, 'cloneUrl' | 'sshUrl'>, ssh: boolean): string {
  return ssh ? info.sshUrl : info.cloneUrl
}

/** The saved GitHub account whose token is sent to `apiUrl` ('' = github.com), when it has one. */
export function accountForApi(accounts: AccountView[], apiUrl: string): AccountView | null {
  let origin: string
  try { origin = new URL(apiUrl.trim() || GITHUB_API).origin } catch { return null }
  return accounts.find(a => a.kind === 'github' && a.hasToken && a.origin === origin) ?? null
}

/** The remote ref of a base branch (`<remote>/<base>`) when it exists locally, else ''. */
export function baseRefFor(branches: Branch[], remote: string, base: string): string {
  const ref = `${remote}/${base}`
  return branches.some(b => b.isRemote && b.name === ref) ? ref : ''
}

/** The name a fork's remote is derived from: the organisation, else the account's login (or user). */
export function forkOwner(organization: string, account: AccountView | null): string {
  return organization.trim() || account?.login || account?.user || ''
}

/** Why a fork's remote cannot get this name ('' when it can): empty, or taken (case-insensitive: remotes live in config keys and ref folders). */
export function remoteNameProblem(name: string, existing: string[]): string {
  const n = name.trim()
  if (!n) return 'Enter a name for the remote'
  if (existing.some(e => e.toLowerCase() === n.toLowerCase())) return `A remote named "${n}" already exists`
  return ''
}

/** The answer tagged with the repository it is for, or null (drop it) when Go read it for another repository than `root`. */
export function snapshotFor<T>(root: string, goRoot: string, value: T): { root: string; value: T } | null {
  return goRoot === root ? { root, value } : null
}
