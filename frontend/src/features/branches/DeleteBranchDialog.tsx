import { useState } from 'react'
import { Button, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useRepo } from '../../state/repo'
import './branches.css'

/**
 * Confirms and deletes one branch. A local branch is deleted with
 * `git branch -d`; when git refuses because it is not fully merged the dialog
 * offers "Force delete" (-D). A remote branch ("origin/x") is deleted on the
 * server with `git push origin --delete x`, in a progress dialog because the
 * push may ask for credentials.
 */
export function DeleteBranchDialog({ name, remote, onClose }: { name: string; remote: boolean; onClose: () => void }) {
  const { refresh, notify } = useRepo()
  const [unmerged, setUnmerged] = useState('')
  const [busy, setBusy] = useState(false)
  const [pushing, setPushing] = useState(false)

  if (pushing) {
    return <ProgressDialog title="Delete remote branch" start={id => api.deleteRemoteBranches(id, [name])}
                           onSuccess={() => notify(`Deleted remote branch ${name}`)} onClose={onClose} />
  }

  const deleteLocal = async () => {
    const force = !!unmerged
    setBusy(true)
    try {
      await api.deleteBranch(name, force)
      notify(`Deleted branch ${name}`)
      onClose()
    } catch (e) {
      const msg = errorMessage(e)
      if (!force && /not fully merged/i.test(msg)) setUnmerged(msg)
      else { notify(msg, 'error'); onClose() }
    } finally {
      setBusy(false)
      refresh()
    }
  }

  return (
    <Dialog title={remote ? 'Delete remote branch' : 'Delete branch'} onClose={busy ? () => {} : onClose}
      actions={<>
        <Button onClick={onClose} disabled={busy}>Cancel</Button>
        <Button appearance="primary" className="branches-danger-btn" disabled={busy}
                onClick={() => remote ? setPushing(true) : void deleteLocal()}>
          {unmerged ? 'Force delete' : 'Delete'}
        </Button>
      </>}>
      {remote
        ? <div>Delete <b>{name}</b> on the remote server? Everyone using that remote loses this branch.</div>
        : <div>Delete local branch <b>{name}</b>?</div>}
      {unmerged && (
        <MessageBar intent="warning"><MessageBarBody>
          The branch is not fully merged. Force delete will lose its unmerged commits.
        </MessageBarBody></MessageBar>
      )}
    </Dialog>
  )
}
