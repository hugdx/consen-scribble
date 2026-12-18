import type { Branch, PushOptions, PushRefspec } from '../../api/types'

/** One line of the "Several branches" table. */
export interface PushRow { local: string; remote: string; push: boolean; force: boolean; del: boolean; isNew: boolean
  /** The remote name was typed by the user: a refresh keeps it. */
  edited?: boolean }

/** What the dialog is set to push: branches tab (current / several / all) or tags tab (one tag / all tags). */
export type PushMode = 'current' | 'several' | 'all' | 'tag' | 'tags'

export interface PushForm {
  remote: string
  mode: PushMode
  /** Current branch ("" when HEAD is detached) and the name to push it to. */
  branch: string
  remoteBranch: string
  rows: PushRow[]
  tagName: string
  setUpstream: boolean
  tags: boolean
  force: boolean
  forceIfIncludes: boolean
  recurseSubmodules: PushOptions['recurseSubmodules']
}

/** The remote branch a local branch pushes to: its upstream when that lives on `remote`, else the same name. */
export function remoteNameFor(b: Branch, remote: string): string {
  const prefix = remote + '/'
  return b.upstream.startsWith(prefix) && b.upstream.length > prefix.length ? b.upstream.slice(prefix.length) : b.name
}

const stripHeads = (n: string) => n.replace(/^refs\/heads\//, '')

/**
 * Local branches as rows: remote name = upstream branch when the upstream is on `remote`, else the same name;
 * push = isCurrent; isNew = the remote name is not in remoteHeads (when given) or has no `${remote}/<name>` tracking branch.
 */
export function initialRows(branches: Branch[], remote: string, remoteHeads: string[] | null): PushRow[] {
  const tracking = new Set(branches.filter(b => b.isRemote).map(b => b.name))
  return branches.filter(b => !b.isRemote)
    .map(b => {
      const name = remoteNameFor(b, remote)
      const isNew = remoteHeads ? !remoteHeads.includes(name) : !tracking.has(`${remote}/${name}`)
      return { local: b.name, remote: name, push: b.isCurrent, force: false, del: false, isNew }
    })
    .sort((a, b) => (a.local < b.local ? -1 : a.local > b.local ? 1 : 0))
}

/** Fresh rows (e.g. after the remote changed) that keep the push / force / delete choices made on `old`. */
export function refreshRows(old: PushRow[], fresh: PushRow[]): PushRow[] {
  const byLocal = new Map(old.map(r => [r.local, r]))
  return fresh.map(r => {
    const o = byLocal.get(r.local)
    return o ? { ...r, push: o.push, force: o.force, del: o.del, ...(o.edited ? { remote: o.remote, edited: true } : {}) } : r
  })
}

/** Recomputes isNew from the heads listed on the remote, keeping every edit. */
export function applyHeads(rows: PushRow[], heads: string[]): PushRow[] {
  return rows.map(r => ({ ...r, isNew: r.remote.trim() !== '' && !heads.includes(stripHeads(r.remote.trim())) }))
}

/** Only pushed or deleted rows; a deletion carries just the remote name. */
export function rowsToRefspecs(rows: PushRow[]): PushRefspec[] {
  const out: PushRefspec[] = []
  for (const r of rows) {
    if (r.del) out.push({ local: '', remote: r.remote.trim(), force: false, delete: true })
    else if (r.push) out.push({ local: r.local, remote: r.remote.trim(), force: r.force, delete: false })
  }
  return out
}

/** One line per destructive part: force pushes (global force: one line per pushed ref) and remote branch deletions. */
export function dangerLines(o: PushOptions, remoteName: string): string[] {
  const lines: string[] = []
  for (const rs of o.refspecs) {
    if (rs.delete) lines.push(`Delete ${remoteName}/${rs.remote}`)
    else if (o.force || rs.force) lines.push(`Force push ${rs.local} → ${rs.remote || rs.local}`)
  }
  if (o.force) {
    if (o.branch) lines.push(`Force push ${o.branch} → ${o.branch}`)
    if (o.allBranches) lines.push('Force push all branches')
    if (o.allTags) lines.push('Force push all tags')
    if (o.tagName) lines.push(`Force push tag ${o.tagName}`)
  }
  if (o.force && o.tags && !o.allTags) lines.push('Force push all tags')
  return lines
}

/**
 * Validation for the dialog state. `localBranches` are the local branch names: a row without a remote branch
 * name is only allowed for an existing local branch, HEAD or a full refs/ name (as the backend requires).
 */
export function pushFormError(o: PushOptions, mode: PushMode, localBranches: string[]): string | null {
  if (!o.remote.trim()) return 'Choose a remote'
  if (o.allBranches && o.tags) return 'All branches cannot be pushed together with tags'
  if (mode === 'current' && !o.branch && o.refspecs.length === 0) return 'Check out a branch to push'
  if (mode === 'tag' && !o.tagName.trim()) return 'Choose a tag'
  if (mode === 'several') {
    if (o.refspecs.length === 0) return 'Select at least one branch to push or delete'
    for (const rs of o.refspecs) {
      if (rs.delete) {
        if (!rs.remote.trim()) return 'Enter the remote branch to delete'
      } else if (!rs.remote.trim() && !localBranches.includes(rs.local) && rs.local !== 'HEAD' && !rs.local.startsWith('refs/')) {
        return `Enter the remote branch name for ${rs.local}`
      }
    }
  }
  return null
}

/** Builds the options sent to the backend. An explicit remote is always sent (the backend's default ignores push config). */
export function pushOptions(f: PushForm): PushOptions {
  const o: PushOptions = {
    remote: f.remote.trim(), branch: '', refspecs: [], allBranches: false, allTags: false, tagName: '',
    setUpstream: false, force: f.force, forceIfIncludes: false, tags: false, recurseSubmodules: f.recurseSubmodules,
  }
  let anyForce = f.force
  switch (f.mode) {
    case 'current': {
      const rb = f.remoteBranch.trim()
      if (rb && rb !== f.branch) o.refspecs = [{ local: f.branch, remote: rb, force: false, delete: false }]
      else o.branch = f.branch
      o.setUpstream = f.setUpstream
      o.tags = f.tags
      break
    }
    case 'several':
      o.refspecs = rowsToRefspecs(f.rows)
      anyForce ||= o.refspecs.some(r => r.force)
      o.tags = f.tags
      break
    case 'all': o.allBranches = true; break
    case 'tag': o.tagName = f.tagName.trim(); break
    case 'tags': o.allTags = true; break
  }
  o.forceIfIncludes = f.forceIfIncludes && anyForce
  return o
}
