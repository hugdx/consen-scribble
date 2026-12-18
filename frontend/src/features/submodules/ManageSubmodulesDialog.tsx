import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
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
  const { t } = useTranslation()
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
    <Dialog wide title={t('submodules.manage.title')} onClose={busy ? () => {} : onClose}
      actions={<Button appearance="primary" disabled={busy} onClick={onClose}>{t('common.close')}</Button>}>
      {list.length === 0
        ? <div className="muted">{t('submodules.manage.none')}</div>
        : <div className="sub-scroll">
          <table className="sub-table">
            <thead><tr><th>{t('submodules.manage.path')}</th><th>{t('submodules.manage.status')}</th><th>{t('submodules.manage.commit')}</th><th>{t('submodules.manage.branch')}</th><th>{t('submodules.manage.url')}</th></tr></thead>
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
        <Button disabled={busy} onClick={() => setAdding(true)}>{t('submodules.manage.add')}</Button>
        <Button disabled={busy || !sel || sel.status === 'uninitialized'} onClick={() => { if (sel) void openRepo(sel.fullPath) }}>{t('submodules.manage.open')}</Button>
        {nested && <Button disabled={busy || !parent} onClick={() => { if (sel) openParent(sel) }}>{t('submodules.manage.openParent', { parent: sel.parent })}</Button>}
        <Button disabled={busy || nested || list.length === 0} onClick={() => { void quick(() => api.initSubmodules(paths)) }}>{t('submodules.manage.initialize')}</Button>
        <Button disabled={busy || nested || list.length === 0} onClick={startUpdate}>{sel ? t('submodules.manage.update') : t('submodules.manage.updateAll')}</Button>
        <Button disabled={busy || nested || list.length === 0} onClick={() => { void quick(() => api.syncSubmodules(paths), t('submodules.synced')) }}>{t('submodules.manage.synchronize')}</Button>
        <Button disabled={busy || !sel || nested} onClick={() => { if (sel) removeSub.ask(sel, () => setRemoving(true)) }}>{t('submodules.manage.removeEllipsis')}</Button>
      </div>
      <div className="sub-options">
        <Checkbox label={t('submodules.manage.recursive')} checked={form.recursive} onChange={toggle('recursive')} />
        <Checkbox label={t('submodules.manage.init')} checked={form.init} onChange={toggle('init')} />
        <Checkbox label={t('submodules.manage.remote')} checked={form.remote} onChange={toggle('remote')} />
        <Checkbox label={t('submodules.manage.force')} checked={form.force} onChange={toggle('force')} />
      </div>
    </Dialog>
    {adding && <AddSubmoduleDialog onClose={() => setAdding(false)} />}
    {removing && sel && <RemoveSubmoduleConfirm submodule={sel} onBusy={setBusy} onClose={() => setRemoving(false)} />}
    {confirmForce && <ConfirmDialog confirmKey="discardChanges" danger title={t('submodules.manage.updateTitle')} okLabel={t('submodules.manage.updateOk')}
      text={t('submodules.manage.forceText')} onOk={doUpdate} onClose={() => setConfirmForce(false)} />}
  </>
}
