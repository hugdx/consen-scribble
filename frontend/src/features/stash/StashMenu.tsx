import { useCallback, useEffect, useState } from 'react'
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
  const { run, notify } = useRepo()
  const report = useCallback((res: OpResult | undefined, ok: string) => {
    if (!res) return
    if (res.success) notify(ok)
    else if (res.conflicts?.length) { notify(`Stash applied with conflicts in ${res.conflicts.length} file(s)`, 'error'); askResolveConflicts() }
    else notify(res.output || 'Stash failed', 'error')
  }, [notify])
  return {
    stash: (opts: StashOptions, ok?: string) => run(async () => { await api.stashSave(opts); notify(ok ?? (opts.staged ? 'Staged changes stashed' : 'Changes stashed')) }),
    pop: async (index = 0, restoreIndex = false) => report(await run(() => api.stashApply(index, true, restoreIndex)), `Popped stash@{${index}}`),
    apply: async (index: number, restoreIndex = false) => report(await run(() => api.stashApply(index, false, restoreIndex)), `Applied stash@{${index}}`),
    drop: (index: number) => run(async () => { await api.stashDrop(index); notify(`Dropped stash@{${index}}`) }),
    clear: () => run(async () => { await api.stashClear(); notify('All stashes cleared') }),
    rename: (s: Stash, message: string) => run(async () => { await api.stashRename(s.index, message); notify(`Renamed ${s.ref}`) }),
    branch: async (s: Stash, name: string) => report(await run(() => api.stashBranch(s.index, name)), `Created branch ${name} from ${s.ref}`),
  }
}

/**
 * "Stash" button (next to the History / Commit tabs): opens the stash
 * manager, where stashes are created, applied, popped and dropped. The
 * Git Extensions shortcuts still stash / pop directly.
 */
export function StashMenu() {
  const act = useStashActions()
  const [open, setOpen] = useState(false)

  useCommand('stash', () => void act.stash({ message: '', includeUntracked: true, keepIndex: false, staged: false, paths: [] }))
  useCommand('stashStaged', () => void act.stash({ message: '', includeUntracked: false, keepIndex: false, staged: true, paths: [] }))
  useCommand('stashPop', () => void act.pop())
  useCommand('manageStashes', () => setOpen(true)) // the command line's `stash`

  return (
    <>
      <Tooltip content="Stashes… (stash: Ctrl+Alt+Up, pop: Ctrl+Alt+Down)" relationship="label">
        <Button appearance="subtle" icon={<ArchiveRegular />} onClick={() => setOpen(true)} />
      </Tooltip>
      {open && <ManageStashesDialog onClose={() => setOpen(false)} />}
    </>
  )
}

/** Stash the working tree changes: message, staged only, untracked files. */
function CreateStashForm() {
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
      <Input className="stash-create-msg" value={msg} placeholder="Message (optional)" onChange={(_, d) => setMsg(d.value)}
             onKeyDown={e => e.key === 'Enter' && void submit()} />
      <Checkbox label="Only staged changes" checked={stagedOnly} onChange={(_, d) => setStagedOnly(!!d.checked)} />
      <Checkbox label="Include untracked files" disabled={stagedOnly} checked={untracked && !stagedOnly}
                onChange={(_, d) => setUntracked(!!d.checked)} />
      <Checkbox label="Keep staged changes (--keep-index)" disabled={stagedOnly} checked={keepIndex && !stagedOnly}
                onChange={(_, d) => setKeepIndex(!!d.checked)} />
      <Tooltip content={can ? 'Stash the changes in the working directory' : stagedOnly ? 'Nothing is staged' : 'No local changes to stash'} relationship="description">
        <Button appearance="primary" icon={<AddRegular />} disabled={!can} onClick={() => void submit()}>Stash changes</Button>
      </Tooltip>
    </div>
  )
}

/** Stash manager: create a stash; list the stashes with their changes and apply, pop or drop one. */
export function ManageStashesDialog({ onClose }: { onClose: () => void }) {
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
    <Dialog title="Manage stashes" xwide onClose={onClose} actions={<>
      {confirmClear ? <>
        <Text>Delete all {stashes?.length ?? 0} stashes? This cannot be undone.</Text>
        <Button onClick={() => setConfirmClear(false)}>Cancel</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { dontAskClear.commit(); setConfirmClear(false); void act.clear() }}>Clear all</Button>
        {dontAskClear.checkbox}
      </> : confirmDrop && cur ? <>
        <Text>Drop {cur.ref}? This cannot be undone.</Text>
        <Button onClick={() => setConfirmDrop(false)}>Cancel</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { dontAskDrop.commit(); setConfirmDrop(false); void act.drop(cur.index) }}>Drop</Button>
        {dontAskDrop.checkbox}
      </> : <>
        <Checkbox label="Restore index" checked={restoreIndex} onChange={(_, d) => setRestoreIndex(!!d.checked)} />
        <Button icon={<RenameRegular />} disabled={!cur} onClick={() => cur && setSub({ kind: 'rename', stash: cur })}>Rename…</Button>
        <Button icon={<BranchRegular />} disabled={!cur} onClick={() => cur && setSub({ kind: 'branch', stash: cur })}>Create branch…</Button>
        <Button icon={<DeleteDismissRegular />} className="stash-danger-text" disabled={!stashes?.length} onClick={() => askClear(() => setConfirmClear(true), () => { void act.clear() })}>Clear all…</Button>
        <span className="spacer" />
        <Button icon={<DeleteRegular />} disabled={!cur} onClick={() => { if (cur) askDrop(() => setConfirmDrop(true), () => { void act.drop(cur.index) }) }}>Drop</Button>
        <Button icon={<ArchiveArrowBackRegular />} disabled={!cur} onClick={() => cur && void act.apply(cur.index, restoreIndex)}>Apply</Button>
        <Button icon={<ArrowExportUpRegular />} appearance="primary" disabled={!cur} onClick={() => cur && void act.pop(cur.index, restoreIndex)}>Pop</Button>
        <Button onClick={onClose}>Close</Button>
      </>}
    </>}>
      <CreateStashForm />
      {sub?.kind === 'rename' && <TextPromptDialog title={`Rename ${sub.stash.ref}`} label="Message" okLabel="Rename"
        initial={sub.stash.message.replace(/^(WIP on|On) [^:]*: /, '')} onClose={() => setSub(null)} onOk={t => void act.rename(sub.stash, t)} />}
      {sub?.kind === 'branch' && <TextPromptDialog title={`Create branch from ${sub.stash.ref}`} label="Branch name" okLabel="Create"
        initial="" onClose={() => setSub(null)} onOk={n => void act.branch(sub.stash, n)} />}
      <div className="stash-manage">
        <div className="stash-list" style={{ width: listW }}>
          {stashes?.length === 0 && <div className="muted stash-empty">No stashes</div>}
          {stashes?.map((s, i) => (
            <div key={s.ref} className={`stash-item${i === sel ? ' selected' : ''}`} onClick={() => { setSel(i); setConfirmDrop(false) }}>
              <div className="stash-ref">{s.ref} <span className="muted">· {new Date(s.date * 1000).toLocaleString()}</span></div>
              <div className="stash-msg" title={s.message}>{s.message}</div>
            </div>
          ))}
        </div>
        <Splitter dir="col" size={listW} onChange={setListW} initial={listInit} min={180} minRest={320} />
        <div className="stash-changes">
          {cur && detail ? <CommitDiff source={{ kind: 'commit', hash: cur.hash, parents: detail.commit.parents ?? [], parent: 0 }} files={detail.files ?? []} /> : <div className="muted stash-empty">{cur ? 'Loading…' : ''}</div>}
        </div>
      </div>
    </Dialog>
  )
}

/** Small dialog with one text input (stash rename, branch name). */
function TextPromptDialog({ title, label, initial, okLabel, onOk, onClose }: {
  title: string; label: string; initial: string; okLabel: string; onOk: (text: string) => void; onClose: () => void
}) {
  const [text, setText] = useState(initial)
  const ok = () => { const t = text.trim(); if (!t) return; onClose(); onOk(t) }
  return (
    <Dialog title={title} onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={!text.trim()} onClick={ok}>{okLabel}</Button>
    </>}>
      <Input autoFocus value={text} placeholder={label} aria-label={label} onChange={(_, d) => setText(d.value)}
             onKeyDown={e => e.key === 'Enter' && ok()} style={{ width: '100%' }} />
    </Dialog>
  )
}

/** Stash only the chosen files (from the Commit tab's file menu). */
export function StashFilesDialog({ paths, includeUntracked, onClose }: { paths: string[]; includeUntracked: boolean; onClose: () => void }) {
  const act = useStashActions()
  const [msg, setMsg] = useState('')
  const submit = () => {
    onClose()
    void act.stash({ message: msg.trim(), includeUntracked, keepIndex: false, staged: false, paths }, `Stashed ${paths.length} file(s)`)
  }
  return (
    <Dialog title="Stash selected files" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" icon={<ArchiveRegular />} onClick={submit}>Stash</Button>
    </>}>
      <Input autoFocus value={msg} placeholder="Message (optional)" aria-label="Message (optional)" onChange={(_, d) => setMsg(d.value)}
             onKeyDown={e => e.key === 'Enter' && submit()} style={{ width: '100%' }} />
      <Text block>Stash {paths.length} selected file(s)</Text>
    </Dialog>
  )
}
