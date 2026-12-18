import { useTranslation } from 'react-i18next'
import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { api, errorMessage, type BisectInfo, type BisectVerdict } from '../../api'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { firstLine } from './bisectText'

export interface BisectLoad { info: BisectInfo | null; loading: boolean; error: boolean }
const IDLE: BisectLoad = { info: null, loading: false, error: false }
const BisectContext = createContext<BisectLoad>(IDLE)

/** Loads the bisect session once per status change while bisecting; the banner and the graph share it (one call, one toast). */
export function BisectProvider({ children }: { children: ReactNode }) {
  const { status, notify } = useRepo()
  const bisecting = !!status?.bisecting
  const [load, setLoad] = useState<BisectLoad>(IDLE)
  useEffect(() => {
    if (!bisecting) { setLoad(IDLE); return }
    let live = true // ignore responses that arrive after a newer status
    // Keep the previous info while reloading so the banner does not flicker.
    setLoad(cur => ({ info: cur.info, loading: true, error: false }))
    api.bisectState().then(info => { if (live) setLoad({ info, loading: false, error: false }) })
      .catch(e => {
        if (!live) return
        setLoad({ info: null, loading: false, error: true })
        notify(errorMessage(e), 'error')
      })
    return () => { live = false }
  }, [status, bisecting, notify])
  return <BisectContext.Provider value={bisecting ? load : IDLE}>{children}</BisectContext.Provider>
}

export const useBisectLoad = (): BisectLoad => useContext(BisectContext)

/** The bisect session while bisecting (null otherwise or when it could not be read). */
export const useBisectInfo = (): BisectInfo | null => useContext(BisectContext).info

/** Marks `rev` ('' = the current commit) and reports git's one-line answer. */
export function useBisectMark(): (rev: string, verdict: BisectVerdict) => Promise<void> {
  const { run, notify } = useRepo()
  return useCallback(async (rev, verdict) => {
    const out = await run(() => api.bisectMark(rev, verdict))
    const line = out === undefined ? '' : firstLine(out)
    if (line) notify(line)
  }, [run, notify])
}

/** `git bisect reset`. */
function useBisectReset(): () => void {
  const { run } = useRepo()
  return useCallback(() => { void run(() => api.bisectReset()) }, [run])
}

/**
 * Stop bisecting: `stop(open)` calls `open()` to show the confirm (BisectResetConfirm), or resets at once when
 * the user switched the confirmation off.
 */
export function useStopBisect(): (open: () => void) => void {
  const ask = useConfirm('stopBisect')
  const reset = useBisectReset()
  return useCallback(open => ask(open, reset), [ask, reset])
}

/** Plain confirm (not a destructive one: nothing is lost) before `git bisect reset`. */
export function BisectResetConfirm({ start, onClose }: { start: string; onClose: () => void }) {
  const { t } = useTranslation()
  const reset = useBisectReset()
  return <ConfirmDialog confirmKey="stopBisect" title={t('bisect.stop.title')} okLabel={t('bisect.stop.ok')}
    text={start ? t('bisect.stop.text', { start }) : t('bisect.stop.textNoStart')}
    onOk={reset} onClose={onClose} />
}
