import { useEffect, useState } from 'react'
import { Button, Checkbox, Spinner } from '@fluentui/react-components'
import { ArrowSwapRegular } from '@fluentui/react-icons'
import { api, errorMessage, type FileChange } from '../../api'
import { useRepo } from '../../state/repo'
import { CommitDiff } from './CommitDetails'

const short = (h: string) => h.slice(0, 8)

/** Bottom panel while two revisions (or one and the working tree) are compared. */
export function ComparePanel({ base, target, onSwap, onClose, onSelectHash, onRangeDiff, onMergeBase }: {
  base: string; target: string
  onSwap: () => void; onClose: () => void; onSelectHash: (h: string) => void
  /** Opens the range-diff dialog for base...target. */
  onRangeDiff: () => void
  /** Reports the resolved merge base in "From merge base" mode, else null. */
  onMergeBase: (hash: string | null) => void
}) {
  const { revision } = useRepo()
  const worktree = target === ''
  const [fromMB, setFromMB] = useState(false)
  const [state, setState] = useState<{ key: string; gate: string; base: string; files: FileChange[]; err: string } | null>(null)
  // `gate` decides what is shown; `key` (with the refresh counter) only discards late responses.
  // A refresh keeps the last files on screen so the open file, scroll and folders survive.
  const gate = `${base}\0${target}\0${fromMB}`
  const key = `${gate}\0${worktree ? revision : 0}`

  useEffect(() => {
    let live = true
    ;(async () => {
      try {
        // The backend rejects A...B ranges: resolve the merge base first.
        const b = fromMB ? await api.mergeBase(base, target || 'HEAD') : base
        const files = await api.compareFiles(b, target)
        if (live) setState({ key, gate, base: b, files: files ?? [], err: '' })
      } catch (e) {
        if (live) setState({ key, gate, base, files: [], err: errorMessage(e) })
      }
    })()
    return () => { live = false }
  }, [key]) // eslint-disable-line react-hooks/exhaustive-deps

  const cur = state?.gate === gate ? state : null
  const mb = fromMB && cur && !cur.err ? cur.base : null
  useEffect(() => { onMergeBase(mb) }, [mb]) // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => () => onMergeBase(null), []) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="history-details">
      <div className="compare-bar">
        <span className="muted">Compare</span>
        <code>{fromMB ? (mb ? `merge base ${short(mb)}` : 'merge base') : short(base)}</code>
        <span>→</span>
        <code>{worktree ? 'Working directory' : short(target)}</code>
        <span className="spacer" />
        <Button size="small" icon={<ArrowSwapRegular />} disabled={worktree} onClick={onSwap}>Swap</Button>
        <Checkbox label="From merge base" checked={fromMB} onChange={(_, d) => setFromMB(!!d.checked)} />
        <Button size="small" disabled={worktree} onClick={onRangeDiff}>Range diff…</Button>
        <Button size="small" onClick={onClose}>Close</Button>
      </div>
      <div className="history-dbody">
        {!cur ? <div className="history-details-empty"><Spinner size="tiny" label="Loading…" /></div>
          : cur.err ? <div className="history-details-empty">{cur.err}</div>
          : <CommitDiff source={{ kind: 'compare', base: cur.base, target }} files={cur.files} onSelectHash={onSelectHash} />}
      </div>
    </div>
  )
}
