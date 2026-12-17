import { useCallback, useEffect, useState } from 'react'
import { Button, Checkbox, Input, Text, Tooltip } from '@fluentui/react-components'
import { ArchiveRegular, ArchiveArrowBackRegular, ArrowExportUpRegular, DeleteRegular, AddRegular } from '@fluentui/react-icons'
import { api, errorMessage, type CommitDetail, type OpResult, type Stash } from '../../api'
import { Dialog } from '../../components/Dialog'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { CommitDiff } from '../history/CommitDetails'
import { keyName, useCommand } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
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
    stash: (msg = '', untracked = true) => run(async () => { await api.stashSave({ message: msg, includeUntracked: untracked, keepIndex: false, staged: false, paths: [] }); notify('Changes stashed') }),
    stashStaged: (msg = '') => run(async () => { await api.stashSave({ message: msg, includeUntracked: false, keepIndex: false, staged: true, paths: [] }); notify('Staged changes stashed') }),
    pop: async (index = 0) => report(await run(() => api.stashApply(index, true, false)), `Popped stash@{${index}}`),
    apply: async (index: number) => report(await run(() => api.stashApply(index, false, false)), `Applied stash@{${index}}`),
    drop: (index: number) => run(async () => { await api.stashDrop(index); notify(`Dropped stash@{${index}}`) }),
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

  useCommand('stash', () => void act.stash())
  useCommand('stashStaged', () => void act.stashStaged())
  useCommand('stashPop', () => void act.pop())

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
  const staged = status?.staged.length ?? 0
  const changes = staged + (status?.unstaged.length ?? 0)
  const can = stagedOnly ? staged > 0 : changes > 0
  const submit = async () => {
    if (!can) return
    await (stagedOnly ? act.stashStaged(msg.trim()) : act.stash(msg.trim(), untracked))
    setMsg('')
  }
  return (
    <div className="stash-create">
      <Input className="stash-create-msg" value={msg} placeholder="Message (optional)" onChange={(_, d) => setMsg(d.value)}
             onKeyDown={e => e.key === 'Enter' && void submit()} />
      <Checkbox label="Only staged changes" checked={stagedOnly} onChange={(_, d) => setStagedOnly(!!d.checked)} />
      <Checkbox label="Include untracked files" disabled={stagedOnly} checked={untracked && !stagedOnly}
                onChange={(_, d) => setUntracked(!!d.checked)} />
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
      {confirmDrop && cur ? <>
        <Text>Drop {cur.ref}? This cannot be undone.</Text>
        <Button onClick={() => setConfirmDrop(false)}>Cancel</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { setConfirmDrop(false); void act.drop(cur.index) }}>Drop</Button>
      </> : <>
        <Button icon={<DeleteRegular />} disabled={!cur} onClick={() => setConfirmDrop(true)}>Drop</Button>
        <Button icon={<ArchiveArrowBackRegular />} disabled={!cur} onClick={() => cur && void act.apply(cur.index)}>Apply</Button>
        <Button icon={<ArrowExportUpRegular />} appearance="primary" disabled={!cur} onClick={() => cur && void act.pop(cur.index)}>Pop</Button>
        <Button onClick={onClose}>Close</Button>
      </>}
    </>}>
      <CreateStashForm />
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
          {cur && detail ? <CommitDiff hash={cur.hash} files={detail.files ?? []} /> : <div className="muted stash-empty">{cur ? 'Loading…' : ''}</div>}
        </div>
      </div>
    </Dialog>
  )
}
