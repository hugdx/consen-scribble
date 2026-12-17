import { useEffect, useRef, useState } from 'react'
import { Button, Checkbox } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { AddSubmoduleDialog } from './AddSubmoduleDialog'
import { RemoveSubmoduleConfirm, useOpenSubmoduleParent, useRemoveSubmodule, useSubmodules, useUpdateSubmodules } from './SubmodulesShared'
import { DEFAULT_UPDATE_FORM, nestingLevel, statusLabel, updateOptions } from './submoduleText'
import './submodules.css'

/** Lists the submodules (nested ones included) with Add / Open / Initialize / Update / Synchronize / Remove. */
export function ManageSubmodulesDialog({ onClose }: { onClose: () => void }) {
  const { root, openRepo, run, notify } = useRepo()
  const { list } = useSubmodules()
  const update = useUpdateSubmodules()
  const openParent = useOpenSubmoduleParent()
  const [selected, setSelected] = useState('')
  const [form, setForm] = useState(DEFAULT_UPDATE_FORM)
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [confirmForce, setConfirmForce] = useState(false)
  const [busy, setBusy] = useState(false)
  const removeSub = useRemoveSubmodule(setBusy)
  // Open / Open parent switch the repository: the list shown here is then stale, so the dialog closes.
  const openedRoot = useRef(root)
  useEffect(() => { if (root !== openedRoot.current) onClose() }, [root, onClose])

  const sel = list.find(s => s.fullPath === selected) ?? null
  const nested = !!sel && sel.parent !== ''
  const parent = nested ? list.find(p => p.path === sel.parent) : undefined
  const paths = sel ? [sel.path] : []

  const quick = async (action: () => Promise<void>, done?: string) => {
    setBusy(true)
    const ok = await run(() => action().then(() => true))
    setBusy(false)
    if (ok && done) notify(done)
  }
  const doUpdate = () => { update(updateOptions(form, paths)) }
  const startUpdate = () => { if (form.force) setConfirmForce(true); else doUpdate() }
  const toggle = (k: keyof typeof form) => (_: unknown, d: { checked: boolean | 'mixed' }) => setForm(f => ({ ...f, [k]: d.checked === true }))

  return <>
    <Dialog wide title="Submodules" onClose={busy ? () => {} : onClose}
      actions={<Button appearance="primary" disabled={busy} onClick={onClose}>Close</Button>}>
      {list.length === 0
        ? <div className="muted">No submodules. Use Add… to add one.</div>
        : <div className="sub-scroll">
          <table className="sub-table">
            <thead><tr><th>Path</th><th>Status</th><th>Commit</th><th>Branch</th><th>URL</th></tr></thead>
            <tbody>
              {list.map(s => (
                <tr key={s.fullPath} aria-selected={s.fullPath === selected} tabIndex={0}
                  onClick={() => setSelected(s.fullPath)}
                  onKeyDown={e => { if (e.key === ' ' || e.key === 'Enter') { e.preventDefault(); setSelected(s.fullPath) } }}>
                  <td title={s.path}><span style={{ paddingLeft: nestingLevel(s, list) * 14 }}>{s.path}</span></td>
                  <td>{statusLabel(s)}</td>
                  <td className="sub-hash">{s.hash.slice(0, 8)}</td>
                  <td>{s.branch}</td>
                  <td title={s.url}>{s.url}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>}
      <div className="sub-buttons">
        <Button disabled={busy} onClick={() => setAdding(true)}>Add…</Button>
        <Button disabled={busy || !sel || sel.status === 'uninitialized'} onClick={() => { if (sel) void openRepo(sel.fullPath) }}>Open</Button>
        {nested && <Button disabled={busy || !parent} onClick={() => { if (sel) openParent(sel) }}>Open {sel.parent}</Button>}
        <Button disabled={busy || nested || list.length === 0} onClick={() => { void quick(() => api.initSubmodules(paths)) }}>Initialize</Button>
        <Button disabled={busy || nested || list.length === 0} onClick={startUpdate}>{sel ? 'Update' : 'Update all'}</Button>
        <Button disabled={busy || nested || list.length === 0} onClick={() => { void quick(() => api.syncSubmodules(paths), 'Submodule URLs synchronized') }}>Synchronize</Button>
        <Button disabled={busy || !sel || nested} onClick={() => { if (sel) removeSub.ask(sel, () => setRemoving(true)) }}>Remove…</Button>
      </div>
      <div className="sub-options">
        <Checkbox label="Recursive" checked={form.recursive} onChange={toggle('recursive')} />
        <Checkbox label="Initialize uninitialized submodules" checked={form.init} onChange={toggle('init')} />
        <Checkbox label="Use the remote-tracking branch (--remote)" checked={form.remote} onChange={toggle('remote')} />
        <Checkbox label="Force (discard local changes in submodules)" checked={form.force} onChange={toggle('force')} />
      </div>
    </Dialog>
    {adding && <AddSubmoduleDialog onClose={() => setAdding(false)} />}
    {removing && sel && <RemoveSubmoduleConfirm submodule={sel} onBusy={setBusy} onClose={() => setRemoving(false)} />}
    {confirmForce && <ConfirmDialog confirmKey="discardChanges" danger title="Update submodules" okLabel="Update"
      text="Force discards local changes in the submodules' working trees." onOk={doUpdate} onClose={() => setConfirmForce(false)} />}
  </>
}
