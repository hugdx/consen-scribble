export type MainView = 'history' | 'commit' | 'console'
export interface RepoTab { id: string; root: string; view: MainView; selected: string }
export interface TabsState { tabs: RepoTab[]; active: string }
export type OpenMode = 'current' | 'new'

export const MAX_TABS = 20

const VIEWS: readonly MainView[] = ['history', 'commit', 'console']

function blankTab(id: string): RepoTab { return { id, root: '', view: 'history', selected: '' } }

export function emptyTabs(newId: () => string): TabsState {
  const t = blankTab(newId())
  return { tabs: [t], active: t.id }
}

export function activeTab(s: TabsState): RepoTab {
  return s.tabs.find(t => t.id === s.active) ?? s.tabs[0]
}

function mapTab(s: TabsState, id: string, fn: (t: RepoTab) => RepoTab): TabsState {
  if (!s.tabs.some(t => t.id === id)) return s
  return { ...s, tabs: s.tabs.map(t => t.id === id ? fn(t) : t) }
}

export interface OpenResult {
  state: TabsState
  refused: boolean
  /** Id of the tab whose non-empty repository was replaced by a different one, else null. */
  replaced: string | null
}

export function openRoot(s: TabsState, root: string, mode: OpenMode, newId: () => string): OpenResult {
  const existing = s.tabs.find(t => t.root === root)
  if (existing) return { state: activate(s, existing.id), refused: false, replaced: null }
  const cur = activeTab(s)
  // An empty active tab is filled in both modes, so opening from a fresh window leaves no stray empty tab.
  if (mode === 'current' || cur.root === '') {
    const replaced = cur.root !== '' ? cur.id : null
    return {
      state: mapTab(s, cur.id, t => ({ ...t, root, view: 'history', selected: '' })),
      refused: false,
      replaced,
    }
  }
  if (s.tabs.length >= MAX_TABS) return { state: s, refused: true, replaced: null }
  const t: RepoTab = { ...blankTab(newId()), root }
  return { state: { tabs: [...s.tabs, t], active: t.id }, refused: false, replaced: null }
}

export function newTab(s: TabsState, newId: () => string): { state: TabsState; refused: boolean } {
  if (s.tabs.length >= MAX_TABS) return { state: s, refused: true }
  const t = blankTab(newId())
  return { state: { tabs: [...s.tabs, t], active: t.id }, refused: false }
}

export function closeTab(s: TabsState, id: string, newId: () => string): TabsState {
  const i = s.tabs.findIndex(t => t.id === id)
  if (i < 0) return s
  if (s.tabs.length === 1) return emptyTabs(newId)
  const tabs = s.tabs.filter(t => t.id !== id)
  if (s.active !== id) return { ...s, tabs }
  return { tabs, active: tabs[Math.min(i, tabs.length - 1)].id }
}

export function clearTab(s: TabsState, id: string): TabsState {
  return mapTab(s, id, t => blankTab(t.id))
}

export function activate(s: TabsState, id: string): TabsState {
  if (s.active === id || !s.tabs.some(t => t.id === id)) return s
  return { ...s, active: id }
}

export function cycle(s: TabsState, dir: 1 | -1): TabsState {
  const n = s.tabs.length
  if (n < 2) return s
  const i = Math.max(0, s.tabs.findIndex(t => t.id === s.active))
  return { ...s, active: s.tabs[(i + dir + n) % n].id }
}

export function setView(s: TabsState, id: string, view: MainView): TabsState {
  const t = s.tabs.find(x => x.id === id)
  if (!t || t.view === view) return s
  return mapTab(s, id, x => ({ ...x, view }))
}

export function setSelected(s: TabsState, id: string, hash: string): TabsState {
  const t = s.tabs.find(x => x.id === id)
  if (!t || t.selected === hash) return s
  return mapTab(s, id, x => ({ ...x, selected: hash }))
}

/** Forgets a tab's selected commit, but only while it is still `hash` (a newer selection made meanwhile stays). */
export function clearSelectedIf(s: TabsState, id: string, hash: string): TabsState {
  const t = s.tabs.find(x => x.id === id)
  if (!t || t.selected !== hash) return s
  return mapTab(s, id, x => ({ ...x, selected: '' }))
}

export function serializeTabs(s: TabsState): string {
  const active = Math.max(0, s.tabs.findIndex(t => t.id === s.active))
  return JSON.stringify({ tabs: s.tabs.map(t => ({ root: t.root, view: t.view })), active })
}

/** Reads a saved session. Anything unusable gives one empty tab; the console view comes back as history (sessions do not survive a restart). */
export function restoreTabs(saved: string | null, newId: () => string): TabsState {
  let data: unknown
  try { data = saved ? JSON.parse(saved) : null } catch { return emptyTabs(newId) }
  const raw = (data as { tabs?: unknown } | null)?.tabs
  if (!Array.isArray(raw)) return emptyTabs(newId)
  const wanted = Number((data as { active?: unknown }).active)
  const tabs: RepoTab[] = []
  let active = ''
  let lastKept = ''
  let index = 0 // position among the entries that were usable
  for (const e of raw as unknown[]) {
    if (!e || typeof e !== 'object') continue
    const { root, view } = e as { root?: unknown; view?: unknown }
    if (typeof root !== 'string') continue
    const here = index++
    // Empty tabs beyond the first carry nothing worth restoring.
    if (root === '' && tabs.length > 0) continue
    if (root !== '' && tabs.some(x => x.root === root)) continue // the same repository twice
    if (tabs.length >= MAX_TABS) break
    const v = (VIEWS as readonly unknown[]).includes(view) && view !== 'console' ? view as MainView : 'history'
    const t: RepoTab = { id: newId(), root, view: v, selected: '' }
    tabs.push(t)
    lastKept = t.id
    if (here === wanted) active = t.id
  }
  if (tabs.length === 0) return emptyTabs(newId)
  // A dropped active tab falls back to the closest kept tab before it; out of range, the first.
  if (!active && Number.isInteger(wanted) && wanted >= 0 && wanted < index) {
    active = lastKept
  }
  return { tabs, active: active || tabs[0].id }
}

function nameParts(root: string): { name: string; parent: string } {
  const parts = root.split(/[\\/]+/).filter(Boolean)
  return { name: parts[parts.length - 1] ?? root, parent: parts[parts.length - 2] ?? '' }
}

/** Tab text: the folder name, `<name> — <parent>` when names repeat, '' for an empty tab. */
export function tabLabels(tabs: RepoTab[]): Map<string, string> {
  const counts = new Map<string, number>()
  const parts = new Map<string, { name: string; parent: string }>()
  for (const t of tabs) {
    if (!t.root) continue
    const p = nameParts(t.root)
    parts.set(t.id, p)
    counts.set(p.name, (counts.get(p.name) ?? 0) + 1)
  }
  const out = new Map<string, string>()
  for (const t of tabs) {
    const p = parts.get(t.id)
    if (!p) { out.set(t.id, ''); continue }
    out.set(t.id, (counts.get(p.name) ?? 0) > 1 && p.parent ? `${p.name} — ${p.parent}` : p.name)
  }
  return out
}

/**
 * The commit to bring back when a tab is activated, or null. Only when the provider root is the tab's own
 * (HistoryView would otherwise jump within the previous repository's rows) and the tab shows History:
 * an explicit jump made while another view was open must not be overridden by the saved selection.
 */
export function restoreTarget(tab: RepoTab | undefined, tabId: string, root: string): string | null {
  if (!tab || tab.id !== tabId || tab.root !== root || tab.view !== 'history' || !tab.selected) return null
  return tab.selected
}
