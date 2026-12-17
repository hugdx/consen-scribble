import { useEffect, useState } from 'react'
import { Button, Checkbox, Field, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { GcOptions, GcResult, ObjectCounts } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { countsSummary, gcCancelledText, gcConfirmText, isCancelledMessage } from './maintenanceText'
import './maintenance.css'

/** Repository › Maintenance › Compress database (git gc). */
export function GcDialog({ onClose }: { onClose: () => void }) {
  const { notify } = useRepo()
  const [aggressive, setAggressive] = useState(false)
  const [prune, setPrune] = useState<GcOptions['prune']>('')
  const [counts, setCounts] = useState<ObjectCounts | null>(null)
  const [confirm, setConfirm] = useState(false)
  const askGc = useConfirm('gcPruneNow')
  const [running, setRunning] = useState(false)

  useEffect(() => {
    let alive = true
    api.countObjects().then(c => { if (alive) setCounts(c) }).catch(e => { if (alive) notify(errorMessage(e), 'error') })
    return () => { alive = false }
  }, [notify])

  const opts: GcOptions = { aggressive, prune }
  const compress = () => { if (gcConfirmText(prune) !== null) askGc(() => setConfirm(true), () => setRunning(true)); else setRunning(true) }

  if (running) {
    // A cancelled gc is reported by a notification with the lock-file advice; the progress dialog shows git's own error.
    const start = (opId: string) => api.gc(opId, opts).catch((e: unknown) => {
      if (isCancelledMessage(errorMessage(e))) notify(gcCancelledText, 'error')
      throw e
    })
    return <ProgressDialog<GcResult> title="Compress database" start={start}
      onSuccess={r => notify(`Before: ${countsSummary(r.before)} → After: ${countsSummary(r.after)}`)} onClose={onClose} />
  }
  if (confirm) {
    return <ConfirmDialog confirmKey="gcPruneNow" title="Compress database" text={gcConfirmText(prune) ?? ''} okLabel="Compress" danger
                          onOk={() => setRunning(true)} onClose={() => setConfirm(false)} />
  }
  return (
    <Dialog title="Compress database" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={compress}>Compress</Button></>}>
      <div className="maint-form">
        <Checkbox checked={aggressive} onChange={(_, d) => setAggressive(!!d.checked)} label="Aggressive (slower, smaller)" />
        <Field label="Prune unreachable objects">
          <RadioGroup value={prune} onChange={(_, d) => setPrune(d.value as GcOptions['prune'])}>
            <Radio value="" label="After the default expiry (2 weeks)" />
            <Radio value="now" label="Now" />
            <Radio value="never" label="Never" />
          </RadioGroup>
        </Field>
        <Text className="maint-current">{counts ? `Current: ${countsSummary(counts)}` : 'Counting objects…'}</Text>
      </div>
    </Dialog>
  )
}
