import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage, type BisectInfo, type BisectVerdict } from '../../api'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { firstLine } from './bisectText'

/** The bisect session, reloaded on every status change while bisecting (null otherwise). */
export function useBisectInfo(): BisectInfo | null {
  const { status, notify } = useRepo()
  const bisecting = !!status?.bisecting
  const [info, setInfo] = useState<BisectInfo | null>(null)
  useEffect(() => {
    if (!bisecting) { setInfo(null); return }
    let live = true // ignore responses that arrive after a newer status
    api.bisectState().then(b => { if (live) setInfo(b) })
      .catch(e => { if (live) notify(errorMessage(e), 'error') })
    return () => { live = false }
  }, [status, bisecting, notify])
  return bisecting ? info : null
}

/** Marks `rev` ('' = the current commit) and reports git's one-line answer. */
export function useBisectMark(): (rev: string, verdict: BisectVerdict) => Promise<void> {
  const { run, notify } = useRepo()
  return useCallback(async (rev, verdict) => {
    const out = await run(() => api.bisectMark(rev, verdict))
    const line = out === undefined ? '' : firstLine(out)
    if (line) notify(line)
  }, [run, notify])
}

/** Plain confirm (not a destructive one: nothing is lost) before `git bisect reset`. */
export function BisectResetConfirm({ start, onClose }: { start: string; onClose: () => void }) {
  const { run } = useRepo()
  return <ConfirmDialog title="Stop bisecting" okLabel="Stop bisecting"
    text={`The good / bad marks are discarded and HEAD returns to ${start || 'where the bisect started'}.`}
    onOk={() => { void run(() => api.bisectReset()) }} onClose={onClose} />
}
