import { useEffect, useRef, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Button, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import './branches.css'

/**
 * Opener for the menus: `open(name, remote, autoStart)` shows the dialog, or with `autoStart` (the user switched
 * the confirmation off) the dialog deletes at once. `ask` runs in the click handler, so a skipped confirm starts once.
 */
export function useDeleteBranchOpener(open: (name: string, remote: boolean, autoStart: boolean) => void): (name: string, remote: boolean) => void {
  const askLocal = useConfirm('deleteBranch')
  const askRemote = useConfirm('deleteRemoteBranch')
  return (name, remote) => (remote ? askRemote : askLocal)(() => open(name, remote, false), () => open(name, remote, true))
}

/**
 * Confirms and deletes one branch. A local branch is deleted with
 * `git branch -d`; when git refuses because it is not fully merged the dialog
 * offers "Force delete" (-D), or forces at once when that confirmation is switched off. A remote branch ("origin/x") is deleted on the
 * server with `git push origin --delete x`, in a progress dialog because the
 * push may ask for credentials.
 * `autoStart`: the confirmation was skipped; the local delete starts on mount and the dialog body shows only
 * once git refuses as unmerged. A remote delete goes straight to the progress dialog.
 */
export function DeleteBranchDialog({ name, remote, autoStart, onClose }: { name: string; remote: boolean; autoStart?: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const [unmerged, setUnmerged] = useState('')
  const [busy, setBusy] = useState(!!autoStart && !remote)
  const [pushing, setPushing] = useState(!!autoStart && remote)
  const askForce = useConfirm('forceDeleteBranch')
  const dontAskLocal = useDontAskAgain('deleteBranch')
  const dontAskRemote = useDontAskAgain('deleteRemoteBranch')
  const dontAskForce = useDontAskAgain('forceDeleteBranch')
  const started = useRef(false)

  useEffect(() => {
    if (!autoStart || remote) return
    if (started.current) return // StrictMode runs mount effects twice
    started.current = true
    void deleteLocal()
  }, [])

  if (pushing) {
    return <ProgressDialog title={t('branches.deleteBranch.remoteTitle')} start={id => api.deleteRemoteBranches(id, [name])}
                           onSuccess={() => notify(t('branches.deleteBranch.remoteDeleted', { name }))} onClose={onClose} />
  }

  async function deleteLocal(force = !!unmerged) {
    setBusy(true)
    let handedOff = false // the forced delete runs on its own busy / refresh
    try {
      await api.deleteBranch(name, force)
      notify(t('branches.deleteBranch.deleted', { name }))
      onClose()
    } catch (e) {
      const msg = errorMessage(e)
      if (!force && /not fully merged/i.test(msg)) askForce(() => setUnmerged(msg), () => { handedOff = true; void deleteLocal(true) })
      else { notify(msg, 'error'); onClose() }
    } finally {
      if (!handedOff) { setBusy(false); refresh() }
    }
  }

  // Skipped confirm: nothing to show until git refuses the delete as unmerged.
  if (autoStart && !remote && !unmerged) return null

  const dontAsk = remote ? dontAskRemote : unmerged ? dontAskForce : dontAskLocal
  return (
    <Dialog title={remote ? t('branches.deleteBranch.remoteTitle') : t('branches.deleteBranch.title')} onClose={busy ? () => {} : onClose}
      actions={<>
        <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
        <Button appearance="primary" className="branches-danger-btn" disabled={busy}
                onClick={() => { dontAsk.commit(); if (remote) setPushing(true); else void deleteLocal() }}>
          {unmerged ? t('branches.deleteBranch.forceDelete') : t('branches.deleteBranch.delete')}
        </Button>
      </>}>
      {remote
        ? <div><Trans i18nKey="branches.deleteBranch.remoteConfirm" values={{ name }} components={[<b key="name" />]} /></div>
        : <div><Trans i18nKey="branches.deleteBranch.localConfirm" values={{ name }} components={[<b key="name" />]} /></div>}
      {unmerged && (
        <MessageBar intent="warning"><MessageBarBody>
          {t('branches.deleteBranch.unmergedWarning')}
        </MessageBarBody></MessageBar>
      )}
      {dontAsk.checkbox && <div style={{ marginTop: 10 }}>{dontAsk.checkbox}</div>}
    </Dialog>
  )
}
