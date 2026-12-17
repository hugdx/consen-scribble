import type { AddSubmoduleOptions, Submodule, UpdateSubmodulesOptions } from '../../api/types'

export function statusLabel(s: Pick<Submodule, 'status' | 'dirty'>): string {
  switch (s.status) {
    case 'uninitialized': return 'not initialized'
    case 'clean': return 'up to date'
    case 'modified': return 'local changes'
    case 'outofdate': return s.dirty ? 'out of date, local changes' : 'out of date'
    case 'conflict': return 'merge conflict'
  }
}

/** Submodules that need the user's attention (anything but up to date). */
export const attentionCount = (list: Submodule[]): number => list.filter(s => s.status !== 'clean').length

export function submoduleSummary(list: Submodule[]): string {
  if (list.length === 0) return ''
  const n = attentionCount(list)
  if (n === 0) return `${list.length} submodule(s), all up to date`
  const count = (st: Submodule['status']) => list.filter(s => s.status === st).length
  const parts = [
    [count('conflict'), 'with conflicts'], [count('modified'), 'with local changes'],
    [count('outofdate'), 'out of date'], [count('uninitialized'), 'not initialized'],
  ].filter(([c]) => c !== 0).map(([c, t]) => `${c} ${t}`)
  return `${list.length} submodule(s): ${parts.join(', ')}`
}

/** The folder git would pick for a repository URL: its last segment without ".git". */
export function defaultSubmodulePath(url: string): string {
  let u = url.trim().replace(/[/\\]+$/, '')
  if (u.endsWith('.git')) u = u.slice(0, -4)
  u = u.replace(/[/\\]+$/, '')
  return u.slice(Math.max(u.lastIndexOf('/'), u.lastIndexOf('\\'), u.lastIndexOf(':')) + 1)
}

export interface AddSubmoduleForm { url: string; path: string; branch: string }

export function addSubmoduleError(f: AddSubmoduleForm): string | null {
  if (f.url.trim() === '') return 'Enter the repository URL'
  const path = f.path.trim()
  if (path === '') return 'Enter the path'
  if (path.startsWith('-')) return 'The path can\'t start with "-"'
  return null
}

export const addSubmoduleOptions = (f: AddSubmoduleForm): AddSubmoduleOptions =>
  ({ url: f.url.trim(), path: f.path.trim(), branch: f.branch.trim() })

export interface UpdateForm { recursive: boolean; init: boolean; remote: boolean; force: boolean }
export const DEFAULT_UPDATE_FORM: UpdateForm = { recursive: true, init: true, remote: false, force: false }

export const updateOptions = (f: UpdateForm, paths: string[]): UpdateSubmodulesOptions =>
  ({ recursive: f.recursive, init: f.init, remote: f.remote, force: f.force, paths })

/**
 * Direct submodules (of the open repository) to update after a checkout or pull: for each out-of-date
 * entry, itself when direct, else the direct submodule that encloses it. Unique, in list order.
 */
export function autoUpdatePaths(list: Submodule[]): string[] {
  const out: string[] = []
  for (const s of list) {
    if (s.status !== 'outofdate') continue
    const direct = s.parent === '' ? s : list.find(p => p.parent === '' && s.path.startsWith(p.path + '/'))
    if (direct && !out.includes(direct.path)) out.push(direct.path)
  }
  return out
}

/** True when HEAD is known on both sides and moved (a checkout or pull that changed nothing needs no update). */
export const headMoved = (before: string | undefined, after: string | undefined): boolean =>
  !!before && !!after && before !== after

/**
 * Submodules to update after an operation: out of date AND with a gitlink that changed during it.
 * One the user moved on purpose (not staged in the superproject) is out of date too, but its gitlink
 * did not change, so it is never rewound.
 */
export const autoUpdateTargets = (list: Submodule[], changed: string[]): string[] =>
  autoUpdatePaths(list).filter(p => changed.includes(p))

export function removeSubmoduleText(s: Submodule): string {
  return `Remove submodule ${s.path}? Its folder and its repository copy (including commits that were not pushed) are deleted. The removal is staged: commit to finish.`
    + (s.dirty ? '\nIt has local changes, which are lost.' : '')
}

/** Adds a tip to git's "transport 'file' not allowed" refusal of local-path URLs. */
export function submoduleErrorHint(error: string): string {
  return error.includes("transport 'file' not allowed")
    ? error + '\nTip: git refuses local-path submodule URLs unless protocol.file.allow is set to always (the default changed in the October 2022 security releases).'
    : error
}

/** Last segment of a path ('/' or '\' separated, trailing separators ignored). */
export function baseName(path: string): string {
  return path.replace(/[/\\]+$/, '').split(/[/\\]/).pop() ?? ''
}

/** How many submodules enclose `s` (0 for a direct submodule of the open repository). */
export function nestingLevel(s: Submodule, list: Submodule[]): number {
  let level = 0
  let cur = s
  while (cur.parent !== '' && level <= list.length) { // the bound stops a malformed cycle
    level++
    const next = list.find(p => p.path === cur.parent)
    if (!next) break
    cur = next
  }
  return level
}

/** Data tagged with the repository root it was loaded for. */
export interface Scoped<T> { root: string; value: T }

/** The value when it belongs to `root`, else `empty` (a repository switch must never show the previous one's data). */
export function scopedValue<T>(data: Scoped<T> | null, root: string, empty: T): T {
  return data !== null && data.root === root ? data.value : empty
}
