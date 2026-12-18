import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { requestSubmoduleAutoUpdate } from '../submodules/SubmodulesShared'
import { useRepo } from '../../state/repo'
import { useDontAskAgain } from '../../state/useConfirm'
import { opOutcome } from './opOutcome'
import { checkoutWhat, needsCheckoutConfirm, parseSavedMode } from './checkoutForm'
import { closeCheckoutRequest, useCheckoutRequest, type CheckoutRequest } from './checkoutStore'
import { useOp } from './useOp'
import type { LocalChangesMode } from '../../api/types'

const MODE_KEY = 'checkout.localChanges'

function loadMode(): LocalChangesMode {
  try { return parseSavedMode(localStorage.getItem(MODE_KEY)) } catch { return 'keep' }
}
function saveMode(m: LocalChangesMode) {
  try { if (m !== 'reset') localStorage.setItem(MODE_KEY, m) } catch { /* ignore */ }
}

/** Renders the checkout prompt opened through checkoutStore. Mount once. */
export function CheckoutHost() {
  const req = useCheckoutRequest()
  // Keyed by request so every prompt starts from the remembered choice.
  return req ? <CheckoutDialog key={req.ref} req={req} /> : null
}

function CheckoutDialog({ req }: { req: CheckoutRequest }) {
  const { t } = useTranslation()
  const op = useOp()
  const { status } = useRepo()
  const [mode, setMode] = useState<LocalChangesMode>(loadMode)
  const [popStash, setPopStash] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  // 'discardChanges' is locked: always asked, so this renders no checkbox and the OK handler needs no commit().
  const dontAsk = useDontAskAgain('discardChanges')

  const close = () => { if (!busy) closeCheckoutRequest() }
  const go = async () => {
    if (confirm) dontAsk.commit()
    setBusy(true)
    const before = status?.headHash ?? ''
    try {
      saveMode(mode)
      const res = await op(() => api.checkoutWith({ ref: req.ref, localChanges: mode, popStash: mode === 'stash' && popStash }), checkoutWhat(req.ref), // English: opOutcome builds an English sentence
        // The switch happened but re-applying the stash failed: an error toast, yet the dialog is done.
        r => r.warning ? { kind: 'failed', text: r.warning } : opOutcome(r, checkoutWhat(req.ref)))
      // A git refusal comes back as an error (undefined here): keep the dialog so another choice can be made.
      if (res === undefined) return
      closeCheckoutRequest()
      requestSubmoduleAutoUpdate(before) // also with a warning: the switch happened
      req.after?.()
    } finally { setBusy(false) }
  }

  if (confirm) return (
    <Dialog title={t('branches.checkout.title', { ref: req.ref })} ignoreBackdropClick onClose={close} actions={<>
      <Button disabled={busy} onClick={() => setConfirm(false)}>{t('branches.checkout.back')}</Button>
      <Button appearance="primary" className="btn-danger" disabled={busy} onClick={() => void go()}>{t('branches.checkout.discardAndCheckout')}</Button></>}>
      <Text block>{t('branches.checkout.discardConfirm')}</Text>
      {dontAsk.checkbox}
    </Dialog>
  )
  return (
    <Dialog title={t('branches.checkout.title', { ref: req.ref })} ignoreBackdropClick onClose={close} actions={<>
      <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={busy}
              onClick={() => { if (needsCheckoutConfirm(mode)) setConfirm(true); else void go() }}>{t('branches.checkout.checkout')}</Button></>}>
      <Text block>{t('branches.checkout.localChanges')}</Text>
      <RadioGroup value={mode} disabled={busy} onChange={(_, d) => setMode(d.value as LocalChangesMode)}>
        <Radio value="keep" label={t('branches.checkout.keep')} />
        <Radio value="merge" label={t('branches.checkout.merge')} />
        <Radio value="stash" label={t('branches.checkout.stash')} />
        {mode === 'stash' && (
          <Checkbox style={{ marginLeft: 24 }} label={t('branches.checkout.applyStash')} checked={popStash} disabled={busy}
                    onChange={(_, d) => setPopStash(!!d.checked)} />)}
        <Radio value="reset" label={t('branches.checkout.reset')} />
      </RadioGroup>
    </Dialog>
  )
}
