import { useEffect, useRef } from 'react'
import type { CliFollowUp } from './cliPlan'
import { createFollowUpStore } from './cliFollowUpStore'

/** A follow-up nobody ran within this time is dropped (the repository never finished loading). */
const FOLLOW_UP_TTL_MS = 10_000
const store = createFollowUpStore(FOLLOW_UP_TTL_MS)

/** Resolves when the follow-up was run, dropped or expired. */
export const setCliFollowUp = (root: string, f: CliFollowUp): Promise<void> => store.set(root, f)
/** Drops a follow-up whose repository did not open. */
export const clearCliFollowUp = (root: string): void => store.clear(root)
export const clearAllCliFollowUps = (): void => store.clearAll()

/**
 * Runs the follow-up waiting for `root`, once. Main is not remounted when the root changes, so this reacts to `root`
 * and to a follow-up arriving for a repository that is already open. `ready` must be true only when the repository's
 * own status has loaded: the follow-up reads command availability (merge, rebase) that depends on it.
 */
export function useCliFollowUp(root: string, ready: boolean, run: (f: CliFollowUp) => void): void {
  const runRef = useRef(run)
  runRef.current = run
  useEffect(() => {
    if (!ready) return
    const take = () => {
      const f = store.take(root)
      if (f) runRef.current(f)
    }
    take()
    return store.subscribe(take)
  }, [root, ready])
}
