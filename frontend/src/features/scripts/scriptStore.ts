import { useSyncExternalStore } from 'react'
import { api, errorMessage } from '../../api'
import type { Script } from '../../api/types'

const NONE: Script[] = []
let scripts: Script[] = NONE
let loadError = ''
const listeners = new Set<() => void>()
const emit = () => listeners.forEach(l => l())
const subscribe = (cb: () => void) => { listeners.add(cb); return () => { listeners.delete(cb) } }

/** Reads the saved scripts (app start, after a save, after Settings closes). Returns the error text, or ''. */
export async function reloadScripts(): Promise<string> {
  try {
    scripts = await api.getScripts()
    loadError = ''
  } catch (e) {
    scripts = NONE
    loadError = errorMessage(e)
  }
  emit()
  return loadError
}

/** The saved scripts; empty until the first load and when the settings file is damaged. */
export function useScripts(): Script[] { return useSyncExternalStore(subscribe, () => scripts) }

/** Why the scripts could not be read ('' when they could). */
export function useScriptsError(): string { return useSyncExternalStore(subscribe, () => loadError) }

export interface ScriptRunRequest { script: Script; hashes: string[]; key: number }

let pending: ScriptRunRequest | null = null
let nextKey = 1

/** Asks ScriptRunHost to run a script (confirm, input, then progress or background). Ignored while another run is being set up. */
export function requestScriptRun(script: Script, hashes: string[]): void {
  if (pending) return
  pending = { script, hashes, key: nextKey++ }
  emit()
}

/** Called by ScriptRunHost when the request is done or cancelled. */
export function clearScriptRun(): void {
  if (!pending) return
  pending = null
  emit()
}

export function usePendingScriptRun(): ScriptRunRequest | null { return useSyncExternalStore(subscribe, () => pending) }
