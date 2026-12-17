import { useSyncExternalStore } from 'react'
import { api, errorMessage } from '../api'
import {
  DEFAULT_SETTINGS, effectiveSettings, legacySettings, normalizeRepoValues, normalizeSettings,
  pendingRepoWrite, splitPatch, type PendingRepoWrite, type Settings,
} from './settingsModel'

export { BG_FETCH_MINUTES, DEFAULT_SETTINGS, REPO_KEYS, viewPrefs } from './settingsModel'
export type { Settings, ThemeMode } from './settingsModel'

const LEGACY_KEY = 'settings.v1'
const WRITE_DELAY_MS = 300

/** Everything the store knows; replaced (never mutated) on every change. */
interface Snapshot {
  global: Settings
  repo: Partial<Settings>
  /** Repository the `repo` layer belongs to ('' = none). */
  root: string
  /** The global layer cannot be saved this session (newer file version, or the load failed). */
  readOnly: boolean
  path: string
  repoPath: string
  effective: Settings
}

let snap: Snapshot = build(DEFAULT_SETTINGS, {}, '', false, '', '')
const listeners = new Set<() => void>()
let loadWarning = ''
let errorSink: (msg: string) => void = () => {}

function build(global: Settings, repo: Partial<Settings>, root: string, readOnly: boolean, path: string, repoPath: string): Snapshot {
  return { global, repo, root, readOnly, path, repoPath, effective: effectiveSettings(global, repo) }
}

function publish(next: Snapshot) {
  snap = next
  applyCss(snap.effective)
  listeners.forEach(l => l())
}

function applyCss(s: Settings) {
  document.documentElement.style.setProperty('--code-tab-size', String(s.tabSize))
}

applyCss(snap.effective)

// ---- writers ----

let globalTimer: ReturnType<typeof setTimeout> | null = null
let pendingRepo: PendingRepoWrite | null = null
let repoTimer: ReturnType<typeof setTimeout> | null = null
let chain: Promise<void> = Promise.resolve()
let failing = false

/** Reports a failed write once per failure streak; the next success re-arms it. */
function reportFailure(e: unknown) {
  if (failing) return
  failing = true
  errorSink(`Settings could not be saved: ${errorMessage(e)}`)
}

function enqueue(job: () => Promise<void>): Promise<void> {
  chain = chain.then(async () => {
    try { await job(); failing = false } catch (e) { reportFailure(e) }
  })
  return chain
}

function writeGlobalNow(): Promise<void> {
  globalTimer = null
  if (snap.readOnly) return chain
  const values = snap.global as unknown as Record<string, unknown>
  return enqueue(() => api.saveSettings({ ...values }))
}

function writeRepoNow(): Promise<void> {
  repoTimer = null
  const p = pendingRepo
  pendingRepo = null
  if (!p) return chain
  return enqueue(() => api.saveRepoSettings(p.root, { ...p.values } as Record<string, unknown>))
}

function scheduleGlobal() {
  if (snap.readOnly) return
  if (globalTimer) clearTimeout(globalTimer)
  globalTimer = setTimeout(() => { void writeGlobalNow() }, WRITE_DELAY_MS)
}

/** Schedules a repository write; a write still pending for another repository goes out first. */
function queueRepoWrite(p: PendingRepoWrite) {
  if (pendingRepo && pendingRepo.root !== p.root) { if (repoTimer) clearTimeout(repoTimer); void writeRepoNow() }
  pendingRepo = p
  if (repoTimer) clearTimeout(repoTimer)
  repoTimer = setTimeout(() => { void writeRepoNow() }, WRITE_DELAY_MS)
}

/** Writes anything still waiting for its debounce (also on window close, best effort). */
export async function flushSettings(): Promise<void> {
  if (globalTimer) { clearTimeout(globalTimer); void writeGlobalNow() }
  if (repoTimer) { clearTimeout(repoTimer); void writeRepoNow() }
  await chain
}

window.addEventListener('beforeunload', () => { void flushSettings() })

// ---- startup ----

/**
 * Loads the settings file once, before the first render. A missing file imports the old localStorage
 * copy (and removes it after a successful save). If the load fails, nothing is saved for the rest of
 * the session so the unread file is never overwritten.
 */
export async function initSettings(): Promise<void> {
  let legacy: Partial<Settings> | null = null
  try { legacy = legacySettings(localStorage.getItem(LEGACY_KEY)) } catch { /* storage unavailable */ }
  try {
    const res = await api.loadSettings()
    let global = normalizeSettings(res.values)
    if (res.warning) loadWarning = res.warning
    if (!res.exists && !res.readOnly && legacy) {
      global = { ...global, ...legacy }
      try {
        await api.saveSettings({ ...global } as unknown as Record<string, unknown>)
        try { localStorage.removeItem(LEGACY_KEY) } catch { /* storage unavailable */ }
      } catch (e) {
        loadWarning = `Settings could not be saved: ${errorMessage(e)}`
      }
    }
    publish(build(global, {}, '', res.readOnly, res.path, ''))
  } catch (e) {
    loadWarning = `Settings could not be loaded (${errorMessage(e)}); changes are not saved until the app restarts.`
    publish(build({ ...DEFAULT_SETTINGS, ...(legacy ?? {}) }, {}, '', true, '', ''))
  }
}

/** The load warning, once; '' afterwards. */
export function takeSettingsLoadWarning(): string {
  const w = loadWarning
  loadWarning = ''
  return w
}

export function setSettingsErrorSink(fn: (msg: string) => void) { errorSink = fn }

// ---- reads ----

export function getSettings(): Settings { return snap.effective }

const subscribe = (l: () => void) => { listeners.add(l); return () => { listeners.delete(l) } }

/** The effective settings (global with the open repository's overrides). */
export function useSettings(): Settings {
  return useSyncExternalStore(subscribe, () => snap.effective)
}

/** Both layers, for the Settings dialog. */
export function useSettingsLayers(): { global: Settings; repo: Partial<Settings>; root: string; readOnly: boolean; path: string; repoPath: string } {
  return useSyncExternalStore(subscribe, () => snap)
}

// ---- writes ----

export function setGlobalSettings(patch: Partial<Settings>) {
  if (Object.keys(patch).length === 0) return
  publish(build({ ...snap.global, ...patch }, snap.repo, snap.root, snap.readOnly, snap.path, snap.repoPath))
  scheduleGlobal()
}

/** Only REPO_KEYS are stored; ignored when no repository layer is loaded. */
export function setRepoSettings(patch: Partial<Settings>) {
  if (!snap.root) return
  if (Object.keys(normalizeRepoValues(patch)).length === 0) return
  const p = pendingRepoWrite(snap.root, snap.repo, patch)
  publish(build(snap.global, p.values, snap.root, snap.readOnly, snap.path, snap.repoPath))
  queueRepoWrite(p)
}

export function clearRepoSettings(keys: readonly (keyof Settings)[]) {
  if (!snap.root) return
  const repo: Partial<Settings> = { ...snap.repo }
  let changed = false
  for (const k of keys) if (k in repo) { delete repo[k]; changed = true }
  if (!changed) return
  publish(build(snap.global, repo, snap.root, snap.readOnly, snap.path, snap.repoPath))
  queueRepoWrite({ root: snap.root, values: repo })
}

/** Each key goes to the layer that currently supplies it. */
export function setSettings(patch: Partial<Settings>) {
  const parts = splitPatch(patch, snap.repo)
  setGlobalSettings(parts.global)
  setRepoSettings(parts.repo)
}

/** Installs the open repository's overrides (empty root = no repository). Never writes. */
export function setRepoLayer(root: string, values: Partial<Settings>, path: string) {
  publish(build(snap.global, normalizeRepoValues(values), root, snap.readOnly, snap.path, path))
}

