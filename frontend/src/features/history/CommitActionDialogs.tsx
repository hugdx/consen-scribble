import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Button, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api, type ResetMode } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useConfirmFresh, useDontAskAgain } from '../../state/useConfirm'
import { useCheckout } from '../branches/checkoutStore'

const RESET_MODES: readonly ResetMode[] = ['soft', 'mixed', 'hard', 'merge', 'keep']

export function ResetDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { run } = useRepo()
  const [mode, setMode] = useState<ResetMode>('mixed')
  const [confirm, setConfirm] = useState(false)
  const destructive = mode === 'hard' || mode === 'merge'
  const [askReset, cancelAsk] = useConfirmFresh('resetHard')
  const close = () => { cancelAsk(); onClose() }
  const dontAsk = useDontAskAgain('resetHard')
  const doReset = () => { onClose(); run(() => api.resetTo(hash, mode)) }
  // The status in state can be stale, so askReset reads a fresh one before it may skip the confirm.
  const submit = () => destructive ? askReset(() => setConfirm(true), doReset) : doReset()
  return (
    <Dialog title={t('history.reset.title', { hash: hash.slice(0, 7) })} onClose={close} actions={confirm ? <>
      <Button onClick={() => setConfirm(false)}>{t('history.reset.back')}</Button>
      <Button appearance="primary" className="btn-danger" onClick={() => { dontAsk.commit(); doReset() }}>{t('history.reset.discardAndReset')}</Button></> : <>
      <Button onClick={close}>{t('common.cancel')}</Button>
      <Button appearance="primary" className={destructive ? 'btn-danger' : undefined}
              onClick={submit}>{t('history.reset.reset')}</Button></>}>
      {confirm ? <>
        <Text block>{mode === 'merge'
          ? t('history.reset.confirmMerge')
          : t('history.reset.confirmHard')}</Text>
        {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
      </> : (
        <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as ResetMode)}>
          {RESET_MODES.map(m => (
            <Radio key={m} value={m} label={<><b>{m}</b> <span className="muted">{t(`history.reset.mode.${m}`)}</span></>} />
          ))}
        </RadioGroup>
      )}
    </Dialog>
  )
}

/** Checks out a commit at once, with the toast the dialog gives. */
function useCheckoutDetached(): (hash: string) => void {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const checkout = useCheckout()
  return (hash: string) => checkout(hash, () => notify(t('history.checkout.detached', { hash: hash.slice(0, 7) })))
}

/**
 * Opener of the graph and the reflog: `open()` shows CheckoutCommitDialog, or the commit is checked out at once
 * when the user switched the confirmation off. Called from the click handler, so it runs once.
 */
export function useCheckoutCommit(): (hash: string, open: () => void) => void {
  const ask = useConfirm('checkoutCommit')
  const checkout = useCheckoutDetached()
  return (hash, open) => ask(open, () => checkout(hash))
}

/** Confirm, then check out a commit (detached HEAD); the same flow for the graph and the reflog. */
export function CheckoutCommitDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { t } = useTranslation()
  const checkout = useCheckoutDetached()
  const dontAsk = useDontAskAgain('checkoutCommit')
  return (
    <Dialog title={t('history.checkout.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => { dontAsk.commit(); onClose(); checkout(hash) }}>{t('history.checkout.checkout')}</Button></>}>
      <Text block><Trans i18nKey="history.checkout.confirm" values={{ hash: hash.slice(0, 10) }} components={[<code key="hash" />]} /></Text>
      <Text block className="muted">{t('history.checkout.detachedNote')}</Text>
      {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
    </Dialog>
  )
}
