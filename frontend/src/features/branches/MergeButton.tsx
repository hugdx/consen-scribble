import { useState } from 'react'
import { Button, Tooltip } from '@fluentui/react-components'
import { MergeRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import { MergeDialog } from '../../components/MergeDialog'
import { useRepo } from '../../state/repo'
import { useOp } from './useOp'
import { mergeOutcome } from './opOutcome'
import { useCommand } from '../../state/hotkeys'

/** Toolbar "Merge…" (Git Extensions' Commands › Merge branches…). */
export function MergeButton() {
  const { status } = useRepo()
  const op = useOp()
  const [open, setOpen] = useState(false)
  const busy = !!status && status.state !== 'normal'
  useCommand('merge', busy ? null : () => setOpen(true))
  return <>
    <Tooltip content={busy ? 'Finish or abort the operation in progress first' : 'Merge branches… (Ctrl+M)'} relationship="description">
      <Button appearance="subtle" icon={<MergeRegular />} aria-label="Merge branches…" disabled={busy} onClick={() => setOpen(true)} />
    </Tooltip>
    {open && <MergeDialog branch="" current={status?.detached ? undefined : status?.branch} onClose={() => setOpen(false)}
      onSubmit={async o => {
        setOpen(false)
        await op(() => api.merge(o), `Merge ${o.branch}`, res => mergeOutcome(res, o.branch, o.noCommit || o.squash))
      }} />}
  </>
}
