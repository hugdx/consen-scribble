import { createSerialQueue } from './serialQueue'
import {
  activate, activeTab, clearTab, closeTab, newTab, openRoot, type OpenMode, type TabsState,
} from './tabsModel'

export interface TabOrchestratorDeps {
  api: { openRepository(path: string): Promise<string>; closeRepository(): Promise<void> }
  getTabs(): TabsState
  updateTabs(fn: (s: TabsState) => TabsState): void
  /** The provider's repository root changed ('' = none). */
  setRoot(root: string): void
  flush(): Promise<void>
  /** Asked before a tab's repository is closed, emptied or replaced; false cancels. */
  askTabLeave(tabId: string): Promise<boolean>
  fireTabClosed(tabId: string): void
  busy(): boolean
  notifyError(e: unknown): void
  notifyLimit(): void
  notifyBusy(): void
  newId(): string
}

interface Opened { root: string; failed: boolean }

/**
 * Every operation that can change which repository Go has open. They run one at a time on a serial queue.
 * Invariant (R2): when the queue is idle, the provider root === the active tab's root === the last root Go accepted.
 */
export function createTabOrchestrator(getDeps: () => TabOrchestratorDeps) {
  const queue = createSerialQueue()
  const step = (fn: (d: TabOrchestratorDeps) => Promise<void>) => queue(async () => {
    const d = getDeps()
    try { await fn(d) } catch (e) { d.notifyError(e) }
  })

  /** Opens a tab's repository in Go (closes it for an empty tab). A failed open reports the error and leaves Go closed. */
  async function openInGo(d: TabOrchestratorDeps, root: string): Promise<Opened> {
    if (!root) { await d.api.closeRepository(); return { root: '', failed: false } }
    try { return { root: await d.api.openRepository(root), failed: false } } catch (e) {
      d.notifyError(e)
      await d.api.closeRepository()
      return { root: '', failed: true }
    }
  }

  /** Makes `nextId` the active tab after Go accepted its repository (`opened`), optionally dropping `closeId`. */
  function settle(d: TabOrchestratorDeps, nextId: string, opened: Opened, closeId?: string) {
    d.updateTabs(cur => {
      let s = closeId ? closeTab(cur, closeId, d.newId) : cur
      s = activate(s, nextId)
      if (opened.failed) return clearTab(s, nextId)
      const tab = s.tabs.find(x => x.id === nextId)
      // The canonical root can differ from the saved path (symlink, moved folder).
      return tab && opened.root && opened.root !== tab.root ? openRoot(s, opened.root, 'current', d.newId).state : s
    })
    if (closeId) d.fireTabClosed(closeId)
    if (opened.failed) d.fireTabClosed(nextId)
    d.setRoot(opened.root)
  }

  function refuseWhileBusy(d: TabOrchestratorDeps): boolean {
    if (!d.busy()) return false
    d.notifyBusy()
    return true
  }

  /** Go moved somewhere the tabs do not show: put it back on the active tab, or empty that tab when it cannot be reopened. */
  async function resync(d: TabOrchestratorDeps) {
    const active = activeTab(d.getTabs())
    const back = await openInGo(d, active.root) // on failure it already reported the error and closed Go
    if (back.failed) {
      d.updateTabs(s => clearTab(s, active.id))
      d.fireTabClosed(active.id)
      d.setRoot('')
    }
  }

  return {
    startup: () => step(async d => {
      const tab = activeTab(d.getTabs())
      settle(d, tab.id, await openInGo(d, tab.root))
    }),

    openRepo: (path: string, mode: OpenMode = 'current') => step(async d => {
      await d.flush() // a pending write for the repository being left must land before the backend switches
      const before = d.getTabs()
      const cur = activeTab(before)
      // Anything but reopening the active root changes Go's root (a new tab, a replace, a switch to a held root),
      // so it is refused up front while a mutating command runs; Go never flips and flips back.
      // Reopening the active root while busy is allowed: it changes nothing.
      if (path !== cur.root && refuseWhileBusy(d)) return
      // The raw path plainly replaces the active tab: ask before Go moves, so nothing shows the new repository's data under the old tab.
      const plainReplace = mode === 'current' && cur.root !== '' && cur.root !== path && !before.tabs.some(x => x.root === path)
      // On a decline, Go may still have been moved by a caller outside the queue (initRepository opens the new repository itself), so resync.
      if (plainReplace && !(await d.askTabLeave(cur.id))) { await resync(d); return }
      let opened: string
      try { opened = await d.api.openRepository(path) } catch (e) { d.notifyError(e); return } // a failed open leaves Go where it was
      // Go has accepted `opened` by now. Every early return below must put it back on the active tab.
      const tabs = d.getTabs()
      const held = tabs.tabs.find(x => x.root === opened)
      if (held && held.id !== tabs.active && refuseWhileBusy(d)) { await resync(d); return }
      const r = openRoot(tabs, opened, mode, d.newId)
      if (r.refused) {
        await resync(d)
        d.notifyLimit()
        return
      }
      // Only when the canonical root shows a replacement the raw path did not (a link, a retargeted folder).
      if (r.replaced && !plainReplace && !(await d.askTabLeave(r.replaced))) { await resync(d); return }
      d.updateTabs(() => r.state)
      if (r.replaced) d.fireTabClosed(r.replaced)
      d.setRoot(activeTab(r.state).root)
    }),

    switchTab: (id: string) => step(async d => {
      if (id === activeTab(d.getTabs()).id || !d.getTabs().tabs.some(x => x.id === id)) return
      if (refuseWhileBusy(d)) return
      await d.flush()
      const target = d.getTabs().tabs.find(x => x.id === id)
      if (!target) return
      settle(d, id, await openInGo(d, target.root))
    }),

    closeTabById: (id: string) => step(async d => {
      const tabs = d.getTabs()
      const tab = tabs.tabs.find(x => x.id === id)
      if (!tab) return
      const isActive = tabs.active === id
      // Closing the active tab switches Go to another repository, or closes it when this is the only tab.
      if (isActive && (tabs.tabs.length >= 2 || tab.root) && refuseWhileBusy(d)) return
      if (tab.root && !(await d.askTabLeave(id))) return
      await d.flush()
      if (tabs.tabs.length < 2) {
        await d.api.closeRepository()
        d.updateTabs(s => clearTab(s, id))
        d.fireTabClosed(id)
        d.setRoot('')
        return
      }
      if (!isActive) { d.updateTabs(s => closeTab(s, id, d.newId)); d.fireTabClosed(id); return }
      const next = activeTab(closeTab(tabs, id, d.newId))
      settle(d, next.id, await openInGo(d, next.root), id)
    }),

    newRepoTab: () => step(async d => {
      if (newTab(d.getTabs(), d.newId).refused) { d.notifyLimit(); return }
      if (refuseWhileBusy(d)) return
      await d.flush()
      await d.api.closeRepository()
      d.updateTabs(s => newTab(s, d.newId).state)
      d.setRoot('')
    }),
  }
}

export type TabOrchestrator = ReturnType<typeof createTabOrchestrator>
