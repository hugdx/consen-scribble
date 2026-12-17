/**
 * Pure logic of the Output history dialog: merging polled pages, naming, status, duration text and
 * filtering. Type-only imports: unit-tested on its own.
 */
import type { CommandEntry, CommandLogPage } from '../../api/types'

/** The backend ring size; the list never grows past it. */
export const LOG_CAP = 1000

/** Merges a Since page into the list: by id (a changed entry replaces the old one), sorted by id, the last `cap` kept. */
export function mergeLog(prev: CommandEntry[], page: CommandLogPage, cap: number = LOG_CAP): CommandEntry[] {
  const byId = new Map<number, CommandEntry>()
  for (const e of prev) byId.set(e.id, e)
  for (const e of page.entries) byId.set(e.id, e)
  const all = [...byId.values()].sort((a, b) => a.id - b.id)
  return all.length > cap ? all.slice(all.length - cap) : all
}

/** What the dialog has merged so far: the entries and the seq to ask Since with. */
export interface LogState { list: CommandEntry[]; seq: number }

/**
 * Applies a polled page. A page fetched before a Clear (older epoch) or older than the state's seq
 * (seq only grows, Clear included) is stale and dropped. An empty page keeps the list (same array,
 * and the same state when seq did not move), so nothing re-renders.
 */
export function applyPage(state: LogState, page: CommandLogPage, pageEpoch: number, epoch: number, cap: number = LOG_CAP): LogState {
  if (pageEpoch !== epoch || page.seq < state.seq) return state
  if (page.entries.length === 0) return page.seq === state.seq ? state : { list: state.list, seq: page.seq }
  return { list: mergeLog(state.list, page, cap), seq: page.seq }
}

/** The command as one line: `git <args>` for git, the display text for a script. */
export function entryCommand(e: CommandEntry): string {
  if (e.kind === 'script') return e.args[0] ?? ''
  if (e.kind === 'http') return e.args.join(' ')
  return ['git', ...e.args].join(' ')
}

/**
 * - running: not finished yet;
 * - cancelled: the user (or a kill) stopped it;
 * - ok: exit 0;
 * - failed: it printed an error (non-zero exit with output), or it never ran / was killed (exit -1);
 * - exited: a non-zero exit without any output (git grep with no match exits 1): shown neutrally.
 */
export type EntryStatus = 'running' | 'ok' | 'failed' | 'cancelled' | 'exited'

export function entryStatus(e: CommandEntry): EntryStatus {
  if (e.duration < 0) return 'running'
  if (e.cancelled) return 'cancelled'
  // An HTTP entry's exit code is the response status (-1: no answer).
  if (e.kind === 'http') return e.exitCode >= 200 && e.exitCode <= 299 ? 'ok' : 'failed'
  if (e.exitCode === 0) return 'ok'
  if (e.exitCode === -1) return 'failed'
  return e.output.trim() === '' ? 'exited' : 'failed'
}

/** The status label of the badge; a neutral exit shows its code. */
export function statusLabel(e: CommandEntry): string {
  if (e.kind === 'http') {
    const st = entryStatus(e)
    if ((st === 'ok' || st === 'failed') && e.exitCode > 0) return `HTTP ${e.exitCode}`
  }
  switch (entryStatus(e)) {
    case 'running': return 'Running'
    case 'ok': return 'OK'
    case 'cancelled': return 'Cancelled'
    case 'exited': return `Exit ${e.exitCode}`
    default: return e.exitCode === -1 ? 'Failed' : `Failed (${e.exitCode})`
  }
}

/** -1 → '…' (still running); 950 → '950 ms'; 1500 → '1.5 s'; 65000 → '1 min 5 s'. */
export function durationText(ms: number): string {
  if (ms < 0) return '…'
  if (ms < 1000) return `${Math.round(ms)} ms`
  const tenths = Math.round(ms / 100) / 10
  if (tenths < 60) return `${tenths} s`
  const total = Math.round(ms / 1000)
  const min = Math.floor(total / 60), sec = total % 60
  return sec === 0 ? `${min} min` : `${min} min ${sec} s`
}

/** The last segment of a path (either separator); the whole text when there is none. */
export function folderName(dir: string): string {
  const trimmed = dir.replace(/[\\/]+$/, '')
  const i = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'))
  return i < 0 ? trimmed : trimmed.slice(i + 1)
}

/** `query` matches the command or the folder, case-insensitively; `failedOnly` keeps only failed entries. */
export function filterLog(list: CommandEntry[], query: string, failedOnly: boolean): CommandEntry[] {
  const q = query.trim().toLowerCase()
  return list.filter(e => {
    if (failedOnly && entryStatus(e) !== 'failed') return false
    return q === '' || entryCommand(e).toLowerCase().includes(q) || e.dir.toLowerCase().includes(q)
  })
}

/** Everything the details pane shows for an entry, as plain text (what "Copy" would not lose). */
export function entryDetails(e: CommandEntry): string {
  const lines = [
    `Command: ${entryCommand(e)}`,
    `Folder: ${e.dir}`,
    `Started: ${new Date(e.started).toLocaleString()}`,
    `Duration: ${durationText(e.duration)}`,
    `Status: ${statusLabel(e)}`,
  ]
  if (e.opId) lines.push(`Operation: ${e.opId}`)
  if (e.duration >= 0) lines.push(e.kind === 'http' ? `HTTP status: ${e.exitCode}` : `Exit code: ${e.exitCode}`)
  lines.push('', 'Output:', e.output === '' ? '(none)' : e.output)
  return lines.join('\n')
}
