import { useEffect, useRef } from 'react'
import type { CliFollowUp } from './cliPlan'

// A follow-up waits per repository root until that repository's Main view runs it, once (like historyJump).
const pending = new Map<string, CliFollowUp>()
const listeners = new Set<() => void>()

export function setCliFollowUp(root: string, f: CliFollowUp): void {
  pending.set(root, f)
  listeners.forEach(l => l())
}

/** Drops a follow-up whose repository did not open. */
export function clearCliFollowUp(root: string): void {
  pending.delete(root)
}

/**
 * Runs the follow-up waiting for `root`, if any. Main is not remounted when the root changes, so this reacts to
 * `root` changing and also to a follow-up arriving for a repository that is already open.
 */
export function useCliFollowUp(root: string, run: (f: CliFollowUp) => void): void {
  const runRef = useRef(run)
  runRef.current = run
  useEffect(() => {
    const take = () => {
      const f = pending.get(root)
      if (!f) return
      pending.delete(root)
      runRef.current(f)
    }
    take()
    listeners.add(take)
    return () => { listeners.delete(take) }
  }, [root])
}
