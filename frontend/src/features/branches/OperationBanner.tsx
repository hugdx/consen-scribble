import { useState } from 'react'
import {
  Button, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle, Spinner, Tooltip,
} from '@fluentui/react-components'
import { ArrowSyncRegular, DismissCircleRegular, NextRegular, PlayRegular, WarningRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { askResolveConflicts, openResolveConflicts } from '../conflicts/conflictsStore'
import './branches.css'

const TITLES: Record<string, string> = {
  merging: 'Merge in progress',
  rebasing: 'Rebase in progress',
  'cherry-picking': 'Cherry-pick in progress',
  reverting: 'Revert in progress',
}

export function OperationBanner() {
  const { status, run, refresh, notify } = useRepo()
  const [confirmAbort, setConfirmAbort] = useState(false)
  const [busy, setBusy] = useState(false)
  const [lastConflicts, setLastConflicts] = useState<string[] | null>(null)

  if (!status) return null
  const state = status.state
  const conflicts = status.conflicts?.length ?? 0
  // Conflicts without an operation in progress (e.g. after a stash apply): only offer to resolve them.
  if (state === 'normal') {
    if (conflicts === 0) return null
    return (
      <MessageBar intent="warning" layout="singleline" className="branches-banner">
        <MessageBarBody>
          <MessageBarTitle>There are unresolved merge conflicts!</MessageBarTitle>
          {conflicts} conflicted file(s)
        </MessageBarBody>
        <MessageBarActions>
          <Button size="small" appearance="primary" icon={<WarningRegular />} onClick={openResolveConflicts}>Resolve conflicts…</Button>
        </MessageBarActions>
      </MessageBar>
    )
  }

  const handle = async (fn: () => Promise<{ success: boolean; conflicts: string[]; output: string }>, doneText: string) => {
    setBusy(true)
    try {
      const res = await run(fn)
      if (!res) return
      if (res.success) { setLastConflicts(null); notify(doneText) }
      else {
        setLastConflicts(res.conflicts)
        if (res.conflicts.length > 0) askResolveConflicts()
        notify(res.conflicts.length > 0
          ? `${res.conflicts.length} conflicted file(s) remain. Resolve them, stage, then Continue.`
          : (res.output || 'Operation did not complete'), 'error')
      }
    } finally { setBusy(false) }
  }

  const abort = async () => {
    setConfirmAbort(false)
    setBusy(true)
    try { await run(() => api.abortOperation()); setLastConflicts(null) } finally { setBusy(false) }
  }

  return (
    <MessageBar intent="warning" layout="singleline" className={`branches-banner ${state}`}>
      <MessageBarBody>
        <MessageBarTitle>{TITLES[state] ?? 'Operation in progress'}</MessageBarTitle>
        {conflicts > 0 ? `${conflicts} conflicted file(s)` : 'no conflicts — ready to continue'}
        {lastConflicts && lastConflicts.length > 0 && conflicts === 0 ? ` (${lastConflicts.length} reported)` : ''}
      </MessageBarBody>
      <MessageBarActions>
        {busy && <Spinner size="tiny" />}
        {conflicts > 0 && (
          <Button size="small" appearance="primary" icon={<WarningRegular />} disabled={busy} onClick={openResolveConflicts}>Resolve conflicts…</Button>
        )}
        <Button size="small" appearance={conflicts > 0 ? 'secondary' : 'primary'} icon={<PlayRegular />} disabled={busy}
                onClick={() => handle(() => api.continueOperation(), 'Operation continued')}>Continue</Button>
        {state !== 'merging' && (
          <Button size="small" icon={<NextRegular />} disabled={busy} onClick={() => handle(() => api.skipOperation(), 'Skipped')}>Skip</Button>
        )}
        <Button size="small" icon={<DismissCircleRegular />} className="branches-danger-text" disabled={busy}
                onClick={() => setConfirmAbort(true)}>Abort</Button>
        <Tooltip content="Refresh" relationship="label">
          <Button size="small" appearance="subtle" icon={<ArrowSyncRegular />} onClick={refresh} />
        </Tooltip>
      </MessageBarActions>
      {confirmAbort && (
        <Dialog title="Abort operation" onClose={() => setConfirmAbort(false)}
          actions={<>
            <Button onClick={() => setConfirmAbort(false)}>Cancel</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={abort}>Abort</Button>
          </>}>
          <div>{TITLES[state]}. Aborting discards the work done so far by this operation. Continue?</div>
        </Dialog>
      )}
    </MessageBar>
  )
}
