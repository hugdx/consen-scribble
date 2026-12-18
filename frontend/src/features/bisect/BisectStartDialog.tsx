import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Spinner } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { isTextEntry } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { bisectStartError, bisectStartOptions, firstLine, type BisectStartForm } from './bisectText'
import './bisect.css'

/** `git bisect start`; both commits may stay empty and be marked later from the graph. */
export function BisectStartDialog({ bad, good, onClose }: { bad: string; good: string; onClose: () => void }) {
  const { t } = useTranslation()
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
    <Dialog ignoreBackdropClick title={t('bisect.start.title')} onClose={busy ? () => {} : onClose}
      actions={<>
        {busy && <Spinner size="tiny" />}
        <Button disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={start}>{t('bisect.start.start')}</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && isTextEntry(e.target as HTMLElement) && !error && !busy) { e.preventDefault(); void start() } }}>
        <Field label={t('bisect.start.bad')}><Input value={f.bad} disabled={busy} onChange={(_, d) => set({ bad: d.value })} /></Field>
        <Field label={t('bisect.start.good')} hint={t('bisect.start.goodHint')}><Input value={f.good} disabled={busy} onChange={(_, d) => set({ good: d.value })} /></Field>
        <div className="bisect-caption">{t('bisect.start.leaveEmpty')}</div>
        <Checkbox label={t('bisect.start.firstParent')} checked={f.firstParent} disabled={busy}
                  onChange={(_, d) => set({ firstParent: !!d.checked })} />
        <Checkbox label={t('bisect.start.customTerms')} checked={f.customTerms} disabled={busy}
                  onChange={(_, d) => set({ customTerms: !!d.checked })} />
        {f.customTerms && (
          <div className="bisect-terms">
            <Field label={t('bisect.start.termBad')}><Input value={f.termBad} disabled={busy} onChange={(_, d) => set({ termBad: d.value })} /></Field>
            <Field label={t('bisect.start.termGood')}><Input value={f.termGood} disabled={busy} onChange={(_, d) => set({ termGood: d.value })} /></Field>
          </div>
        )}
        {error && <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
