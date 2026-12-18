import { useSyncExternalStore } from 'react'

/**
 * Which conflict UI is open (rendered by <ConflictsHost/>):
 *  - 'ask': Git Extensions' "There are unresolved merge conflicts, solve conflicts now?"
 *  - 'resolve': the Resolve merge conflicts dialog.
 */
export type ConflictsUi = 'ask' | 'resolve' | null

let state: ConflictsUi = null
const listeners = new Set<() => void>()
function set(v: ConflictsUi) { state = v; listeners.forEach(l => l()) }

/** After an operation stopped with conflicts: ask, then open the resolve dialog. */
export const askResolveConflicts = () => set('ask')
/** Open the Resolve merge conflicts dialog directly. */
export const openResolveConflicts = () => set('resolve')
export const closeConflictsUi = () => set(null)

export function useConflictsUi(): ConflictsUi {
  return useSyncExternalStore(l => { listeners.add(l); return () => { listeners.delete(l) } }, () => state)
}
