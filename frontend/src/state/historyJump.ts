import { useEffect, useRef } from 'react'

// "Show in history" requests from outside the History tab (e.g. the bisect banner).
// The hash stays pending until a History view consumes it, so a request made while
// the Commit tab is active is not lost (the App switches tab, the view reads it on mount).
let pending: string | null = null
const jumpListeners = new Set<(hash: string) => void>()
const requestListeners = new Set<() => void>()

export function requestHistoryJump(hash: string): void {
  if (!hash) return
  pending = hash
  requestListeners.forEach(l => l())
  // A mounted History view takes it right away.
  const l = [...jumpListeners][0]
  if (l && pending) { const h = pending; pending = null; l(h) }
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
export function useHistoryJump(fn: (hash: string) => void): void {
  const ref = useRef(fn)
  ref.current = fn
  useEffect(() => {
    const l = (h: string) => ref.current(h)
    jumpListeners.add(l)
    if (pending) { const h = pending; pending = null; l(h) }
    return () => { jumpListeners.delete(l) }
  }, [])
}
