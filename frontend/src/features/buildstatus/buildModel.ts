import type { Build, BuildServerConfig, BuildServerInfo, BuildState, BuildStatus, BuildStatusPage } from '../../api/types'
import type { Scoped } from '../submodules/submoduleText'

export const STATE_LABEL: Record<BuildState, string> = {
  success: 'Succeeded', failure: 'Failed', running: 'Running', pending: 'Pending',
  cancelled: 'Cancelled', skipped: 'Skipped', unknown: 'Unknown',
}

/** The Go side caches a list for 60 s, so asking more often only reads the cache. */
export const POLL_MS = 60000
/** Go rejects a page with more hashes than this. */
export const MAX_HASHES = 200

/** Milliseconds until the next poll, or null when no poll is due: only while a build runs and the window is visible. */
export function nextPollDelay(page: BuildStatusPage | null, visible: boolean): number | null {
  return page !== null && page.running && visible ? POLL_MS : null
}

/**
 * The hashes to ask for: the visible ones without duplicates, those not yet in `have` first (they are what the
 * user is waiting for), then the known ones again so that running builds update; capped at `cap`.
 */
export function hashesToQuery(hashes: string[], have: Record<string, unknown>, cap: number = MAX_HASHES): string[] {
  const seen = new Set<string>()
  const fresh: string[] = []
  const known: string[] = []
  for (const h of hashes) {
    if (seen.has(h)) continue
    seen.add(h)
    ;(Object.prototype.hasOwnProperty.call(have, h) ? known : fresh).push(h)
  }
  return [...fresh, ...known].slice(0, Math.max(0, cap))
}

/** Merges a page into the statuses of the same repository; statuses of another repository are replaced, never merged. */
export function applyPage(prev: Scoped<Record<string, BuildStatus>> | null, root: string, page: BuildStatusPage): Scoped<Record<string, BuildStatus>> {
  return { root, value: prev !== null && prev.root === root ? { ...prev.value, ...page.statuses } : { ...page.statuses } }
}

function spanText(totalSec: number): string {
  const s = Math.max(0, Math.floor(totalSec))
  if (s < 60) return `${s} s`
  const m = Math.floor(s / 60)
  if (m < 60) return s % 60 === 0 ? `${m} min` : `${m} min ${s % 60} s`
  const h = Math.floor(m / 60)
  return m % 60 === 0 ? `${h} h` : `${h} h ${m % 60} min`
}

/** How long a build took (finished), or has been running (since its start). Times are Unix seconds; '' when the start is unknown. */
export function durationText(build: Build, nowSec: number): string {
  if (build.started <= 0) return ''
  if (build.finished > 0) return spanText(build.finished - build.started)
  return build.state === 'running' ? spanText(nowSec - build.started) : ''
}

export type BuildField = 'remote' | 'url' | 'project' | 'job' | 'definitions'

/** The fields of the repository form that a build server type uses (Go ignores the others). */
export function fieldsFor(type: BuildServerConfig['type']): BuildField[] {
  switch (type) {
    case 'github-actions': return ['remote']
    case 'gitlab': return ['remote', 'url', 'project']
    case 'azure': return ['remote', 'url', 'project', 'definitions']
    case 'jenkins': return ['url', 'job']
    case 'none': return []
    default: return ['remote']
  }
}

/** The configuration as it is saved: trimmed, and without the fields its type does not use. */
export function normalizeConfig(cfg: BuildServerConfig): BuildServerConfig {
  const used = fieldsFor(cfg.type)
  const v = (f: BuildField) => (used.includes(f) ? cfg[f].trim() : '')
  return { type: cfg.type, remote: v('remote'), url: v('url'), project: v('project'), job: v('job'), definitions: v('definitions') }
}

const EMPTY_CONFIG: BuildServerConfig = { type: '', remote: '', url: '', project: '', job: '', definitions: '' }

/**
 * The draft to show when the saved configuration (or the repository) changed: the new saved copy, or null to keep
 * the draft because it holds unsaved edits and only the saved copy moved.
 */
export function adoptConfig(draft: BuildServerConfig, prevSaved: BuildServerConfig | null, nextSaved: BuildServerConfig | null, scopeChanged: boolean): BuildServerConfig | null {
  if (nextSaved === null) return { ...EMPTY_CONFIG }
  if (!scopeChanged && prevSaved !== null && JSON.stringify(draft) !== JSON.stringify(prevSaved)) return null
  return { ...nextSaved }
}

/** True when build statuses may be requested: a repository is open, the global switch is on and the setting resolved to a server. */
export function shouldQuery(root: string, globalOn: boolean, info: BuildServerInfo | null): boolean {
  return root !== '' && globalOn && info !== null && info.enabled
}

/** Tooltip of a Build cell. */
export function statusTitle(bs: BuildStatus | undefined): string {
  return bs ? `${STATE_LABEL[bs.state] ?? STATE_LABEL.unknown}${bs.summary ? `: ${bs.summary}` : ''}` : ''
}

/** Milliseconds to wait before the next poll given when the last request was made, or null when no poll is due. */
export function pollWait(page: BuildStatusPage | null, visible: boolean, lastAttemptMs: number, nowMs: number): number | null {
  const delay = nextPollDelay(page, visible)
  return delay === null ? null : Math.max(0, delay - (nowMs - lastAttemptMs))
}
