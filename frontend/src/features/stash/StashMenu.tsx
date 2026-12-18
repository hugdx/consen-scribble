import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Input, Text, Tooltip } from '@fluentui/react-components'
import { ArchiveRegular, ArchiveArrowBackRegular, ArrowExportUpRegular, DeleteRegular, AddRegular, RenameRegular, BranchRegular, DeleteDismissRegular } from '@fluentui/react-icons'
import { api, errorMessage, type CommitDetail, type OpResult, type Stash, type StashOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { CommitDiff } from '../history/CommitDetails'
import { keyName, useCommand } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { askResolveConflicts } from '../conflicts/conflictsStore'
import './stash.css'

/** Shared stash actions (toolbar menu, keyboard shortcuts, dialogs). */
function useStashActions() {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const report = useCallback((res: OpResult | undefined, ok: string) => {
    if (!res) return
    if (res.success) notify(ok)
    else if (res.conflicts?.length) { notify(t('stash.conflicted', { n: res.conflicts.length }), 'error'); askResolveConflicts() }
    else notify(res.output || t('stash.failed'), 'error')
  }, [notify, t])
  return {
    stash: (opts: StashOptions, ok?: string) => run(async () => { await api.stashSave(opts); notify(ok ?? (opts.staged ? t('stash.stagedStashed') : t('stash.stashed'))) }),
    pop: async (index = 0, restoreIndex = false) => report(await run(() => api.stashApply(index, true, restoreIndex)), t('stash.popped', { ref: `stash@{${index}}` })),
    apply: async (index: number, restoreIndex = false) => report(await run(() => api.stashApply(index, false, restoreIndex)), t('stash.applied', { ref: `stash@{${index}}` })),
    drop: (index: number) => run(async () => { await api.stashDrop(index); notify(t('stash.dropped', { ref: `stash@{${index}}` })) }),
    clear: () => run(async () => { await api.stashClear(); notify(t('stash.cleared')) }),
    rename: (s: Stash, message: string) => run(async () => { await api.stashRename(s.index, message); notify(t('stash.renamed', { ref: s.ref })) }),
    branch: async (s: Stash, name: string) => report(await run(() => api.stashBranch(s.index, name)), t('stash.branchCreated', { name, ref: s.ref })),
  }
}

/**
 * "Stash" button (next to the History / Commit tabs): opens the stash
 * manager, where stashes are created, applied, popped and dropped. The
 * Git Extensions shortcuts still stash / pop directly.
 */
export function StashMenu() {
  const { t } = useTranslation()
  const act = useStashActions()
  const [open, setOpen] = useState(false)

  useCommand('stash', () => void act.stash({ message: '', includeUntracked: true, keepIndex: false, staged: false, paths: [] }))
  useCommand('stashStaged', () => void act.stash({ message: '', includeUntracked: false, keepIndex: false, staged: true, paths: [] }))
  useCommand('stashPop', () => void act.pop())
  useCommand('manageStashes', () => setOpen(true)) // the command line's `stash`

  return (
    <>
      <Tooltip content={t('stash.tooltip')} relationship="label">
        <Button appearance="subtle" icon={<ArchiveRegular />} onClick={() => setOpen(true)} />
      </Tooltip>
      {open && <ManageStashesDialog onClose={() => setOpen(false)} />}
    </>
  )
}

/** Stash the working tree changes: message, staged only, untracked files. */
function CreateStashForm() {
  const { t } = useTranslation()
  const { status } = useRepo()
  const act = useStashActions()
  const [msg, setMsg] = useState('')
  const [untracked, setUntracked] = useState(true)
  const [stagedOnly, setStagedOnly] = useState(false)
  const [keepIndex, setKeepIndex] = useState(false)
  const staged = status?.staged.length ?? 0
  const changes = staged + (status?.unstaged.length ?? 0)
  const can = stagedOnly ? staged > 0 : changes > 0
  const submit = async () => {
    if (!can) return
    await act.stash({ message: msg.trim(), includeUntracked: untracked && !stagedOnly, keepIndex: keepIndex && !stagedOnly, staged: stagedOnly, paths: [] })
    setMsg('')
  }
  return (
    <div className="stash-create">
      <Input className="stash-create-msg" value={msg} placeholder={t('stash.messageOptional')} onChange={(_, d) => setMsg(d.value)}
             onKeyDown={e => e.key === 'Enter' && void submit()} />
      <Checkbox label={t('stash.onlyStaged')} checked={stagedOnly} onChange={(_, d) => setStagedOnly(!!d.checked)} />
      <Checkbox label={t('stash.includeUntracked')} disabled={stagedOnly} checked={untracked && !stagedOnly}
                onChange={(_, d) => setUntracked(!!d.checked)} />
      <Checkbox label={t('stash.keepIndex')} disabled={stagedOnly} checked={keepIndex && !stagedOnly}
                onChange={(_, d) => setKeepIndex(!!d.checked)} />
      <Tooltip content={can ? t('stash.canTip') : stagedOnly ? t('stash.nothingStaged') : t('stash.noChanges')} relationship="description">
        <Button appearance="primary" icon={<AddRegular />} disabled={!can} onClick={() => void submit()}>{t('stash.stashChanges')}</Button>
      </Tooltip>
    </div>
  )
}

/** Stash manager: create a stash; list the stashes with their changes and apply, pop or drop one. */
export function ManageStashesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { revision, notify } = useRepo()
  const act = useStashActions()
  const [stashes, setStashes] = useState<Stash[] | null>(null)
  const [sel, setSel] = useState(0)
  const [detail, setDetail] = useState<CommitDetail | null>(null)
  const [confirmDrop, setConfirmDrop] = useState(false)
  const [confirmClear, setConfirmClear] = useState(false)
  const askDrop = useConfirm('dropStash')
  const askClear = useConfirm('clearStashes')
  const dontAskDrop = useDontAskAgain('dropStash', confirmDrop)
  const dontAskClear = useDontAskAgain('clearStashes', confirmClear)
  const [restoreIndex, setRestoreIndex] = useState(false)
  const [sub, setSub] = useState<{ kind: 'rename' | 'branch'; stash: Stash } | null>(null)
  const [listW, setListW, listInit] = useSplitSize('layout.stashListWidth', 280)

  const [reload, setReload] = useState(0)
  useEffect(() => {
    api.listStashes().then(s => { setStashes(s ?? []); setSel(i => Math.min(i, Math.max(0, (s ?? []).length - 1))) })
      .catch(e => notify(errorMessage(e), 'error'))
  }, [revision, notify, reload])

  // Git Extensions' FormStash keys: Ctrl+N / Ctrl+P next / previous stash, F5 refresh.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const k = keyName(e)
      const n = stashes?.length ?? 0
      if (k === 'Ctrl+N' || k === 'Ctrl+P') {
        e.preventDefault()
        setSel(i => Math.max(0, Math.min(n - 1, i + (k === 'Ctrl+N' ? 1 : -1)))); setConfirmDrop(false)
      } else if (k === 'F5') { e.preventDefault(); e.stopPropagation(); setReload(r => r + 1) }
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [stashes])

  const cur = stashes?.[sel]
  useEffect(() => {
    setDetail(null)
    if (!cur) return
    let live = true
    api.getCommitDetail(cur.hash).then(d => live && setDetail(d)).catch(e => live && notify(errorMessage(e), 'error'))
    return () => { live = false }
  }, [cur?.hash, notify])

  return (
    <Dialog title={t('stash.manageTitle')} xwide onClose={onClose} actions={<>
      {confirmClear ? <>
        <Text>{t('stash.clearConfirm', { n: stashes?.length ?? 0 })}</Text>
        <Button onClick={() => setConfirmClear(false)}>{t('common.cancel')}</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { dontAskClear.commit(); setConfirmClear(false); void act.clear() }}>{t('stash.clearAll')}</Button>
        {dontAskClear.checkbox}
      </> : confirmDrop && cur ? <>
        <Text>{t('stash.dropConfirm', { ref: cur.ref })}</Text>
        <Button onClick={() => setConfirmDrop(false)}>{t('common.cancel')}</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { dontAskDrop.commit(); setConfirmDrop(false); void act.drop(cur.index) }}>{t('stash.drop')}</Button>
        {dontAskDrop.checkbox}
      </> : <>
        <Checkbox label={t('stash.restoreIndex')} checked={restoreIndex} onChange={(_, d) => setRestoreIndex(!!d.checked)} />
        <Button icon={<RenameRegular />} disabled={!cur} onClick={() => cur && setSub({ kind: 'rename', stash: cur })}>{t('stash.rename')}</Button>
        <Button icon={<BranchRegular />} disabled={!cur} onClick={() => cur && setSub({ kind: 'branch', stash: cur })}>{t('stash.createBranch')}</Button>
        <Button icon={<DeleteDismissRegular />} className="stash-danger-text" disabled={!stashes?.length} onClick={() => askClear(() => setConfirmClear(true), () => { void act.clear() })}>{t('stash.clearAllEllipsis')}</Button>
        <span className="spacer" />
        <Button icon={<DeleteRegular />} disabled={!cur} onClick={() => { if (cur) askDrop(() => setConfirmDrop(true), () => { void act.drop(cur.index) }) }}>{t('stash.drop')}</Button>
        <Button icon={<ArchiveArrowBackRegular />} disabled={!cur} onClick={() => cur && void act.apply(cur.index, restoreIndex)}>{t('stash.apply')}</Button>
        <Button icon={<ArrowExportUpRegular />} appearance="primary" disabled={!cur} onClick={() => cur && void act.pop(cur.index, restoreIndex)}>{t('stash.pop')}</Button>
        <Button onClick={onClose}>{t('common.close')}</Button>
      </>}
    </>}>
      <CreateStashForm />
      {sub?.kind === 'rename' && <TextPromptDialog title={t('stash.renameTitle', { ref: sub.stash.ref })} label={t('stash.messageLabel')} okLabel={t('stash.renameOk')}
        initial={sub.stash.message.replace(/^(WIP on|On) [^:]*: /, '')} onClose={() => setSub(null)} onOk={text => void act.rename(sub.stash, text)} />}
      {sub?.kind === 'branch' && <TextPromptDialog title={t('stash.branchTitle', { ref: sub.stash.ref })} label={t('stash.branchName')} okLabel={t('stash.createOk')}
        initial="" onClose={() => setSub(null)} onOk={n => void act.branch(sub.stash, n)} />}
      <div className="stash-manage">
        <div className="stash-list" style={{ width: listW }}>
          {stashes?.length === 0 && <div className="muted stash-empty">{t('stash.none')}</div>}
          {stashes?.map((s, i) => (
            <div key={s.ref} className={`stash-item${i === sel ? ' selected' : ''}`} onClick={() => { setSel(i); setConfirmDrop(false) }}>
              <div className="stash-ref">{s.ref} <span className="muted">· {new Date(s.date * 1000).toLocaleString()}</span></div>
              <div className="stash-msg" title={s.message}>{s.message}</div>
            </div>
          ))}
        </div>
        <Splitter dir="col" size={listW} onChange={setListW} initial={listInit} min={180} minRest={320} />
        <div className="stash-changes">
          {cur && detail ? <CommitDiff source={{ kind: 'commit', hash: cur.hash, parents: detail.commit.parents ?? [], parent: 0 }} files={detail.files ?? []} /> : <div className="muted stash-empty">{cur ? t('common.loading') : ''}</div>}
        </div>
      </div>
    </Dialog>
  )
}

/** Small dialog with one text input (stash rename, branch name). */
function TextPromptDialog({ title, label, initial, okLabel, onOk, onClose }: {
  title: string; label: string; initial: string; okLabel: string; onOk: (text: string) => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const [text, setText] = useState(initial)
  const ok = () => { const v = text.trim(); if (!v) return; onClose(); onOk(v) }
  return (
    <Dialog title={title} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!text.trim()} onClick={ok}>{okLabel}</Button>
    </>}>
      <Input autoFocus value={text} placeholder={label} aria-label={label} onChange={(_, d) => setText(d.value)}
             onKeyDown={e => e.key === 'Enter' && ok()} style={{ width: '100%' }} />
    </Dialog>
  )
}

/** Stash only the chosen files (from the Commit tab's file menu). */
export function StashFilesDialog({ paths, includeUntracked, onClose }: { paths: string[]; includeUntracked: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const act = useStashActions()
  const [msg, setMsg] = useState('')
  const submit = () => {
    onClose()
    void act.stash({ message: msg.trim(), includeUntracked, keepIndex: false, staged: false, paths }, t('stash.filesStashed', { n: paths.length }))
  }
  return (
    <Dialog title={t('stash.filesTitle')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" icon={<ArchiveRegular />} onClick={submit}>{t('stash.filesOk')}</Button>
    </>}>
      <Input autoFocus value={msg} placeholder={t('stash.messageOptional')} aria-label={t('stash.messageOptional')} onChange={(_, d) => setMsg(d.value)}
             onKeyDown={e => e.key === 'Enter' && submit()} style={{ width: '100%' }} />
      <Text block>{t('stash.filesCount', { n: paths.length })}</Text>
    </Dialog>
  )
}
