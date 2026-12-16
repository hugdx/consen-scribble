import { useState } from 'react'
import { Button, Checkbox, Field, Textarea } from '@fluentui/react-components'
import type { MergeOptions } from '../api/types'
import { Dialog } from './Dialog'

/** Merge options dialog: merges `branch` (a branch name or commit) into the current branch. */
export function MergeDialog({ branch, label, current, onSubmit, onClose }: {
  branch: string
  /** Display text for what is merged; defaults to branch. */
  label?: string
  current?: string
  onSubmit: (o: MergeOptions) => void
  onClose: () => void
}) {
  const [noFF, setNoFF] = useState(false)
  const [squash, setSquash] = useState(false)
  const [message, setMessage] = useState('')
  return (
    <Dialog title="Merge" onClose={onClose}
      actions={<><Button onClick={onClose}>Cancel</Button><Button appearance="primary" onClick={() => onSubmit({ branch, noFF, squash, message })}>Merge</Button></>}>
      <div>Merge <b>{label ?? branch}</b> into <b>{current || 'HEAD'}</b></div>
      <Checkbox checked={noFF} disabled={squash} onChange={(_, d) => setNoFF(!!d.checked)} label="Always create a merge commit (--no-ff)" />
      <Checkbox checked={squash} onChange={(_, d) => { const c = !!d.checked; setSquash(c); if (c) setNoFF(false) }} label="Squash (--squash)" />
      <Field label="Message (optional)">
        <Textarea rows={3} value={message} onChange={(_, d) => setMessage(d.value)} />
      </Field>
    </Dialog>
  )
}
