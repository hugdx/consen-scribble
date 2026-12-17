import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, errorMessage, type RepoLocation, type Submodule, type UpdateSubmodulesOptions } from '../../api'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { removeSubmoduleText, scopedValue, submoduleErrorHint, type Scoped } from './submoduleText'

export interface SubmodulesLoad { list: Submodule[]; location: RepoLocation | null; loading: boolean }
const IDLE: SubmodulesLoad = { list: [], location: null, loading: false }
const LoadContext = createContext<SubmodulesLoad>(IDLE)
type StartUpdate = (opts: UpdateSubmodulesOptions, title?: string) => void
const UpdateContext = createContext<StartUpdate>(() => {})

/** Adds the protocol.file.allow tip to a failed submodule job (ProgressDialog shows the rejection text as is). */
export function withSubmoduleHint(job: Promise<void>): Promise<void> {
  return job.catch(e => { throw new Error(submoduleErrorHint(errorMessage(e))) })
}

/**
 * Loads the submodule list and the repository location once per change; the toolbar, the dialogs and
 * the sidebar share them (one call, one toast). Idle without a repository (it is mounted on Welcome too).
 */
export function SubmodulesProvider({ children }: { children: ReactNode }) {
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
  const start = useCallback<StartUpdate>((opts, title = 'Update submodules') => {
    if (root) setJob({ opts, title })
  }, [root])

  return (
    <LoadContext.Provider value={load}>
      <UpdateContext.Provider value={start}>
        {children}
        {job && <ProgressDialog title={job.title} start={id => withSubmoduleHint(api.updateSubmodules(id, job.opts))}
          onClose={() => setJob(null)} />}
      </UpdateContext.Provider>
    </LoadContext.Provider>
  )
}

export const useSubmodules = (): SubmodulesLoad => useContext(LoadContext)

/** Starts `git submodule update` in the provider's progress dialog (no-op without a repository). */
export const useUpdateSubmodules = (): StartUpdate => useContext(UpdateContext)

/** Danger confirm before removing a direct submodule (folder and repository copy are deleted). */
export function RemoveSubmoduleConfirm({ submodule, onBusy, onClose }: {
  submodule: Submodule; onClose: () => void
  /** Called with true while git runs and false when it returned, so the host can disable its controls. */
  onBusy?: (busy: boolean) => void
}) {
  const { run, notify } = useRepo()
  return <ConfirmDialog danger title="Remove submodule" okLabel="Remove" text={removeSubmoduleText(submodule)}
    onOk={() => {
      onBusy?.(true)
      void run(() => api.removeSubmodule(submodule.path, submodule.dirty).then(() => true))
        .then(ok => { if (ok) notify(`Removed ${submodule.path}. Commit to finish.`) })
        .finally(() => onBusy?.(false))
    }} onClose={onClose} />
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
