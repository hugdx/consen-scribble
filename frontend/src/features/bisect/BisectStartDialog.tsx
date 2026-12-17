import { useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Spinner } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { isTextEntry } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { bisectStartError, bisectStartOptions, firstLine, type BisectStartForm } from './bisectText'
import './bisect.css'

/** `git bisect start`; both commits may stay empty and be marked later from the graph. */
export function BisectStartDialog({ bad, good, onClose }: { bad: string; good: string; onClose: () => void }) {
  const { run, notify } = useRepo()
  const [f, setF] = useState<BisectStartForm>({ bad, good, firstParent: false, customTerms: false, termBad: 'new', termGood: 'old' })
  const [busy, setBusy] = useState(false)
  const error = bisectStartError(f)
  const set = (p: Partial<BisectStartForm>) => setF(cur => ({ ...cur, ...p }))

  const start = async () => {
    if (error || busy) return
    setBusy(true)
    const out = await run(() => api.bisectStart(bisectStartOptions(f)))
    setBusy(false)
    if (out === undefined) return // the error is shown; the dialog stays open
    const line = firstLine(out)
    if (line) notify(line)
    onClose()
  }

  return (
    <Dialog ignoreBackdropClick title="Start bisect" onClose={busy ? () => {} : onClose}
      actions={<>
        {busy && <Spinner size="tiny" />}
        <Button disabled={busy} onClick={onClose}>Cancel</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={start}>Start</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && isTextEntry(e.target as HTMLElement) && !error && !busy) { e.preventDefault(); void start() } }}>
        <Field label="Bad commit"><Input value={f.bad} disabled={busy} onChange={(_, d) => set({ bad: d.value })} /></Field>
        <Field label="Good commit(s)" hint="Separated by spaces."><Input value={f.good} disabled={busy} onChange={(_, d) => set({ good: d.value })} /></Field>
        <div className="bisect-caption">Leave both commits empty to mark them later from the graph.</div>
        <Checkbox label="Follow only the first parent of merges" checked={f.firstParent} disabled={busy}
                  onChange={(_, d) => set({ firstParent: !!d.checked })} />
        <Checkbox label="Use custom terms" checked={f.customTerms} disabled={busy}
                  onChange={(_, d) => set({ customTerms: !!d.checked })} />
        {f.customTerms && (
          <div className="bisect-terms">
            <Field label="Term for bad"><Input value={f.termBad} disabled={busy} onChange={(_, d) => set({ termBad: d.value })} /></Field>
            <Field label="Term for good"><Input value={f.termGood} disabled={busy} onChange={(_, d) => set({ termGood: d.value })} /></Field>
          </div>
        )}
        {error && <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
