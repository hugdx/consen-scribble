import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { Button, Checkbox, Dropdown, Field, Input, Option, Radio, RadioGroup } from '@fluentui/react-components'
import { api, errorMessage, type Branch, type Worktree } from '../../api'
import { Dialog } from '../../components/Dialog'
import { isTextEntry } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import {
  addWorktreeError, addWorktreeOptions, defaultWorktreePath, needsForceRemove, pruneText, worktreeLabel,
  type AddWorktreeForm,
} from './worktreeText'

/** A folder field with a Browse… button (the picker's cancel leaves the value alone). */
function FolderField({ label, value, disabled, onChange }: {
  label: string; value: string; disabled: boolean; onChange: (v: string) => void
}) {
  const { notify } = useRepo()
  const browse = async () => {
    try {
      const dir = await api.pickDirectory('Worktree folder')
      if (dir) onChange(dir)
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  return (
    <Field label={label}>
      <div style={{ display: 'flex', gap: 6 }}>
        <Input style={{ flex: 1 }} value={value} disabled={disabled} onChange={(_, d) => onChange(d.value)} />
        <Button disabled={disabled} onClick={() => { void browse() }}>Browse…</Button>
      </div>
    </Field>
  )
}

/** Enter starts the action only from text inputs (a radio, checkbox or button keeps its own Enter). */
const enterToSubmit = (submit: () => void) => (e: KeyboardEvent) => {
  if (e.key === 'Enter' && isTextEntry(e.target as HTMLElement)) { e.preventDefault(); submit() }
}

/** `git worktree add`; optionally opens the new worktree afterwards. */
export function AddWorktreeDialog({ onClose }: { onClose: () => void }) {
  const { root, run, notify, openRepo } = useRepo()
  const [branches, setBranches] = useState<Branch[]>([])
  const [worktrees, setWorktrees] = useState<Worktree[]>([])
  const [form, setForm] = useState<AddWorktreeForm>({ mode: 'existing', branch: '', newBranch: '', startPoint: '', path: '', open: true })
  const [pathEdited, setPathEdited] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let alive = true
    Promise.all([api.listBranches(), api.listWorktrees()])
      .then(([b, w]) => { if (alive) { setBranches(b ?? []); setWorktrees(w ?? []) } })
      .catch(e => notify(errorMessage(e), 'error'))
    return () => { alive = false }
  }, [notify])

  // A branch can be checked out in one worktree only.
  const free = useMemo(() => {
    const taken = new Set(worktrees.map(w => w.branch).filter(b => b !== ''))
    return branches.filter(b => !b.isRemote && !taken.has(b.name))
  }, [branches, worktrees])

  const mainPath = worktrees.find(w => w.main)?.path ?? root
  const update = (patch: Partial<AddWorktreeForm>) => setForm(f => {
    const next = { ...f, ...patch }
    if (!pathEdited && !('path' in patch)) {
      const name = next.mode === 'existing' ? next.branch : next.mode === 'new' ? next.newBranch : (next.startPoint.trim() || 'detached')
      next.path = name.trim() === '' ? '' : defaultWorktreePath(mainPath, name)
    }
    return next
  })

  const error = addWorktreeError(form)
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (error || busy) return
    setBusy(true)
    const opts = addWorktreeOptions(form)
    const path = await run(() => api.addWorktree(opts))
    setBusy(false)
    if (path === undefined) return // the error is shown; the dialog stays open
    notify(`Created worktree ${path}`)
    onClose()
    if (form.open) void openRepo(path)
  }

  return (
    <Dialog ignoreBackdropClick title="Add worktree" onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>Cancel</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={() => { void submit() }}>Add</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <RadioGroup value={form.mode} disabled={busy} onChange={(_, d) => update({ mode: d.value as AddWorktreeForm['mode'] })}>
          <Radio value="existing" label="Existing branch" />
          {form.mode === 'existing' && (
            <Dropdown aria-label="Branch" placeholder="Choose a branch" disabled={busy} value={form.branch}
              selectedOptions={form.branch ? [form.branch] : []} onOptionSelect={(_, d) => update({ branch: d.optionValue ?? '' })}>
              {free.map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </Dropdown>)}
          <Radio value="new" label="New branch" />
          {form.mode === 'new' && <>
            <Field label="Name">
              <Input autoFocus value={form.newBranch} disabled={busy} onChange={(_, d) => update({ newBranch: d.value })} />
            </Field>
            <Field label="Start point">
              <Input placeholder="HEAD" value={form.startPoint} disabled={busy} onChange={(_, d) => update({ startPoint: d.value })} />
            </Field>
          </>}
          <Radio value="detach" label="Detached HEAD" />
          {form.mode === 'detach' && (
            <Field label="Commit">
              <Input placeholder="HEAD" value={form.startPoint} disabled={busy} onChange={(_, d) => update({ startPoint: d.value })} />
            </Field>)}
        </RadioGroup>
        <FolderField label="Folder" value={form.path} disabled={busy} onChange={path => { setPathEdited(true); update({ path }) }} />
        <Checkbox checked={form.open} disabled={busy} onChange={(_, d) => update({ open: d.checked === true })} label="Open the new worktree" />
      </div>
    </Dialog>
  )
}

/** `git worktree move`. */
export function MoveWorktreeDialog({ worktree, onClose }: { worktree: Worktree; onClose: () => void }) {
  const { run, notify } = useRepo()
  const [to, setTo] = useState('')
  const [busy, setBusy] = useState(false)
  const ok = to.trim() !== ''
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (!ok || busy) return
    setBusy(true)
    const done = await run(() => api.moveWorktree(worktree.path, to.trim()).then(() => true))
    setBusy(false)
    if (!done) return
    notify(`Moved worktree to ${to.trim()}`)
    onClose()
  }
  return (
    <Dialog ignoreBackdropClick title="Move worktree" onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>Cancel</Button>
        <Button appearance="primary" disabled={!ok || busy} onClick={() => { void submit() }}>Move</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <Field label="Worktree"><Input readOnly value={worktree.path} /></Field>
        <FolderField label="New folder" value={to} disabled={busy} onChange={setTo} />
      </div>
    </Dialog>
  )
}

/** `git worktree lock --reason`. */
export function LockWorktreeDialog({ worktree, onClose }: { worktree: Worktree; onClose: () => void }) {
  const { run, notify } = useRepo()
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (busy) return
    setBusy(true)
    const done = await run(() => api.lockWorktree(worktree.path, reason.trim()).then(() => true))
    setBusy(false)
    if (!done) return
    notify(`Locked ${worktree.path}`)
    onClose()
  }
  return (
    <Dialog ignoreBackdropClick title="Lock worktree" onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>Cancel</Button>
        <Button appearance="primary" disabled={busy} onClick={() => { void submit() }}>Lock</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <Field label="Reason (optional)">
          <Input autoFocus value={reason} disabled={busy} onChange={(_, d) => setReason(d.value)} />
        </Field>
      </div>
    </Dialog>
  )
}

type RemoveStage = 'confirm' | 'busy' | 'force' | 'done'

/**
 * Danger confirm, then `git worktree remove`; when git refuses a dirty worktree a second danger
 * confirm retries with force. A locked worktree is refused with git's own message (unlock first).
 */
export function RemoveWorktreeFlow({ worktree, onClose }: { worktree: Worktree; onClose: () => void }) {
  const { run, notify } = useRepo()
  const [stage, setStage] = useState<RemoveStage>('confirm')
  // ConfirmDialog calls onClose before onOk: only a close that no OK follows ends the flow.
  const closed = () => setStage(s => s === 'confirm' || s === 'force' ? 'done' : s)
  useEffect(() => { if (stage === 'done') onClose() }, [stage, onClose])

  const remove = async (force: boolean) => {
    setStage('busy')
    const res = await run(async () => {
      try {
        await api.removeWorktree(worktree.path, force)
        return 'removed' as const
      } catch (e) {
        if (!force && needsForceRemove(errorMessage(e))) return 'dirty' as const
        throw e
      }
    })
    if (res === 'removed') notify(`Removed worktree ${worktree.path}`)
    setStage(res === 'dirty' ? 'force' : 'done')
  }

  const kept = worktree.branch !== '' && !worktree.detached ? ` Branch ${worktree.branch} is kept.` : ''
  if (stage === 'confirm') return (
    <ConfirmDialog danger title="Remove worktree" okLabel="Remove" onClose={closed} onOk={() => { void remove(false) }}
      text={`Remove worktree ${worktree.path}? Its folder is deleted.${kept}`} />)
  if (stage === 'force') return (
    <ConfirmDialog danger title="Remove worktree" okLabel="Delete anyway" onClose={closed} onOk={() => { void remove(true) }}
      text={`${worktree.path} has modified or untracked files. Delete them with the worktree?`} />)
  return null
}

/** Lists what `git worktree prune` would remove (dry run), then prunes after a danger confirm. */
export function PruneWorktreesFlow({ onClose }: { onClose: () => void }) {
  const { run, notify } = useRepo()
  const [lines, setLines] = useState<string[] | null>(null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose // the dry run starts once, whatever identity the caller's onClose has

  useEffect(() => {
    let alive = true
    void run(() => api.pruneWorktrees(true), false).then(l => {
      if (!alive) return
      if (l === undefined) closeRef.current() // the error is shown
      else if (l.length === 0) { notify('Nothing to prune'); closeRef.current() }
      else setLines(l)
    })
    return () => { alive = false }
  }, [run, notify])

  if (!lines) return null
  return <ConfirmDialog danger title="Prune worktrees" okLabel="Prune" text={pruneText(lines)} onClose={onClose}
    onOk={() => { void run(() => api.pruneWorktrees(false)).then(l => { if (l !== undefined) notify('Pruned worktrees') }) }} />
}
