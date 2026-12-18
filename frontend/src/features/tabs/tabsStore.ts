import { useSyncExternalStore } from 'react'
import { restoreTabs, serializeTabs, type TabsState } from './tabsModel'

const STORAGE_KEY = 'tabs.session'

/** A fresh tab id: 16 hex characters from `crypto.getRandomValues` (randomUUID is missing outside secure contexts, e.g. WebKitGTK). */
export function newTabId(): string {
  const bytes = new Uint8Array(8)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('')
}

let state: TabsState | null = null
const listeners = new Set<() => void>()
const closedListeners = new Set<(tabId: string) => void>()

function readSaved(): string | null {
  try { return localStorage.getItem(STORAGE_KEY) } catch { return null /* storage unavailable: start empty */ }
}

export function getTabs(): TabsState {
  if (!state) state = restoreTabs(readSaved(), newTabId)
  return state
}

/** Replaces the tab state, saves it as UI layout and wakes subscribers. A no-op update changes nothing. */
export function updateTabs(fn: (s: TabsState) => TabsState): void {
  const prev = getTabs()
  const next = fn(prev)
  if (next === prev) return
  state = next
  try { localStorage.setItem(STORAGE_KEY, serializeTabs(next)) } catch { /* storage unavailable: the session just is not saved */ }
  listeners.forEach(l => l())
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

export function useTabs(): TabsState {
  return useSyncExternalStore(subscribe, getTabs)
}

/** Called when a tab is closed, emptied, or its repository was replaced (the console session of that tab ends). */
export function onTabClosed(fn: (tabId: string) => void): () => void {
  closedListeners.add(fn)
  return () => { closedListeners.delete(fn) }
}

export function fireTabClosed(tabId: string): void {
  closedListeners.forEach(l => l(tabId))
}

let leaveGuard: (tabId: string) => Promise<boolean> = async () => true

/** Registered by the console: asked before a tab's repository is closed, emptied or replaced; false cancels the action. */
export function setTabLeaveGuard(fn: (tabId: string) => Promise<boolean>): void {
  leaveGuard = fn
}

export function askTabLeave(tabId: string): Promise<boolean> {
  return leaveGuard(tabId)
}
