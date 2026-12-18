import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Dropdown, Field, Input, Option, Radio, RadioGroup } from '@fluentui/react-components'
import { api, errorMessage, type Branch, type Worktree } from '../../api'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { getSettings } from '../../state/settings'
import { needsConfirm } from '../../state/confirmations'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import {
  addWorktreeError, addWorktreeOptions, defaultWorktreePath, needsForceRemove, needsForceRemoveSubmodules, pruneText, worktreeLabel,
  type AddWorktreeForm,
} from './worktreeText'

/** A folder field with a Browse… button (the picker's cancel leaves the value alone). */
function FolderField({ label, value, disabled, onChange }: {
  label: string; value: string; disabled: boolean; onChange: (v: string) => void
}) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const browse = async () => {
    try {
      const dir = await api.pickDirectory(t('worktrees.pickTitle'))
      if (dir) onChange(dir)
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  return (
    <Field label={label}>
      <div style={{ display: 'flex', gap: 6 }}>
        <Input style={{ flex: 1 }} value={value} disabled={disabled} onChange={(_, d) => onChange(d.value)} />
        <Button disabled={disabled} onClick={() => { void browse() }}>{t('common.browse')}</Button>
      </div>
    </Field>
  )
}

/** `git worktree add`; optionally opens the new worktree afterwards. */
export function AddWorktreeDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { root, run, notify, openRepo } = useRepo()
  const [branches, setBranches] = useState<Branch[]>([])
  const [worktrees, setWorktrees] = useState<Worktree[]>([])
  const [form, setForm] = useState<AddWorktreeForm>({ mode: 'existing', branch: '', newBranch: '', startPoint: '', path: '', open: true })
  const [pathEdited, setPathEdited] = useState(false)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let alive = true
    const reported = new Set<string>() // the same failure is shown once
    const fail = (e: unknown) => {
      const text = errorMessage(e)
      if (alive && !reported.has(text)) { reported.add(text); notify(text, 'error') }
    }
    // Independent loads: a failed worktree list must not empty the branch dropdown.
    api.listBranches().then(b => { if (alive) setBranches(b ?? []) }).catch(fail)
    api.listWorktrees().then(w => { if (alive) setWorktrees(w ?? []) }).catch(fail)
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
    notify(t('worktrees.created', { path }))
    onClose()
    if (form.open) void openRepo(path)
  }

  return (
    <Dialog ignoreBackdropClick title={t('worktrees.add.title')} onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={() => { void submit() }}>{t('worktrees.add.button')}</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <RadioGroup value={form.mode} disabled={busy} onChange={(_, d) => update({ mode: d.value as AddWorktreeForm['mode'] })}>
          <Radio value="existing" label={t('worktrees.add.existing')} />
          {form.mode === 'existing' && (
            <Dropdown aria-label={t('worktrees.add.branch')} placeholder={t('worktrees.add.choose')} disabled={busy} value={form.branch}
              selectedOptions={form.branch ? [form.branch] : []} onOptionSelect={(_, d) => update({ branch: d.optionValue ?? '' })}>
              {free.map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </Dropdown>)}
          <Radio value="new" label={t('worktrees.add.new')} />
          {form.mode === 'new' && <>
            <Field label={t('worktrees.add.name')}>
              <Input autoFocus value={form.newBranch} disabled={busy} onChange={(_, d) => update({ newBranch: d.value })} />
            </Field>
            <Field label={t('worktrees.add.startPoint')}>
              <Input placeholder="HEAD" /* i18n-ignore */ value={form.startPoint} disabled={busy} onChange={(_, d) => update({ startPoint: d.value })} />
            </Field>
          </>}
          <Radio value="detach" label={t('worktrees.add.detach')} />
          {form.mode === 'detach' && (
            <Field label={t('worktrees.add.commit')}>
              <Input placeholder="HEAD" /* i18n-ignore */ value={form.startPoint} disabled={busy} onChange={(_, d) => update({ startPoint: d.value })} />
            </Field>)}
        </RadioGroup>
        <FolderField label={t('worktrees.folder')} value={form.path} disabled={busy} onChange={path => { setPathEdited(true); update({ path }) }} />
        <Checkbox checked={form.open} disabled={busy} onChange={(_, d) => update({ open: d.checked === true })} label={t('worktrees.add.open')} />
      </div>
    </Dialog>
  )
}

/** `git worktree move`. */
export function MoveWorktreeDialog({ worktree, onClose }: { worktree: Worktree; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [to, setTo] = useState('')
  const [busy, setBusy] = useState(false)
  const ok = to.trim() !== ''
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (!ok || busy) return
    setBusy(true)
    // When the target folder exists git moves the worktree into <to>/<name>: report the real path.
    const dest = await run(async () => {
      // A failed list must not block the move: without the "before" list the typed path is reported.
      const before = await api.listWorktrees().then(l => new Set(l.map(w => w.path)), () => null)
      await api.moveWorktree(worktree.path, to.trim())
      if (!before) return to.trim()
      const after = await api.listWorktrees().catch(() => [] as Worktree[])
      return after.find(w => !before.has(w.path))?.path ?? to.trim()
    })
    setBusy(false)
    if (dest === undefined) return
    notify(t('worktrees.moved', { dest }))
    onClose()
  }
  return (
    <Dialog ignoreBackdropClick title={t('worktrees.move.title')} onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!ok || busy} onClick={() => { void submit() }}>{t('worktrees.move.button')}</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <Field label={t('worktrees.move.worktree')}><Input readOnly value={worktree.path} /></Field>
        <FolderField label={t('worktrees.move.newFolder')} value={to} disabled={busy} onChange={setTo} />
      </div>
    </Dialog>
  )
}

/** `git worktree lock --reason`. */
export function LockWorktreeDialog({ worktree, onClose }: { worktree: Worktree; onClose: () => void }) {
  const { t } = useTranslation()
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
    notify(t('worktrees.locked', { path: worktree.path }))
    onClose()
  }
  return (
    <Dialog ignoreBackdropClick title={t('worktrees.lock.title')} onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={busy} onClick={() => { void submit() }}>{t('worktrees.lock.button')}</Button>
      </>}>
      <div onKeyDown={enterToSubmit(() => { void submit() })}>
        <Field label={t('worktrees.lock.reason')}>
          <Input autoFocus value={reason} disabled={busy} onChange={(_, d) => setReason(d.value)} />
        </Field>
      </div>
    </Dialog>
  )
}

type RemoveStage = 'confirm' | 'busy' | 'force' | 'forceSubmodules' | 'done'

/**
 * Danger confirm, then `git worktree remove`; when git refuses a dirty worktree, or one that contains
 * submodules, a second danger confirm retries with force. A locked worktree is refused with git's own message (unlock first).
 */
export function RemoveWorktreeFlow({ worktree, skipConfirm, onClose }: {
  worktree: Worktree; onClose: () => void
  /** The opener already found `removeWorktree` switched off: remove at once, without the first confirm. */
  skipConfirm?: boolean
}) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [stage, setStage] = useState<RemoveStage>(skipConfirm ? 'busy' : 'confirm')
  // ConfirmDialog calls onClose before onOk: only a close that no OK follows ends the flow.
  const closed = () => setStage(s => s === 'confirm' || s === 'force' || s === 'forceSubmodules' ? 'done' : s)
  useEffect(() => { if (stage === 'done') onClose() }, [stage, onClose])

  const remove = async (force: boolean) => {
    setStage('busy')
    const res = await run(async () => {
      try {
        await api.removeWorktree(worktree.path, force)
        return 'removed' as const
      } catch (e) {
        const text = errorMessage(e)
        if (!force && needsForceRemove(text)) return 'dirty' as const
        if (!force && needsForceRemoveSubmodules(text)) return 'submodules' as const
        throw e
      }
    })
    if (res === 'removed') notify(t('worktrees.removed', { path: worktree.path }))
    setStage(res === 'dirty' ? 'force' : res === 'submodules' ? 'forceSubmodules' : 'done')
  }

  const started = useRef(false) // StrictMode runs mount effects twice: remove once
  useEffect(() => {
    if (!skipConfirm || started.current) return
    started.current = true
    void remove(false)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const kept = worktree.branch !== '' && !worktree.detached ? ' ' + t('worktrees.remove.kept', { branch: worktree.branch }) : ''
  if (stage === 'confirm') return (
    <ConfirmDialog confirmKey="removeWorktree" danger title={t('worktrees.remove.title')} okLabel={t('worktrees.remove.ok')} onClose={closed} onOk={() => { void remove(false) }}
      text={t('worktrees.remove.text', { path: worktree.path }) + kept} />)
  if (stage === 'force') return (
    <ConfirmDialog confirmKey="discardChanges" danger title={t('worktrees.remove.title')} okLabel={t('worktrees.remove.force')} onClose={closed} onOk={() => { void remove(true) }}
      text={t('worktrees.remove.dirty', { path: worktree.path })} />)
  if (stage === 'forceSubmodules') return (
    <ConfirmDialog confirmKey="discardChanges" danger title={t('worktrees.remove.title')} okLabel={t('worktrees.remove.force')} onClose={closed} onOk={() => { void remove(true) }}
      text={t('worktrees.remove.submodules', { path: worktree.path })} />)
  return null
}

/** Lists what `git worktree prune` would remove (dry run), then prunes after a danger confirm. */
export function PruneWorktreesFlow({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [lines, setLines] = useState<string[] | null>(null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose // the dry run starts once, whatever identity the caller's onClose has
  const prune = () => { void run(() => api.pruneWorktrees(false)).then(l => { if (l !== undefined) notify(t('worktrees.pruned')) }) }

  useEffect(() => {
    let alive = true
    void run(() => api.pruneWorktrees(true), false).then(l => {
      if (!alive) return
      if (l === undefined) closeRef.current() // the error is shown
      else if (l.length === 0) { notify(t('worktrees.nothingToPrune')); closeRef.current() }
      else if (needsConfirm('pruneWorktrees', getSettings().confirmations)) setLines(l)
      else { prune(); closeRef.current() } // switched off: prune after the dry run found something
    })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [run, notify])

  if (!lines) return null
  return <ConfirmDialog confirmKey="pruneWorktrees" danger title={t('worktrees.prune.title')} okLabel={t('worktrees.prune.ok')} text={pruneText(lines)} onClose={onClose}
    onOk={prune} />
}
