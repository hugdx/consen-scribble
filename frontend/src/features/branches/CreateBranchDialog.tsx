import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Field, Input, Text } from '@fluentui/react-components'
import { api } from '../../api'
import { requestSubmoduleAutoUpdate } from '../submodules/SubmodulesShared'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirmFresh, useDontAskAgain } from '../../state/useConfirm'

/** Create a branch at `start`, optionally checking it out, or an orphan branch (no history). */
export function CreateBranchDialog({ start: initialStart, onClose }: { start: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, status } = useRepo()
  const [name, setName] = useState('')
  const [start, setStart] = useState(initialStart)
  const [checkout, setCheckout] = useState(true)
  const [orphan, setOrphan] = useState(false)
  const [clear, setClear] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [askEmpty, cancelAsk] = useConfirmFresh('createEmptyBranch')
  const dontAsk = useDontAskAgain('createEmptyBranch')

  const ok = name.trim() !== ''
  const close = () => { if (!busy) { cancelAsk(); onClose() } }
  const submit = async () => {
    if (!ok || busy) return
    setBusy(true)
    try {
      const n = name.trim(), s = start.trim()
      const before = status?.headHash ?? ''
      const done = await run(async () => {
        if (orphan) await api.createOrphanBranch(n, clear ? '' : s, clear)
        else { await api.createBranch(n, s, checkout); if (checkout) requestSubmoduleAutoUpdate(before) }
        return true
      })
      // On error the toast is shown and the dialog stays open.
      if (done) onClose()
    } finally { setBusy(false) }
  }
  // Clearing the tree loses tracked changes: askEmpty reads a fresh status before it may skip the confirm.
  const onCreate = () => { if (orphan && clear) askEmpty(() => setConfirm(true), () => void submit()); else void submit() }

  if (confirm) return (
    <Dialog title={t('branches.create.title')} ignoreBackdropClick onClose={close} actions={<>
      <Button disabled={busy} onClick={() => setConfirm(false)}>{t('branches.create.back')}</Button>
      <Button appearance="primary" className="btn-danger" disabled={busy} onClick={() => { dontAsk.commit(); void submit() }}>{t('branches.create.createEmpty')}</Button></>}>
      <Text block>{t('branches.create.emptyConfirm')}</Text>
      {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
    </Dialog>
  )
  return (
    <Dialog title={t('branches.create.title')} ignoreBackdropClick onClose={close} actions={<>
      <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ok || busy} onClick={onCreate}>{t('branches.create.create')}</Button></>}>
      <Field label={t('branches.create.name')}>
        <Input autoFocus value={name} disabled={busy} onChange={(_, d) => setName(d.value)}
               onKeyDown={e => e.key === 'Enter' && ok && !busy && onCreate()} />
      </Field>
      <Field label={t('branches.create.startPoint')}>
        <Input value={start} placeholder="HEAD" /* i18n-ignore */ disabled={busy || (orphan && clear)} onChange={(_, d) => setStart(d.value)} />
      </Field>
      {!orphan && <Checkbox checked={checkout} disabled={busy} onChange={(_, d) => setCheckout(!!d.checked)} label={t('branches.create.checkoutAfter')} />}
      <Checkbox checked={orphan} disabled={busy} onChange={(_, d) => setOrphan(!!d.checked)} label={t('branches.create.orphan')} />
      {orphan && <Checkbox checked={clear} disabled={busy} onChange={(_, d) => setClear(!!d.checked)} label={t('branches.create.clear')} />}
    </Dialog>
  )
}
