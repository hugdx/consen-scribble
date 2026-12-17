/** One mutating git command at a time: pure, so the rule is testable without React. */
export interface BusyGate {
  /** A release function when the gate was free, null when something else holds it. */
  tryEnter(): (() => void) | null
  readonly busy: boolean
  /** Called after every busy change (not on a refused enter). Returns the unsubscribe. */
  subscribe(fn: () => void): () => void
}

export function createBusyGate(): BusyGate {
  let holder: object | null = null
  const listeners = new Set<() => void>()
  const emit = () => { for (const l of [...listeners]) l() }
  return {
    tryEnter() {
      if (holder) return null
      const me = {}
      holder = me
      emit()
      // Idempotent, and a stale release never frees a later holder.
      return () => {
        if (holder !== me) return
        holder = null
        emit()
      }
    },
    get busy() { return holder !== null },
    subscribe(fn) {
      listeners.add(fn)
      return () => { listeners.delete(fn) }
    },
  }
}
