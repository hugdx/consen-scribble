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
import { useTranslation } from 'react-i18next'

/** Repository › Maintenance › Compress database (git gc). */
export function GcDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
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
    return <ProgressDialog<GcResult> title={t('maintenance.gc.title')} start={start}
      onSuccess={r => notify(t('maintenance.gc.result', { before: countsSummary(r.before), after: countsSummary(r.after) }))} onClose={onClose} />
  }
  if (confirm) {
    return <ConfirmDialog confirmKey="gcPruneNow" title={t('maintenance.gc.title')} text={gcConfirmText(prune) ?? ''} okLabel={t('maintenance.gc.compress')} danger
                          onOk={() => setRunning(true)} onClose={() => setConfirm(false)} />
  }
  return (
    <Dialog title={t('maintenance.gc.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={compress}>{t('maintenance.gc.compress')}</Button></>}>
      <div className="maint-form">
        <Checkbox checked={aggressive} onChange={(_, d) => setAggressive(!!d.checked)} label={t('maintenance.gc.aggressive')} />
        <Field label={t('maintenance.gc.prune')}>
          <RadioGroup value={prune} onChange={(_, d) => setPrune(d.value as GcOptions['prune'])}>
            <Radio value="" label={t('maintenance.gc.pruneDefault')} />
            <Radio value="now" label={t('maintenance.gc.pruneNow')} />
            <Radio value="never" label={t('maintenance.gc.pruneNever')} />
          </RadioGroup>
        </Field>
        <Text className="maint-current">{counts ? t('maintenance.gc.current', { summary: countsSummary(counts) }) : t('maintenance.gc.counting')}</Text>
      </div>
    </Dialog>
  )
}
