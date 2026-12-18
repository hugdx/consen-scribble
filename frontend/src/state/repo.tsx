import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Toast, ToastBody, ToastTitle, useId, useToastController } from '@fluentui/react-components'
import { api, errorMessage, onRepoRefreshed, type BackgroundFetchEvent, type Status } from '../api'
import { createBusyGate } from './busyGate'
import { dialogGate, setDialogGateTarget } from './dialogGate'
import { flushSettings } from './settings'
import { createSerialQueue } from '../features/tabs/serialQueue'
import { activate, activeTab, clearTab, closeTab, newTab, openRoot, type OpenMode } from '../features/tabs/tabsModel'
import { askTabLeave, fireTabClosed, getTabs, newTabId, updateTabs, useTabs } from '../features/tabs/tabsStore'

interface RepoCtx {
  /** Absolute path of the open repository, '' when none. */
  root: string
  /** Opens a repository: in the active tab ('current', the default) or in a tab of its own ('new'). */
  openRepo: (path: string, mode?: OpenMode) => Promise<void>
  /** Closes the active tab when 2+ tabs are open, else empties it. */
  closeRepo: () => Promise<void>
  /** Closes one tab (the active one like closeRepo, another without switching the repository). */
  closeTabById: (id: string) => Promise<void>
  /** Makes a tab the active one and opens its repository. */
  switchTab: (id: string) => Promise<void>
  /** Adds an empty tab and activates it. */
  newRepoTab: () => void
  /** Id of the active tab. */
  tabId: string
  /** Latest `git status` (null until loaded / no repo). */
  status: Status | null
  /** Increments every time refresh() is called; use as an effect dependency to reload views. */
  revision: number
  /** Call after ANY mutating git operation so every view reloads. */
  refresh: () => void
  /** Id of the Fluent <Toaster> that notify() dispatches to; render it once. */
  toasterId: string
  notify: (text: string, kind?: 'info' | 'error') => void
  /** Last background fetch result for the open repository (null until one ran). */
  bgFetch: BackgroundFetchEvent | null
  /** True while a mutating `run` is in flight. */
  busy: boolean
  /**
   * Run an async action; on failure show an error toast. Refreshes afterwards when refreshAfter (default true).
   * refreshAfter true marks the action as mutating: while another mutating run is in flight it is refused
   * (error toast, returns undefined). Never await a mutating run inside another one.
   */
  run: <R>(action: () => Promise<R>, refreshAfter?: boolean) => Promise<R | undefined>
}

const Ctx = createContext<RepoCtx | null>(null)

export function RepoProvider({ children }: { children: ReactNode }) {
  const [root, setRoot] = useState('')
  const [status, setStatus] = useState<Status | null>(null)
  const [revision, setRevision] = useState(0)
  const [bgFetch, setBgFetch] = useState<BackgroundFetchEvent | null>(null)
  const { t } = useTranslation()
  const tabState = useTabs()
  const gate = useRef(createBusyGate()).current
  const [busy, setBusy] = useState(false)
  useEffect(() => gate.subscribe(() => setBusy(gate.busy)), [gate])
  const toasterId = useId('toaster')
  const { dispatchToast } = useToastController(toasterId)

  const notify = useCallback((text: string, kind: 'info' | 'error' = 'info') => {
    const nl = text.indexOf('\n')
    const title = nl < 0 ? text : text.slice(0, nl)
    const body = nl < 0 ? '' : text.slice(nl + 1)
    dispatchToast(
      <Toast className="toast">
        <ToastTitle>{title}</ToastTitle>
        {body && <ToastBody className="toast-body">{body}</ToastBody>}
      </Toast>,
      { intent: kind === 'error' ? 'error' : 'success', timeout: kind === 'error' ? 8000 : 3500, position: 'bottom-end' },
    )
  }, [dispatchToast])

  const refresh = useCallback(() => setRevision(r => r + 1), [])

  useEffect(() => { setDialogGateTarget(refresh) }, [refresh])

  const run = useCallback(async <R,>(action: () => Promise<R>, refreshAfter = true) => {
    const release = refreshAfter ? gate.tryEnter() : null
    if (refreshAfter && !release) {
      notify(t('app.gitBusy'), 'error')
      return undefined
    }
    try {
      return await action()
    } catch (e) {
      notify(errorMessage(e), 'error')
      return undefined
    } finally {
      release?.()
      if (refreshAfter) refresh()
    }
  }, [gate, notify, refresh, t])

  // Every operation that can change which repository Go has open runs through this one queue, so Go's
  // repository follows the tabs even when calls are made quickly or finish out of order.
  // Invariant: when the queue is idle, the provider `root` === the active tab's `root` === the last root Go accepted.
  const queue = useRef(createSerialQueue()).current
  const step = useCallback((fn: () => Promise<void>) => queue(async () => {
    try { await fn() } catch (e) { notify(errorMessage(e), 'error') }
  }), [queue, notify])

  /** Opens the tab's repository in Go (closes it for an empty tab). A failed open reports the error and leaves Go closed. */
  const openInGo = useCallback(async (root: string): Promise<{ root: string; failed: boolean }> => {
    if (!root) { await api.closeRepository(); return { root: '', failed: false } }
    try { return { root: await api.openRepository(root), failed: false } } catch (e) {
      notify(errorMessage(e), 'error')
      await api.closeRepository()
      return { root: '', failed: true }
    }
  }, [notify])

  /** Makes `nextId` the active tab after Go accepted its repository (`opened`), optionally dropping `closeId`. */
  const settle = useCallback((nextId: string, opened: { root: string; failed: boolean }, closeId?: string) => {
    updateTabs(cur => {
      let s = closeId ? closeTab(cur, closeId, newTabId) : cur
      s = activate(s, nextId)
      if (opened.failed) return clearTab(s, nextId)
      const tab = s.tabs.find(x => x.id === nextId)
      // The canonical root can differ from the saved path (symlink, moved folder).
      return tab && opened.root && opened.root !== tab.root ? openRoot(s, opened.root, 'current', newTabId).state : s
    })
    if (closeId) fireTabClosed(closeId)
    if (opened.failed) fireTabClosed(nextId)
    setRoot(opened.root)
    if (!opened.root) setStatus(null)
    refresh()
  }, [refresh])

  const switchBusy = useCallback(() => {
    if (!gate.busy) return false
    notify(t('tabs.switchBusy'), 'error')
    return true
  }, [gate, notify, t])

  const openRepo = useCallback((path: string, mode: OpenMode = 'current') => step(async () => {
    await flushSettings() // a pending write for the repository being left must land before the backend switches
    const before = getTabs()
    const cur = activeTab(before)
    const replacing = mode === 'current' && cur.root !== '' && cur.root !== path && !before.tabs.some(x => x.root === path)
    if (replacing && !(await askTabLeave(cur.id))) return
    let opened: string
    try { opened = await api.openRepository(path) } catch (e) { notify(errorMessage(e), 'error'); return }
    const r = openRoot(getTabs(), opened, mode, newTabId)
    if (r.refused) {
      // Go already switched to the new repository: put it back on the active tab.
      const active = activeTab(getTabs())
      const back = await openInGo(active.root) // on failure it already reported the error and closed Go
      if (back.failed) {
        updateTabs(s => clearTab(s, active.id))
        fireTabClosed(active.id)
        setRoot(''); setStatus(null)
      }
      notify(t('tabs.limit'), 'error')
      return
    }
    updateTabs(() => r.state)
    if (r.replaced) fireTabClosed(r.replaced)
    setRoot(activeTab(r.state).root)
    refresh()
  }), [step, notify, openInGo, refresh, t])

  const switchTab = useCallback((id: string) => step(async () => {
    if (id === activeTab(getTabs()).id || !getTabs().tabs.some(x => x.id === id)) return
    if (switchBusy()) return
    await flushSettings()
    const target = getTabs().tabs.find(x => x.id === id)
    if (!target) return
    settle(id, await openInGo(target.root))
  }), [step, switchBusy, openInGo, settle])

  const closeTabById = useCallback((id: string) => step(async () => {
    const tabs = getTabs()
    const tab = tabs.tabs.find(x => x.id === id)
    if (!tab) return
    const isActive = tabs.active === id
    if (tabs.tabs.length >= 2 && isActive && switchBusy()) return
    if (tab.root && !(await askTabLeave(id))) return
    await flushSettings()
    if (tabs.tabs.length < 2) {
      await api.closeRepository()
      updateTabs(s => clearTab(s, id))
      fireTabClosed(id)
      setRoot(''); setStatus(null)
      refresh()
      return
    }
    if (!isActive) { updateTabs(s => closeTab(s, id, newTabId)); fireTabClosed(id); return }
    const next = activeTab(closeTab(tabs, id, newTabId))
    settle(next.id, await openInGo(next.root), id)
  }), [step, switchBusy, openInGo, settle, refresh])

  const closeRepo = useCallback(() => closeTabById(activeTab(getTabs()).id), [closeTabById])

  const newRepoTab = useCallback(() => { void step(async () => {
    if (newTab(getTabs(), newTabId).refused) { notify(t('tabs.limit'), 'error'); return }
    if (switchBusy()) return
    await flushSettings()
    await api.closeRepository()
    updateTabs(s => newTab(s, newTabId).state)
    setRoot(''); setStatus(null)
    refresh()
  }) }, [step, notify, switchBusy, refresh, t])

  // Startup: restore the saved tabs and open the active one (Go starts without a repository).
  useEffect(() => {
    void step(async () => {
      const tab = activeTab(getTabs())
      settle(tab.id, await openInGo(tab.root))
    })
  }, [step, openInGo, settle])

  useEffect(() => {
    if (!root) return
    let live = true // ignore responses that arrive after a newer request or closeRepo
    api.getStatus().then(s => { if (live) setStatus(s) })
      .catch(e => { if (live) notify(errorMessage(e), 'error') })
    return () => { live = false }
  }, [root, revision, notify])

  // A background fetch finished: reload views when it changed something, but not under an open dialog.
  useEffect(() => {
    setBgFetch(null)
    if (!root) return
    return onRepoRefreshed(e => {
      if (e.root !== root) return
      setBgFetch(e)
      if (e.changed) dialogGate.request()
    })
  }, [root])

  // Refresh when the window regains focus (files may have changed outside the app).
  useEffect(() => {
    const onFocus = () => root && refresh()
    window.addEventListener('focus', onFocus)
    return () => window.removeEventListener('focus', onFocus)
  }, [root, refresh])

  return (
    <Ctx.Provider value={{ root, openRepo, closeRepo, closeTabById, switchTab, newRepoTab, tabId: tabState.active, status, revision, refresh, toasterId, notify, bgFetch, busy, run }}>
      {children}
    </Ctx.Provider>
  )
}

export function useRepo(): RepoCtx {
  const c = useContext(Ctx)
  if (!c) throw new Error('useRepo outside RepoProvider')
  return c
}
