/** Defers a refresh while something (an open dialog) holds the gate; at most one flush is remembered. */
export interface RefreshGate {
  /** Returns an idempotent release; the last release flushes once when a request is pending. */
  hold(): () => void
  /** Flush now when nothing holds the gate, else remember one pending flush. */
  request(): void
  readonly pending: boolean
}

export function createRefreshGate(flush: () => void): RefreshGate {
  let holds = 0
  let pending = false
  const run = () => { pending = false; flush() }
  return {
    hold() {
      holds++
      let released = false
      return () => {
        if (released) return
        released = true
        holds--
        if (holds === 0 && pending) run()
      }
    },
    request() {
      if (holds === 0) run()
      else pending = true
    },
    get pending() { return pending },
  }
}
