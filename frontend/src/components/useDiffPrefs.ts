import { useSyncExternalStore } from 'react'
import { DEFAULT_DIFF_PREFS, type DiffPrefs } from './diffOptions'

// Diff preferences shared by every diff view and persisted (same pattern as useDiffWrap).
const KEY = 'diff.prefs'
const listeners = new Set<() => void>()

function load(): DiffPrefs {
  try {
    const raw = localStorage.getItem(KEY)
    if (raw) return { ...DEFAULT_DIFF_PREFS, ...JSON.parse(raw) }
  } catch { /* corrupt value: use defaults */ }
  return DEFAULT_DIFF_PREFS
}
let prefs = load()

function setPrefs(patch: Partial<DiffPrefs>) {
  prefs = { ...prefs, ...patch }
  localStorage.setItem(KEY, JSON.stringify(prefs))
  listeners.forEach(l => l())
}

export function useDiffPrefs(): [DiffPrefs, (patch: Partial<DiffPrefs>) => void] {
  const p = useSyncExternalStore(l => { listeners.add(l); return () => { listeners.delete(l) } }, () => prefs)
  return [p, setPrefs]
}
