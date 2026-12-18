import { createContext, useCallback, useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Toast, ToastBody, ToastTitle, useId, useToastController } from '@fluentui/react-components'
import { api, errorMessage, onRepoRefreshed, type BackgroundFetchEvent, type Status } from '../api'
import { createBusyGate } from './busyGate'
import { dialogGate, setDialogGateTarget } from './dialogGate'
import { flushSettings } from './settings'
import { MAX_TABS, activeTab, type OpenMode } from '../features/tabs/tabsModel'
import { createTabOrchestrator, type TabOrchestrator, type TabOrchestratorDeps } from '../features/tabs/tabsOrchestrator'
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
  /** Latest `git status` of the open repository (null until loaded / no repo; cleared by a root change, kept by a refresh). */
  status: Status | null
  /** True once the status request for the current root has finished (loaded or failed). */
  statusReady: boolean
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
  // The status always belongs to the root it was read for: after a root change it reads as null until the new one loads.
  const [statusState, setStatusState] = useState<{ root: string; status: Status | null }>({ root: '', status: null })
  const rootRef = useRef('') // the root last given to setRoot (the state lags a render behind)
  const status = statusState.root === root ? statusState.status : null
  const statusReady = root !== '' && statusState.root === root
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

  // Every operation that can change which repository Go has open runs through the orchestrator's one queue
  // (see tabsOrchestrator.ts). Invariant: when the queue is idle, the provider `root` === the active tab's `root`
  // === the last root Go accepted.
  const depsRef = useRef<TabOrchestratorDeps | null>(null)
  useLayoutEffect(() => { depsRef.current = {
    api,
    getTabs,
    updateTabs,
    setRoot: r => {
      // A real root change drops the status, so coming back to a repository (through an empty tab, or A -> B -> A) reloads it.
      if (rootRef.current !== r) { rootRef.current = r; setStatusState({ root: '', status: null }) }
      setRoot(r); refresh()
    },
    flush: flushSettings, // a pending write for the repository being left must land before the backend switches
    askTabLeave,
    fireTabClosed,
    busy: () => gate.busy,
    notifyError: e => notify(errorMessage(e), 'error'),
    notifyLimit: () => notify(t('tabs.limit', { max: MAX_TABS }), 'error'),
    notifyBusy: () => notify(t('tabs.switchBusy'), 'error'),
    newId: newTabId,
  } }) // every render, before any effect runs the queue
  const orch = useRef<TabOrchestrator | null>(null)
  if (!orch.current) orch.current = createTabOrchestrator(() => depsRef.current as TabOrchestratorDeps)
  const o = orch.current

  const openRepo = useCallback((path: string, mode: OpenMode = 'current') => o.openRepo(path, mode), [o])
  const switchTab = o.switchTab
  const closeTabById = o.closeTabById
  const closeRepo = useCallback(() => o.closeTabById(activeTab(getTabs()).id), [o])
  const newRepoTab = useCallback(() => { void o.newRepoTab() }, [o])

  // Startup: restore the saved tabs and open the active one (Go starts without a repository). Once, also under StrictMode.
  const started = useRef(false)
  useEffect(() => {
    if (started.current) return
    started.current = true
    void o.startup()
  }, [o])

  useEffect(() => {
    if (!root) return
    let live = true // ignore responses that arrive after a newer request or closeRepo
    api.getStatus().then(s => { if (live) setStatusState({ root, status: s }) })
      .catch(e => {
        if (!live) return
        setStatusState(p => ({ root, status: p.root === root ? p.status : null })) // finished, so a waiting CLI follow-up does not stall
        notify(errorMessage(e), 'error')
      })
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
    <Ctx.Provider value={{ root, openRepo, closeRepo, closeTabById, switchTab, newRepoTab, tabId: tabState.active, status, statusReady, revision, refresh, toasterId, notify, bgFetch, busy, run }}>
      {children}
    </Ctx.Provider>
  )
}

export function useRepo(): RepoCtx {
  const c = useContext(Ctx)
  if (!c) throw new Error('useRepo outside RepoProvider')
  return c
}
