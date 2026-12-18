import type { CliFollowUp } from './cliPlan'

export interface FollowUpStore {
  /**
   * Keeps a follow-up for `root`. The promise resolves once it was taken, cleared, replaced or expired, so the caller
   * knows the dialog it opens is already there before it handles the next request.
   */
  set(root: string, f: CliFollowUp): Promise<void>
  take(root: string): CliFollowUp | undefined
  clear(root: string): void
  clearAll(): void
  subscribe(l: () => void): () => void
}

/** Pure store of pending follow-ups, one per repository root; an entry that nobody takes expires after `ttlMs`. */
export function createFollowUpStore(ttlMs: number): FollowUpStore {
  interface Entry { f: CliFollowUp; done: () => void; timer: ReturnType<typeof setTimeout> }
  const entries = new Map<string, Entry>()
  const listeners = new Set<() => void>()
  const drop = (root: string): Entry | undefined => {
    const e = entries.get(root)
    if (!e) return undefined
    entries.delete(root)
    clearTimeout(e.timer)
    e.done()
    return e
  }
  return {
    set(root, f) {
      drop(root)
      return new Promise<void>(done => {
        entries.set(root, { f, done, timer: setTimeout(() => drop(root), ttlMs) })
        listeners.forEach(l => l())
      })
    },
    take: root => drop(root)?.f,
    clear: root => { drop(root) },
    clearAll: () => { [...entries.keys()].forEach(drop) },
    subscribe(l) {
      listeners.add(l)
      return () => { listeners.delete(l) }
    },
  }
}
