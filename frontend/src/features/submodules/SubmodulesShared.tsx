import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, type RepoLocation, type Submodule, type UpdateSubmodulesOptions } from '../../api'
import { useRepo } from '../../state/repo'
import { getSettings } from '../../state/settings'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { autoUpdateTargets, headMoved, removeSubmoduleText, scopedValue, submoduleErrorHint, type Scoped } from './submoduleText'

export interface SubmodulesLoad { list: Submodule[]; location: RepoLocation | null; loading: boolean }
const IDLE: SubmodulesLoad = { list: [], location: null, loading: false }
const LoadContext = createContext<SubmodulesLoad>(IDLE)
type StartUpdate = (opts: UpdateSubmodulesOptions, title?: string) => void
const UpdateContext = createContext<StartUpdate>(() => {})
const BusyContext = createContext(false)

/** Adds the protocol.file.allow tip to a failed submodule job (ProgressDialog shows the rejection text as is). */
export function withSubmoduleHint(job: Promise<void>): Promise<void> {
  return job.catch(e => { throw new Error(submoduleErrorHint(errorMessage(e))) })
}

/**
 * Loads the submodule list and the repository location once per change; the toolbar, the dialogs and
 * the sidebar share them (one call, one toast). Idle without a repository (it is mounted on Welcome too).
 */
export function SubmodulesProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation()
  const { root, revision, notify } = useRepo()
  const [listData, setList] = useState<Scoped<Submodule[]> | null>(null)
  const [locationData, setLocation] = useState<Scoped<RepoLocation | null> | null>(null)
  const [loading, setLoading] = useState(false)
  const [job, setJob] = useState<{ opts: UpdateSubmodulesOptions; title: string } | null>(null)
  const lastError = useRef('')

  const fail = useCallback((e: unknown) => {
    const text = errorMessage(e)
    if (text !== lastError.current) notify(text, 'error')
    lastError.current = text
  }, [notify])

  useEffect(() => {
    if (!root) { setLocation(null); return }
    let live = true // ignore responses that arrive after another repository was opened
    api.repositoryLocation().then(l => { if (live) setLocation({ root, value: l }) })
      .catch(e => { if (live) { setLocation({ root, value: null }); fail(e) } })
    return () => { live = false }
  }, [root, fail])

  useEffect(() => {
    if (!root) { setList(null); setLoading(false); return }
    let live = true
    setLoading(true)
    api.listSubmodules().then(l => { if (live) { lastError.current = ''; setList({ root, value: l }); setLoading(false) } })
      .catch(e => { if (live) { setList({ root, value: [] }); setLoading(false); fail(e) } })
    return () => { live = false }
  }, [root, revision, fail])

  // Data of another repository (a switch in progress) is never exposed.
  const load = useMemo<SubmodulesLoad>(() => root ? {
    list: scopedValue(listData, root, IDLE.list), location: scopedValue(locationData, root, null), loading,
  } : IDLE, [root, listData, locationData, loading])
  const start = useCallback<StartUpdate>((opts, title = t('submodules.manage.updateTitle')) => {
    if (root) setJob({ opts, title })
  }, [root, t])

  return (
    <LoadContext.Provider value={load}>
      <UpdateContext.Provider value={start}><BusyContext.Provider value={job !== null}>
        {children}
        {job && <ProgressDialog title={job.title} start={id => withSubmoduleHint(api.updateSubmodules(id, job.opts))}
          onClose={() => setJob(null)} />}
      </BusyContext.Provider></UpdateContext.Provider>
    </LoadContext.Provider>
  )
}

export const useSubmodules = (): SubmodulesLoad => useContext(LoadContext)

/** True while the provider's update dialog is open (a new job would replace it). */
export const useSubmoduleJobBusy = (): boolean => useContext(BusyContext)

/** Starts `git submodule update` in the provider's progress dialog (no-op without a repository). */
export const useUpdateSubmodules = (): StartUpdate => useContext(UpdateContext)

/**
 * Removing a direct submodule (folder and repository copy are deleted). `ask(submodule, show)` calls `show()` to open
 * the RemoveSubmoduleConfirm, or removes at once when the user switched the confirmation off.
 */
export function useRemoveSubmodule(onBusy?: (busy: boolean) => void): {
  ask: (submodule: Submodule, show: () => void) => void; remove: (submodule: Submodule) => void
} {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const askConfirm = useConfirm('removeSubmodule')
  const remove = useCallback((submodule: Submodule) => {
    onBusy?.(true)
    void run(() => api.removeSubmodule(submodule.path, submodule.dirty).then(() => true))
      .then(ok => { if (ok) notify(t('submodules.removed', { path: submodule.path })) })
      .finally(() => onBusy?.(false))
  }, [run, notify, onBusy, t])
  const ask = useCallback((s: Submodule, show: () => void) => askConfirm(show, () => remove(s)), [askConfirm, remove])
  return { ask, remove }
}

/** Danger confirm before removing a direct submodule. */
export function RemoveSubmoduleConfirm({ submodule, onBusy, onClose }: {
  submodule: Submodule; onClose: () => void
  /** Called with true while git runs and false when it returned, so the host can disable its controls. */
  onBusy?: (busy: boolean) => void
}) {
  const { t } = useTranslation()
  const { remove } = useRemoveSubmodule(onBusy)
  return <ConfirmDialog confirmKey="removeSubmodule" danger title={t('submodules.remove.title')} okLabel={t('submodules.manage.remove')} text={removeSubmoduleText(submodule)}
    onOk={() => remove(submodule)} onClose={onClose} />
}

/** Opens the submodule that contains a nested one (nested ones are removed / updated from their parent). */
export function useOpenSubmoduleParent(): (s: Submodule) => void {
  const { openRepo } = useRepo()
  const { list } = useSubmodules()
  return useCallback(s => {
    const parent = list.find(p => p.path === s.parent)
    if (parent) void openRepo(parent.fullPath)
  }, [list, openRepo])
}

const autoUpdateListeners = new Set<(beforeHead: string) => void>()

/**
 * Call after a successful checkout or pull with the HEAD hash from before the operation ('' when
 * unknown). When the "update submodules" setting is on, the host (<SubmoduleAutoUpdateHost/>) updates
 * the initialized submodules whose recorded commit changed between that HEAD and the current one.
 */
export function requestSubmoduleAutoUpdate(beforeHead: string): void { autoUpdateListeners.forEach(l => l(beforeHead)) }

/** Runs the requested automatic submodule update (cancellable job, no `--init`). Mount once, inside the providers. */
export function SubmoduleAutoUpdateHost() {
  const { root } = useRepo()
  const update = useUpdateSubmodules()
  const busy = useSubmoduleJobBusy()
  const current = useRef({ root, update, busy })
  current.current = { root, update, busy }
  useEffect(() => {
    const onRequest = (beforeHead: string) => {
      if (!getSettings().updateSubmodulesOnCheckout || !beforeHead) return
      const requested = current.current.root
      if (!requested || current.current.busy) return // a running job keeps its dialog
      void (async () => {
        const afterHead = await api.resolveCommit('HEAD')
        if (!headMoved(beforeHead, afterHead)) return
        const changed = await api.changedSubmodules(beforeHead, afterHead)
        if (changed.length === 0) return
        // Read the list now: the provider's copy may still be the one from before the operation.
        const paths = autoUpdateTargets(await api.listSubmodules(), changed)
        if (current.current.root !== requested || current.current.busy) return // another repository or job meanwhile
        if (paths.length > 0) current.current.update({ recursive: true, init: false, remote: false, force: false, paths })
      })().catch(() => { /* the operation itself succeeded: stay silent */ })
    }
    autoUpdateListeners.add(onRequest)
    return () => { autoUpdateListeners.delete(onRequest) }
  }, [])
  return null
}
