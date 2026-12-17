import { useState } from 'react'
import { Button, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api, type ResetMode } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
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
  const doReset = () => { onClose(); run(() => api.resetTo(hash, mode)) }
  return (
    <Dialog title={`Reset current branch to ${hash.slice(0, 7)}`} onClose={onClose} actions={confirm ? <>
      <Button onClick={() => setConfirm(false)}>Back</Button>
      <Button appearance="primary" className="btn-danger" onClick={doReset}>Discard changes and reset</Button></> : <>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" className={destructive ? 'btn-danger' : undefined}
              onClick={() => destructive ? setConfirm(true) : doReset()}>Reset</Button></>}>
      {confirm ? <Text>{mode === 'merge'
        ? 'A merge reset discards staged changes. This cannot be undone. Continue?'
        : 'A hard reset discards all uncommitted changes in the working tree. This cannot be undone. Continue?'}</Text> : (
        <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as ResetMode)}>
          {RESET_MODES.map(([m, caption]) => (
            <Radio key={m} value={m} label={<><b>{m}</b> <span className="muted">{caption}</span></>} />
          ))}
        </RadioGroup>
      )}
    </Dialog>
  )
}

/** Confirm, then check out a commit (detached HEAD); the same flow for the graph and the reflog. */
export function CheckoutCommitDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { notify } = useRepo()
  const checkout = useCheckout()
  return (
    <Dialog title="Checkout this commit" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={() => { onClose(); checkout(hash, () => notify(`HEAD is now at ${hash.slice(0, 7)} (detached)`)) }}>Checkout</Button></>}>
      <Text block>Check out commit <code>{hash.slice(0, 10)}</code>?</Text>
      <Text block className="muted">HEAD will be detached: new commits will not belong to any branch unless you create one (Ctrl+B).</Text>
    </Dialog>
  )
}
