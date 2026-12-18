import type { UpdateResult } from '../../api/types'

type Mode = 'ask' | 'on' | 'off'

/** What one run of the app knows about updates; it outlives the banner component (opening a repository remounts it). */
export interface UpdateSessionState {
  /** null until the settings were read. */
  mode: Mode | null
  result: UpdateResult | null
  /** The result comes from "Check now" while still asking. */
  oneOff: boolean
  hidden: boolean
  error: string
}

export function sessionBanner(s: UpdateSessionState): 'ask' | 'available' | 'error' | null {
  if (s.hidden || s.mode === null) return null
  if (s.oneOff && s.mode === 'ask' && s.result?.available) return 'available'
  if (s.mode === 'ask') return 'ask'
  if (s.mode === 'on' && s.result && s.result.available && !s.result.skipped && !s.result.notChecked) return 'available'
  return s.error ? 'error' : null
}

export function createUpdateSession() {
  let state: UpdateSessionState = { mode: null, result: null, oneOff: false, hidden: false, error: '' }
  const subs = new Set<() => void>()
  const set = (p: Partial<UpdateSessionState>) => { state = { ...state, ...p }; subs.forEach(f => f()) }
  return {
    get: () => state,
    subscribe(f: () => void) { subs.add(f); return () => { subs.delete(f) } },
    load: (mode: Mode, result: UpdateResult | null) => set({ mode, result }),
    setMode: (mode: Mode) => set({ mode, oneOff: false, error: '' }),
    setResult: (result: UpdateResult, oneOff = false) => set({ result, oneOff, error: '' }),
    setError: (error: string) => set({ error }),
    hide: () => set({ hidden: true }),
    skip: () => set({ hidden: true, result: state.result && { ...state.result, skipped: true } }),
  }
}

export const updateSession = createUpdateSession()
