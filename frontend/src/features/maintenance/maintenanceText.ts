import type { GcOptions, GitProcess, LostObject, ObjectCounts, ReflogEntry, RepoFileKind } from '../../api/types'

export type RepoDialog = 'gc' | 'indexLock' | 'kill' | 'lost' | 'reflog' | { file: RepoFileKind } | 'sparse' | 'lfs'

const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB']

/** Binary size: whole bytes below 1 KiB, one decimal above. */
export function formatBytes(n: number): string {
  let v = Math.max(0, n)
  let u = 0
  while (v >= 1024 && u < UNITS.length - 1) { v /= 1024; u++ }
  return u === 0 ? `${Math.round(v)} B` : `${v.toFixed(1)} ${UNITS[u]}`
}

/** "just now", "5 minutes ago", "2 hours ago", "3 days ago" for a unix time in seconds. */
export function ageText(unixSeconds: number, nowMs: number): string {
  const s = Math.floor(nowMs / 1000 - unixSeconds)
  if (s < 60) return 'just now'
  const unit = (n: number, name: string) => `${n} ${name}${n === 1 ? '' : 's'} ago`
  if (s < 3600) return unit(Math.floor(s / 60), 'minute')
  if (s < 86400) return unit(Math.floor(s / 3600), 'hour')
  return unit(Math.floor(s / 86400), 'day')
}

/** The danger-confirm text of a gc, or null when the prune mode loses nothing. */
export function gcConfirmText(prune: GcOptions['prune']): string | null {
  if (prune !== 'now') return null
  return 'Unreachable objects that no reflog references are deleted immediately and cannot be recovered. '
    + 'That includes dropped stashes and the objects "Recover lost objects" lists.\n\n'
    + 'If another program uses this repository while gc runs, objects it is writing can be lost.'
}

/** Notification after a cancelled gc (ruling R12): nothing is deleted automatically. */
export const gcCancelledText = "Compress database was stopped. Temporary pack files are removed by the next gc. If a git command now reports that a '.lock' file exists, make sure no git program is running and delete that file."

/** True for the error text of a cancelled operation (the backend's ErrCancelled). */
export const isCancelledMessage = (msg: string): boolean => msg.includes('operation cancelled')

/** "git " plus the arguments, cut to max characters with an ellipsis. */
export function processLabel(p: Pick<GitProcess, 'args'>, max = 120): string {
  const s = 'git ' + p.args.join(' ')
  return s.length <= max ? s : s.slice(0, Math.max(0, max - 1)) + '…'
}

export const countsSummary = (c: ObjectCounts): string =>
  `${c.loose} loose (${formatBytes(c.looseSize)}), ${c.packs} packs (${formatBytes(c.packSize)})`

/** The backend's ErrGitBusy text: deleting index.lock was refused because the app's own git command still runs. */
export const isGitBusyMessage = (msg: string): boolean => msg.includes('a git command started by the app is still running')

/** The kill confirmation plus the (redacted) commands that will be stopped, at most `max` of them. */
export function killConfirmFor(procs: Pick<GitProcess, 'args'>[], max = 10): string {
  if (procs.length === 0) return killConfirmText
  const lines = procs.slice(0, max).map(p => processLabel(p))
  if (procs.length > max) lines.push(`… and ${procs.length - max} more`)
  return `${killConfirmText}\n\nWill be stopped:\n${lines.join('\n')}`
}

export const killConfirmText = 'Every git command the app started in this window will be stopped. '
  + 'Interrupted commands may leave index.lock or refs/*.lock files behind. Git commands started by other programs are not touched.'

export const indexLockWarning = 'If another program (an IDE, a terminal) is running git in this repository, wait for it instead: deleting its lock can corrupt the index.'

export type ReflogKind = 'commit' | 'checkout' | 'reset' | 'merge' | 'rebase' | 'pull' | 'cherry-pick' | 'branch' | 'other'
const REFLOG_KINDS: readonly ReflogKind[] = ['commit', 'checkout', 'reset', 'merge', 'rebase', 'pull', 'cherry-pick', 'branch']

/** Kind of a reflog entry: the word before the first ':' or ' (' ("rebase -i (start)" is a rebase). */
export function reflogKind(action: string): ReflogKind {
  const word = action.split(':')[0].split(' ')[0]
  return REFLOG_KINDS.find(k => k === word) ?? 'other'
}

/** Commits and tags, or every dangling object with showAll. The order is kept. */
export const lostObjectsView = (list: LostObject[], showAll: boolean): LostObject[] =>
  showAll ? list : list.filter(o => o.type === 'commit' || o.type === 'tag')

/** Default branch or tag name for a recovered object. */
export const recoverName = (o: Pick<LostObject, 'hash'>): string => 'recovered-' + o.hash.slice(0, 7)

/** Entries to fetch when a reflog is reloaded: the pages already loaded, at least one page, at most the backend cap. */
export const reflogReloadLimit = (loaded: number, page: number, cap = 1000): number => Math.min(cap, Math.max(page, loaded))

/** Identity of a reflog entry that survives a reload ("HEAD@{n}" shifts when an entry is prepended). */
export const reflogKey = (e: Pick<ReflogEntry, 'hash' | 'time' | 'subject' | 'action'>): string => `${e.hash}\0${e.time}\0${e.action}\0${e.subject}`

/** A page is fetched with one extra entry: `more` is true only when that extra one came back. */
export function reflogPage<T>(fetched: T[], limit: number): { entries: T[]; more: boolean } {
  return { entries: fetched.slice(0, limit), more: fetched.length > limit }
}
