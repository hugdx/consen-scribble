import { useEffect, useState } from 'react'
import { Button, Checkbox, Spinner } from '@fluentui/react-components'
import { ArrowSwapRegular } from '@fluentui/react-icons'
import { api, errorMessage, type FileChange } from '../../api'
import { useRepo } from '../../state/repo'
import { CommitDiff } from './CommitDetails'

const short = (h: string) => h.slice(0, 8)

/** Bottom panel while two revisions (or one and the working tree) are compared. */
export function ComparePanel({ base, target, onSwap, onClose, onSelectHash, onRangeDiff }: {
  base: string; target: string
  onSwap: () => void; onClose: () => void; onSelectHash: (h: string) => void
  /** Opens the range-diff dialog for base...target. */
  onRangeDiff: () => void
}) {
  const { revision } = useRepo()
  const worktree = target === ''
  const [fromMB, setFromMB] = useState(false)
  const [state, setState] = useState<{ key: string; base: string; files: FileChange[]; err: string } | null>(null)
  const key = `${base}\0${target}\0${fromMB}\0${worktree ? revision : 0}`

  useEffect(() => {
    let live = true
    ;(async () => {
      try {
        // The backend rejects A...B ranges: resolve the merge base first.
        const b = fromMB ? await api.mergeBase(base, target || 'HEAD') : base
        const files = await api.compareFiles(b, target)
        if (live) setState({ key, base: b, files: files ?? [], err: '' })
      } catch (e) {
        if (live) setState({ key, base, files: [], err: errorMessage(e) })
      }
    })()
    return () => { live = false }
  }, [key]) // eslint-disable-line react-hooks/exhaustive-deps

  const cur = state?.key === key ? state : null
  return (
    <div className="history-details">
      <div className="compare-bar">
        <span className="muted">Compare</span>
        <code>{fromMB ? (cur && !cur.err ? `merge base ${short(cur.base)}` : 'merge base') : short(base)}</code>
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
