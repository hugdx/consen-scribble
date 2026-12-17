import type { OpResult } from '../../api/types'

export interface OpOutcome { kind: 'ok' | 'stopped' | 'conflicts' | 'failed'; text: string }

/**
 * Classifies the result of a merge / rebase / cherry-pick / revert step.
 * "stopped" is an operation paused on purpose (edit, break, failed exec): not an error.
 */
export function opOutcome(res: OpResult, what: string): OpOutcome {
  const n = res.conflicts?.length ?? 0
  if (res.success && !res.inProgress) {
    if (n === 0) return { kind: 'ok', text: `${what} completed` }
    // Finished, but re-applying autostashed changes conflicted (the stash is kept).
    return { kind: 'conflicts', text: `${what} completed, but re-applying your local changes conflicted: resolve the files; your changes are also kept in the stash` }
  }
  if (n > 0) return { kind: 'conflicts', text: `${what} stopped with conflicts in ${n} file(s)` }
  if (res.inProgress) {
    const base = `${what} stopped; continue or abort from the banner`
    return { kind: 'stopped', text: !res.success && res.output ? `${base}\n${res.output}` : base }
  }
  return { kind: 'failed', text: `${what} failed:\n${res.output}` }
}

/** Merge outcome; --no-commit / --squash leave the merge uncommitted (MERGE_HEAD may remain), which is not "stopped". */
export function mergeOutcome(res: OpResult, branch: string, uncommitted: boolean): OpOutcome {
  if (res.success && uncommitted) return { kind: 'ok', text: `Merged ${branch} (not committed yet: commit in the Commit tab)` }
  return opOutcome(res, `Merge ${branch}`)
}

/**
 * What a progress dialog does after its operation returned: close itself shortly after success,
 * close at once when conflicts open the resolver (ConflictsHost takes over), or stay for a stop or failure.
 */
export function progressAfter(kind: OpOutcome['kind'] | void): 'autoClose' | 'close' | 'stay' {
  if (kind === undefined || kind === 'ok') return 'autoClose'
  return kind === 'conflicts' ? 'close' : 'stay'
}
