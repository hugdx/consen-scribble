import { useEffect, useMemo, useRef, useState } from 'react'
import { Button, Checkbox, Dropdown, Field, Input, MessageBar, MessageBarBody, Option, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { BranchDeleteFailure, ObsoleteBranch } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useRemotesState } from '../remote/remoteControls'
import { DEFAULT_PROTECTED, obsoleteConfirmLines, obsoleteKey, obsoleteSummary, splitObsolete } from './toolsText'
import '../maintenance/maintenance.css'
import { useTranslation } from 'react-i18next'

/** What a list was searched with. Any change to the fields drops the list, so stale names are never sent. */
interface Listed { into: string; names: ObsoleteBranch[] }

/** Tools › Delete obsolete branches: branches merged into a target, local (merged-only delete) and optionally remote. */
export function ObsoleteBranchesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { status, notify, refresh } = useRepo()
  const { remotes, error: remotesError } = useRemotesState()
  const alive = useRef(true)
  const req = useRef(0)
  const [into, setInto] = useState(status && !status.detached ? status.branch : '')
  const [days, setDays] = useState('0')
  const [protectedRe, setProtectedRe] = useState(DEFAULT_PROTECTED)
  const [withRemote, setWithRemote] = useState(false)
  const [remoteName, setRemoteName] = useState('')
  const [listed, setListed] = useState<Listed | null>(null)
  const [checked, setChecked] = useState<Set<string>>(new Set())
  const [failures, setFailures] = useState<BranchDeleteFailure[]>([])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const askDelete = useConfirm('deleteObsoleteBranches')
  const [remoteDelete, setRemoteDelete] = useState<string[] | null>(null)

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => { if (remotesError) notify(remotesError, 'error') }, [remotesError, notify])

  const remote = remoteName || remotes[0]?.name || ''
  const daysNum = /^\d+$/.test(days.trim()) ? Number(days.trim()) : null
  const fieldsOk = daysNum !== null && protectedRe !== '' && (!withRemote || remote !== '')
  const canSearch = !busy && fieldsOk

  // Editing a field invalidates the list (and any search still in flight).
  const edit = <T,>(set: (v: T) => void) => (v: T) => { req.current++; set(v); setListed(null); setChecked(new Set()); setFailures([]); setError('') }

  // `force` skips the busy check only: runDelete calls it while its own busy flag is still set.
  const search = async (keepFailures = false, force = false) => {
    if (!fieldsOk || daysNum === null || (busy && !force)) return
    const id = ++req.current
    const target = into.trim()
    setBusy(true); setError(''); setListed(null)
    if (!keepFailures) setFailures([])
    try {
      const names = (await api.obsoleteBranches({ into: target, olderThanDays: daysNum, remote: withRemote ? remote : '', protected: protectedRe })) ?? []
      if (!alive.current || id !== req.current) return
      setListed({ into: target, names }); setChecked(new Set(names.map(obsoleteKey)))
    } catch (e) { if (alive.current && id === req.current) setError(errorMessage(e)) } finally { if (alive.current) setBusy(false) }
  }

  const chosen = useMemo(() => (listed ? listed.names.filter(b => checked.has(obsoleteKey(b))).map(obsoleteKey) : []), [listed, checked])
  const split = useMemo(() => (listed ? splitObsolete(chosen, listed.names) : { local: [], remote: [] }), [listed, chosen])

  const runDelete = async () => {
    if (!listed || busy || chosen.length === 0) return
    const { local, remote: remoteNames } = split
    setBusy(true); setError(''); setFailures([])
    let failed: BranchDeleteFailure[] = []
    try {
      if (local.length > 0) {
        const res = await api.deleteMergedBranches(listed.into, local)
        failed = res.failed ?? []
        if (!alive.current) return
        setFailures(failed)
        if ((res.deleted ?? []).length > 0) notify(t('tools.obsolete.deleted', { n: res.deleted.length }))
      }
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
      refresh()
      if (alive.current) setBusy(false)
      return
    }
    refresh()
    if (!alive.current) return
    if (remoteNames.length > 0) { setRemoteDelete(remoteNames); setBusy(false); return }
    await search(true, true)
  }

  const toggle = (name: string, on: boolean) => setChecked(c => { const n = new Set(c); if (on) n.add(name); else n.delete(name); return n })
  const all = listed !== null && listed.names.length > 0 && checked.size === listed.names.length

  const confirmText = t('tools.obsolete.willDelete', { summary: obsoleteSummary(listed ? listed.names.filter(b => checked.has(obsoleteKey(b))) : []), lines: obsoleteConfirmLines(split).join('\n') })
    + (split.remote.length > 0 ? `\n\n${t('tools.obsolete.remoteNote', { remote: remote || t('tools.obsolete.theirRemote') })}` : '')
    + (split.local.length > 0 ? `\n\n${t('tools.obsolete.localNote', { into: listed?.into || 'HEAD' })}` : '')

  return <>
    <Dialog title={t('tools.obsolete.title')} xwide ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.close')}</Button>
      <Button appearance="primary" className="btn-danger" disabled={busy || chosen.length === 0} onClick={() => askDelete(() => setConfirm(true), () => { void runDelete() })}>{t('tools.obsolete.deleteButton')}</Button></>}>
      <div className="maint-split">
        <Text className="maint-current">{t('tools.obsolete.intro')}</Text>
        <div className="maint-bar">
          <Field label={t('tools.obsolete.mergedInto')}>
            <Input value={into} disabled={busy} onChange={(_, d) => edit(setInto)(d.value)} onKeyDown={enterToSubmit(() => void search())} />
          </Field>
          <Field label={t('tools.obsolete.olderThan')} validationState={daysNum === null ? 'error' : 'none'}>
            <Input type="number" min={0} value={days} disabled={busy} onChange={(_, d) => edit(setDays)(d.value)} onKeyDown={enterToSubmit(() => void search())} />
          </Field>
          <Field label={t('tools.obsolete.protected')}>
            <Input value={protectedRe} disabled={busy} onChange={(_, d) => edit(setProtectedRe)(d.value)} onKeyDown={enterToSubmit(() => void search())} />
          </Field>
        </div>
        <div className="maint-bar">
          <Checkbox checked={withRemote} disabled={busy} label={t('tools.obsolete.alsoRemote')} onChange={(_, d) => edit(setWithRemote)(!!d.checked)} />
          <Dropdown disabled={busy || !withRemote} value={remote} selectedOptions={[remote]} aria-label={t('hosting.remote')}
                    onOptionSelect={(_, d) => edit(setRemoteName)(d.optionValue ?? '')}>
            {remotes.map(r => <Option key={r.name} value={r.name}>{r.name}</Option>)}
          </Dropdown>
          <Button appearance="primary" disabled={!canSearch} onClick={() => void search()}>{t('hosting.search.search')}</Button>
        </div>
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
        {failures.length > 0 && (
          <MessageBar intent="warning"><MessageBarBody className="remote-error">
            {t('tools.obsolete.notDeleted', { list: failures.map(f => `${f.name} — ${f.error}`).join('\n') })}
          </MessageBarBody></MessageBar>
        )}
        {busy && !listed && <Text className="maint-current">{t('tools.obsolete.working')}</Text>}
        {listed && listed.names.length === 0 && <Text>{t('tools.obsolete.none')}</Text>}
        {listed && listed.names.length > 0 && <>
          <Text className="maint-current">{t('tools.obsolete.selected', { summary: obsoleteSummary(listed.names), n: chosen.length })}</Text>
          <div className="maint-tablewrap">
            <table className="maint-table">
              <thead><tr>
                <th><Checkbox checked={all} aria-label={t('tools.obsolete.selectAll')} disabled={busy}
                              onChange={(_, d) => setChecked(d.checked ? new Set(listed.names.map(obsoleteKey)) : new Set())} /></th>
                <th>{t('build.colName')}</th><th>{t('tools.obsolete.colDate')}</th><th>{t('maintenance.lost.colAuthor')}</th><th>{t('maintenance.lost.colSubject')}</th>
              </tr></thead>
              <tbody>
                {listed.names.map(b => (
                  <tr key={obsoleteKey(b)}>
                    <td><Checkbox checked={checked.has(obsoleteKey(b))} disabled={busy} aria-label={b.name} onChange={(_, d) => toggle(obsoleteKey(b), !!d.checked)} /></td>
                    <td>{b.name}</td>
                    <td>{b.date > 0 ? new Date(b.date * 1000).toLocaleString() : ''}</td>
                    <td>{b.author}</td><td>{b.subject}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>}
      </div>
    </Dialog>
    {confirm && <ConfirmDialog confirmKey="deleteObsoleteBranches" danger title={t('tools.obsolete.title')} okLabel={t('maintenance.lock.delete')} text={confirmText}
      onOk={() => void runDelete()} onClose={() => setConfirm(false)} />}
    {remoteDelete && <ProgressDialog title={t('tools.obsolete.deleteRemote')} start={id => api.deleteRemoteBranches(id, remoteDelete)}
      onClose={() => { setRemoteDelete(null); refresh(); void search(true, true) }} />}
  </>
}
