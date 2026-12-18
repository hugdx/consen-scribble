import { useEffect, useRef } from 'react'

// "Show in history" requests from outside the History tab (e.g. the bisect banner).
// The hash stays pending until a History view consumes it, so a request made while
// the Commit tab is active is not lost (the App switches tab, the view reads it on mount).
export interface JumpRequest { hash: string; quiet: boolean }
let pending: JumpRequest | null = null
const jumpListeners = new Set<(r: JumpRequest) => void>()
const requestListeners = new Set<() => void>()

/** `quiet`: a restore (not the user's request): a commit that is no longer shown is skipped without an error. */
export function requestHistoryJump(hash: string, quiet = false): void {
  if (!hash) return
  pending = { hash, quiet }
  requestListeners.forEach(l => l())
  // A mounted History view takes it right away.
  const l = [...jumpListeners][0]
  if (l && pending) { const r = pending; pending = null; l(r) }
}

/** App: called for every request, to switch to the History tab. */
export function useHistoryJumpRequests(fn: () => void): void {
  const ref = useRef(fn)
  ref.current = fn
  useEffect(() => {
    const l = () => ref.current()
    requestListeners.add(l)
    return () => { requestListeners.delete(l) }
  }, [])
}

/** History view: receives requested hashes, including one that was pending before it mounted. */
export function useHistoryJump(fn: (r: JumpRequest) => void): void {
  const ref = useRef(fn)
  ref.current = fn
  useEffect(() => {
    const l = (r: JumpRequest) => ref.current(r)
    jumpListeners.add(l)
    if (pending) { const r = pending; pending = null; l(r) }
    return () => { jumpListeners.delete(l) }
  }, [])
}
