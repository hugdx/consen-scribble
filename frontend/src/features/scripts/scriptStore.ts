import { useSyncExternalStore } from 'react'
import { api, errorMessage } from '../../api'
import type { Script } from '../../api/types'

const NONE: Script[] = []
let scripts: Script[] = NONE
const listeners = new Set<() => void>()
const emit = () => listeners.forEach(l => l())
const subscribe = (cb: () => void) => { listeners.add(cb); return () => { listeners.delete(cb) } }

/** Reads the saved scripts (app start, after a save, after Settings closes). Returns the error text, or ''. */
export async function reloadScripts(): Promise<string> {
  try {
    scripts = await api.getScripts()
    emit()
    return ''
  } catch (e) {
    scripts = NONE
    emit()
    return errorMessage(e)
  }
}

/** The saved scripts; empty until the first load and when the settings file is damaged. */
export function useScripts(): Script[] { return useSyncExternalStore(subscribe, () => scripts) }

export interface ScriptRunRequest { script: Script; hashes: string[]; key: number }

let allowed: () => boolean = () => true
/** ScriptRunHost installs the check that refuses a run (and tells the user why) while a git command holds the busy gate. */
export function setScriptRunGate(fn: () => boolean): void { allowed = fn }

let pending: ScriptRunRequest | null = null
let nextKey = 1

/** Asks ScriptRunHost to run a script (confirm, input, then progress or background). Ignored while another run is being set up. */
export function requestScriptRun(script: Script, hashes: string[]): void {
  if (pending || !allowed()) return
  pending = { script, hashes, key: nextKey++ }
  emit()
}

/** Called by ScriptRunHost when request `key` is done or cancelled; another request is left alone. */
export function clearScriptRun(key: number): void {
  if (!pending || pending.key !== key) return
  pending = null
  emit()
}

export function usePendingScriptRun(): ScriptRunRequest | null { return useSyncExternalStore(subscribe, () => pending) }
