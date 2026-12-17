import { useState } from 'react'
import { Button, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api, type ResetMode } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useConfirmFresh, useDontAskAgain } from '../../state/useConfirm'
import { useCheckout } from '../branches/checkoutStore'

const RESET_MODES = [
  ['soft', '— keep index and working tree'],
  ['mixed', '— keep working tree, reset index'],
  ['hard', '— discard all changes'],
  ['merge', '— reset index and files that differ, keep other unstaged changes (staged changes are lost)'],
  ['keep', '— keep local changes; refuse if a changed file differs between HEAD and the target'],
] as const satisfies readonly (readonly [ResetMode, string])[]

export function ResetDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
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
    <Dialog title={`Reset current branch to ${hash.slice(0, 7)}`} onClose={close} actions={confirm ? <>
      <Button onClick={() => setConfirm(false)}>Back</Button>
      <Button appearance="primary" className="btn-danger" onClick={() => { dontAsk.commit(); doReset() }}>Discard changes and reset</Button></> : <>
      <Button onClick={close}>Cancel</Button>
      <Button appearance="primary" className={destructive ? 'btn-danger' : undefined}
              onClick={submit}>Reset</Button></>}>
      {confirm ? <>
        <Text block>{mode === 'merge'
          ? 'A merge reset discards staged changes. This cannot be undone. Continue?'
          : 'A hard reset discards all uncommitted changes in the working tree. This cannot be undone. Continue?'}</Text>
        {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
      </> : (
        <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as ResetMode)}>
          {RESET_MODES.map(([m, caption]) => (
            <Radio key={m} value={m} label={<><b>{m}</b> <span className="muted">{caption}</span></>} />
          ))}
        </RadioGroup>
      )}
    </Dialog>
  )
}

/** Checks out a commit at once, with the toast the dialog gives. */
function useCheckoutDetached(): (hash: string) => void {
  const { notify } = useRepo()
  const checkout = useCheckout()
  return (hash: string) => checkout(hash, () => notify(`HEAD is now at ${hash.slice(0, 7)} (detached)`))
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
  const checkout = useCheckoutDetached()
  const dontAsk = useDontAskAgain('checkoutCommit')
  return (
    <Dialog title="Checkout this commit" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={() => { dontAsk.commit(); onClose(); checkout(hash) }}>Checkout</Button></>}>
      <Text block>Check out commit <code>{hash.slice(0, 10)}</code>?</Text>
      <Text block className="muted">HEAD will be detached: new commits will not belong to any branch unless you create one (Ctrl+B).</Text>
      {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
    </Dialog>
  )
}
