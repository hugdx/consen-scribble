import { useState } from 'react'
import { Button, Tooltip } from '@fluentui/react-components'
import { MergeRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import { MergeDialog } from '../../components/MergeDialog'
import { useRepo } from '../../state/repo'
import { askResolveConflicts } from '../conflicts/conflictsStore'
import { useCommand } from '../../state/hotkeys'

/** Toolbar "Merge…" (Git Extensions' Commands › Merge branches…). */
export function MergeButton() {
  const { status, run, notify } = useRepo()
  const [open, setOpen] = useState(false)
  const busy = !!status && status.state !== 'normal'
  useCommand('merge', busy ? null : () => setOpen(true))
  return <>
    <Tooltip content={busy ? 'Finish or abort the operation in progress first' : 'Merge a branch into the current branch (Ctrl+M)'} relationship="description">
      <Button appearance="subtle" icon={<MergeRegular />} disabled={busy} onClick={() => setOpen(true)}>Merge…</Button>
    </Tooltip>
    {open && <MergeDialog branch="" current={status?.detached ? undefined : status?.branch} onClose={() => setOpen(false)}
      onSubmit={async o => {
        setOpen(false)
        const res = await run(() => api.merge(o))
        if (!res) return
        if (res.success) notify(o.noCommit || o.squash ? `Merged ${o.branch} (not committed yet: commit in the Commit tab)` : `Merged ${o.branch}`)
        else if (res.conflicts.length) { notify(`Merge stopped with conflicts in ${res.conflicts.length} file(s)`, 'error'); askResolveConflicts() }
        else notify(res.output || 'Merge failed', 'error')
      }} />}
  </>
}
