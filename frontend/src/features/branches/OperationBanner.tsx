import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Button, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle, Spinner, Tooltip,
} from '@fluentui/react-components'
import { ArrowSyncRegular, DismissCircleRegular, DocumentTextRegular, NextRegular, PlayRegular, WarningRegular } from '@fluentui/react-icons'
import { api, type OpResult } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirmFresh, useDontAskAgain } from '../../state/useConfirm'
import { openResolveConflicts } from '../conflicts/conflictsStore'
import { useOp } from './useOp'
import { opOutcome } from './opOutcome'
import { FIXUP_KEPT_NOTE, abortNote, abortText, operationDetail, operationTitle } from './operationText'
import { ViewPatchDialog } from '../patch/ViewPatchDialog'
import { runCommand } from '../../state/hotkeys'
import './branches.css'

// English: opOutcome builds an English sentence
const OP_NAMES: Record<string, string> = { merging: 'Merge', rebasing: 'Rebase', 'cherry-picking': 'Cherry-pick', reverting: 'Revert', applying: 'Apply patches' }

export function OperationBanner() {
  const { t } = useTranslation()
  const { status, run, refresh, notify } = useRepo()
  const op = useOp()
  const [confirmAbort, setConfirmAbort] = useState(false)
  const [busy, setBusy] = useState(false)
  const [viewPatch, setViewPatch] = useState(false)
  const [lastConflicts, setLastConflicts] = useState<string[] | null>(null)
  const [askAbort] = useConfirmFresh('abortOperation')
  const dontAskAbort = useDontAskAgain('abortOperation', confirmAbort)

  if (!status) return null
  const state = status.state
  const conflicts = status.conflicts?.length ?? 0
  // Conflicts without an operation in progress (e.g. after a stash apply): only offer to resolve them.
  if (state === 'normal') {
    if (conflicts === 0) return null
    return (
      <MessageBar intent="warning" layout="singleline" className="branches-banner">
        <MessageBarBody>
          <MessageBarTitle>{t('branches.banner.unresolved')}</MessageBarTitle>
          {t('branches.banner.conflictedFiles', { n: conflicts })}
        </MessageBarBody>
        <MessageBarActions>
          <Button size="small" appearance="primary" icon={<WarningRegular />} onClick={openResolveConflicts}>{t('branches.banner.resolve')}</Button>
        </MessageBarActions>
      </MessageBar>
    )
  }

  const opName = OP_NAMES[state] ?? 'Operation' // English: opOutcome builds an English sentence
  const handle = async (fn: () => Promise<OpResult>) => {
    setBusy(true)
    try {
      const res = await op(fn, opName, r => {
        const o = opOutcome(r, opName)
        return o.kind === 'conflicts' && r.inProgress ? { ...o, text: t('branches.banner.resolveThen', { text: o.text }) } : o
      })
      if (res) setLastConflicts(res.conflicts.length === 0 && res.success ? null : res.conflicts)
    } finally { setBusy(false) }
  }

  const abort = async () => {
    setConfirmAbort(false)
    setBusy(true)
    try {
      const done = await run(async () => { await api.abortOperation(); return true })
      setLastConflicts(null)
      if (done && state === 'rebasing') {
        // An aborted "amend an older commit" leaves its fixup! commit at HEAD.
        try {
          const d = await api.getCommitDetail(await api.resolveCommit('HEAD'))
          const note = abortNote(state, d.commit.subject)
          if (note) notify(note, 'info')
        } catch { /* the note is only a courtesy */ }
      }
    } finally { setBusy(false) }
  }

  return (
    <MessageBar intent="warning" layout="singleline" className={`branches-banner ${state}`}>
      <MessageBarBody>
        <MessageBarTitle>{operationTitle(status.operation)}</MessageBarTitle>
        {operationDetail(status.operation, conflicts)}
        {lastConflicts && lastConflicts.length > 0 && conflicts === 0 ? ` (${t('branches.banner.reported', { n: lastConflicts.length })})` : ''}
      </MessageBarBody>
      <MessageBarActions>
        {busy && <Spinner size="tiny" />}
        {conflicts > 0 && (
          <Button size="small" appearance="primary" icon={<WarningRegular />} disabled={busy} onClick={openResolveConflicts}>{t('branches.banner.resolve')}</Button>
        )}
        <Button size="small" appearance={conflicts > 0 ? 'secondary' : 'primary'} icon={<PlayRegular />} disabled={busy}
                onClick={() => handle(() => api.continueOperation())}>{t('branches.banner.continue')}</Button>
        {state !== 'merging' && (
          <Button size="small" icon={<NextRegular />} disabled={busy} onClick={() => handle(() => api.skipOperation())}>{t('branches.banner.skip')}</Button>
        )}
        {status.operation.stopped === 'edit' && (
          <Button size="small" appearance="subtle" disabled={busy} onClick={() => runCommand('commit')}>{t('branches.banner.openCommit')}</Button>
        )}
        {state === 'applying' && (
          <Button size="small" appearance="subtle" icon={<DocumentTextRegular />} disabled={busy} onClick={() => setViewPatch(true)}>{t('branches.banner.viewPatch')}</Button>
        )}
        <Button size="small" icon={<DismissCircleRegular />} className="branches-danger-text" disabled={busy}
                onClick={() => askAbort(() => setConfirmAbort(true), () => { void abort() })}>{t('branches.banner.abort')}</Button>
        <Tooltip content={t('branches.banner.refresh')} relationship="label">
          <Button size="small" appearance="subtle" icon={<ArrowSyncRegular />} onClick={refresh} />
        </Tooltip>
      </MessageBarActions>
      {confirmAbort && (
        <Dialog title={t('branches.banner.abortTitle')} onClose={() => setConfirmAbort(false)}
          actions={<>
            <Button onClick={() => setConfirmAbort(false)}>{t('common.cancel')}</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={() => { dontAskAbort.commit(); void abort() }}>{t('branches.banner.abort')}</Button>
          </>}>
          <div>
            {operationTitle(status.operation)}. {abortText(state)} {t('branches.banner.continueQ')}
            {state === 'rebasing' && ` ${FIXUP_KEPT_NOTE}`}
          </div>
          {dontAskAbort.checkbox && <div style={{ marginTop: 10 }}>{dontAskAbort.checkbox}</div>}
        </Dialog>
      )}
      {viewPatch && <ViewPatchDialog source={{ kind: 'current' }} onClose={() => setViewPatch(false)} />}
    </MessageBar>
  )
}
