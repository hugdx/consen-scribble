import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { Toast, ToastBody, ToastTitle, useId, useToastController } from '@fluentui/react-components'
import { api, errorMessage, onRepoRefreshed, type BackgroundFetchEvent, type Status } from '../api'
import { createBusyGate } from './busyGate'
import { dialogGate, setDialogGateTarget } from './dialogGate'
import { flushSettings } from './settings'

interface RepoCtx {
  /** Absolute path of the open repository, '' when none. */
  root: string
  openRepo: (path: string) => Promise<void>
  closeRepo: () => Promise<void>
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
      notify('Another git command is still running; wait for it to finish.', 'error')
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
  }, [gate, notify, refresh])

  const openRepo = useCallback(async (path: string) => {
    void flushSettings() // a pending write for the repository being left goes out before the switch
    try {
      setRoot(await api.openRepository(path))
      refresh()
    } catch (e) { notify(errorMessage(e), 'error') }
  }, [notify, refresh])

  const closeRepo = useCallback(async () => {
    void flushSettings()
    await api.closeRepository().catch(e => notify(errorMessage(e), 'error'))
    setRoot(''); setStatus(null)
  }, [notify])

  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(() => { api.currentRepository().then(r => r && setRoot(r)).catch(e => notify(errorMessage(e), 'error')) }, [])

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
    <Ctx.Provider value={{ root, openRepo, closeRepo, status, revision, refresh, toasterId, notify, bgFetch, busy, run }}>
      {children}
    </Ctx.Provider>
  )
}

export function useRepo(): RepoCtx {
  const c = useContext(Ctx)
  if (!c) throw new Error('useRepo outside RepoProvider')
  return c
}
