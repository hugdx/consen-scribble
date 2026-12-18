import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Badge, Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Spinner, Tab, TabList, Textarea,
} from '@fluentui/react-components'
import { AddRegular } from '@fluentui/react-icons'
import { api, errorMessage, onBgWaiting, type Branch, type Remote } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { ProgressDialog } from './ProgressDialog'
import { useRemotesState } from './remoteControls'
import { formFromRemote, mergeStoredIntoForm, planRemoteSave } from './remoteForm'
import { UpstreamCombobox } from './UpstreamCombobox'
import './remote.css'

type Tabs = 'remotes' | 'pull'

export function RemotesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<Tabs>('remotes')
  const [busy, setBusy] = useState(false)
  const [bgWaiting, setBgWaiting] = useState(false)
  useEffect(() => onBgWaiting(setBgWaiting), [])
  return (
    <Dialog title={t('remote.remotes.title')} xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<Button disabled={busy} onClick={onClose}>{t('common.close')}</Button>}>
      <TabList size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as Tabs)}>
        <Tab value="remotes" disabled={busy}>{t('remote.remotes.title')}</Tab>
        <Tab value="pull" disabled={busy}>{t('remote.remotes.defaultPull')}</Tab>
      </TabList>
      {busy && bgWaiting && <div className="muted">{t('remote.remotes.waiting')}</div>}
      {tab === 'remotes' ? <RemotesTab busy={busy} setBusy={setBusy} /> : <DefaultPullTab busy={busy} setBusy={setBusy} />}
    </Dialog>
  )
}

function RemotesTab({ busy, setBusy }: { busy: boolean; setBusy: (b: boolean) => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const { remotes, error, reload } = useRemotesState()
  const [selected, setSelected] = useState('')
  const [newName, setNewName] = useState('')
  const [newUrl, setNewUrl] = useState('')

  const current = remotes.find(r => r.name === selected) ?? remotes[0]

  /** Runs one mutation; reloads the list and refreshes the repo afterwards, notifies errors. */
  const act = async (fn: () => Promise<void>): Promise<boolean> => {
    setBusy(true)
    try { await fn(); return true } catch (e) { notify(errorMessage(e), 'error'); return false } finally {
      await reload(); refresh(); setBusy(false)
    }
  }

  return (
    <div className="remotes-split">
      <div className="remotes-left">
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
        <div className="remotes-names" role="listbox" aria-label={t('remote.remotes.title')}>
          {remotes.length === 0 && !error && <div className="muted">{t('remote.remotes.none')}</div>}
          {remotes.map(r => (
            <button key={r.name} type="button" role="option" aria-selected={r.name === current?.name} disabled={busy}
              className={'remotes-item' + (r.name === current?.name ? ' selected' : '')} onClick={() => setSelected(r.name)}>
              <span className="remote-name">{r.name}</span>
              <span className="remote-url" title={r.fetchUrl}>{r.fetchUrl}</span>
            </button>
          ))}
        </div>
        <div className="remotes-add">
          <Input placeholder={t('remote.remotes.namePlaceholder')} value={newName} disabled={busy} onChange={(_, d) => setNewName(d.value)} />
          <Input placeholder={t('remote.remotes.url')} value={newUrl} disabled={busy} onChange={(_, d) => setNewUrl(d.value)} />
          <Button icon={<AddRegular />} disabled={busy || !newName.trim() || !newUrl.trim()}
            onClick={async () => {
              const name = newName.trim()
              if (await act(() => api.addRemote(name, newUrl.trim()))) { setNewName(''); setNewUrl(''); setSelected(name) }
            }}>{t('remote.remotes.add')}</Button>
        </div>
      </div>
      <div className="remotes-right">
        {current
          ? <RemoteDetail key={current.name} remote={current} busy={busy} act={act} onRenamed={setSelected} />
          : <div className="muted">{t('remote.remotes.selectOrAdd')}</div>}
      </div>
    </div>
  )
}

function RemoteDetail({ remote, busy, act, onRenamed }: {
  remote: Remote; busy: boolean; act: (fn: () => Promise<void>) => Promise<boolean>; onRenamed: (name: string) => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(remote.name)
  const [form, setForm] = useState(() => formFromRemote(remote))
  const [confirm, setConfirm] = useState<'' | 'remove' | 'prune'>('')
  const [pruning, setPruning] = useState(false)
  const askRemove = useConfirm('removeRemote')
  const askPrune = useConfirm('pruneRemote')
  const dontAskRemove = useDontAskAgain('removeRemote', confirm === 'remove')
  const dontAskPrune = useDontAskAgain('pruneRemote', confirm === 'prune')
  const stored = useRef(remote)

  // Reload: take a new stored value only for fields the user has not edited (unsaved edits survive).
  useEffect(() => {
    const prev = stored.current
    stored.current = remote
    setForm(f => mergeStoredIntoForm(prev, remote, f))
    setName(n => (n === prev.name ? remote.name : n))
  }, [remote])

  const plan = planRemoteSave(remote, form)
  const trimmed = name.trim()

  const removeIt = () => { void act(() => api.removeRemote(remote.name)) }
  const dontAsk = confirm === 'remove' ? dontAskRemove : dontAskPrune

  const save = () => act(async () => {
    for (const s of plan) {
      if (s.kind === 'url') await api.setRemoteURL(remote.name, s.value)
      else if (s.kind === 'pushUrl') await api.setRemotePushURL(remote.name, s.value)
      else await api.setRemoteFetchRefspecs(remote.name, s.value)
    }
  })

  return (
    <div className="remote-form">
      <div className="remote-row">
        <Field label={t('remote.remotes.name')} className="grow">
          <Input value={name} disabled={busy} onChange={(_, d) => setName(d.value)} />
        </Field>
        <Button disabled={busy || !trimmed || trimmed === remote.name || plan.length > 0}
          title={plan.length > 0 ? t('remote.remotes.saveFirst') : undefined}
          onClick={async () => { if (await act(() => api.renameRemote(remote.name, trimmed))) onRenamed(trimmed) }}>{t('remote.remotes.rename')}</Button>
      </div>
      <Field label={t('remote.remotes.url')}>
        <Input value={form.url} disabled={busy} onChange={(_, d) => setForm(f => ({ ...f, url: d.value }))} />
      </Field>
      <Field label={t('remote.remotes.pushUrl')}>
        <Checkbox label={t('remote.remotes.separatePush')} checked={form.separatePush} disabled={busy}
          onChange={(_, d) => setForm(f => ({ ...f, separatePush: !!d.checked, pushUrl: d.checked && !f.pushUrl.trim() ? f.url : f.pushUrl }))} />
        {form.separatePush && <Input value={form.pushUrl} disabled={busy} placeholder={t('remote.remotes.pushUrl')} onChange={(_, d) => setForm(f => ({ ...f, pushUrl: d.value }))} />}
      </Field>
      <Field label={t('remote.remotes.refspecs')} hint={t('remote.remotes.refspecsHint')}>
        <Textarea rows={3} resize="vertical" value={form.refspecs} disabled={busy} onChange={(_, d) => setForm(f => ({ ...f, refspecs: d.value }))} />
      </Field>
      {confirm ? (
        <div className="remote-row">
          <span className="grow">{confirm === 'remove'
            ? t('remote.remotes.removeConfirm', { name: remote.name })
            : t('remote.remotes.pruneConfirm', { name: remote.name })}</span>
          <Button appearance="primary" className="btn-danger" disabled={busy}
            onClick={() => {
              const c = confirm
              dontAsk.commit()
              setConfirm('')
              if (c === 'remove') removeIt()
              else setPruning(true)
            }}>{confirm === 'remove' ? t('remote.remotes.remove') : t('remote.remotes.prune')}</Button>
          <Button disabled={busy} onClick={() => setConfirm('')}>{t('common.cancel')}</Button>
          {dontAsk.checkbox}
        </div>
      ) : (
        <div className="remote-row">
          <Button appearance="primary" disabled={busy || plan.length === 0} onClick={save}>{t('common.save')}</Button>
          <Button disabled={busy} onClick={() => askPrune(() => setConfirm('prune'), () => setPruning(true))}>{t('remote.remotes.pruneStale')}</Button>
          <Button disabled={busy} onClick={() => askRemove(() => setConfirm('remove'), removeIt)}>{t('remote.remotes.removeEllipsis')}</Button>
        </div>
      )}
      {pruning && (
        <ProgressDialog title={t('remote.remotes.pruneTitle', { name: remote.name })} start={id => api.pruneRemote(id, remote.name)}
          onClose={() => { setPruning(false); void act(async () => {}) }} />
      )}
    </div>
  )
}

function DefaultPullTab({ busy, setBusy }: { busy: boolean; setBusy: (b: boolean) => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const { remotes } = useRemotesState()
  const [branches, setBranches] = useState<Branch[] | null>(null)
  const [error, setError] = useState('')

  const load = useCallback(() => {
    api.listBranches().then(b => { setBranches(b ?? []); setError('') }).catch(e => setError(errorMessage(e)))
  }, [])
  useEffect(load, [load])

  const local = useMemo(() => (branches ?? []).filter(b => !b.isRemote), [branches])
  const remoteNames = useMemo(() => {
    const heads = new Set(remotes.map(r => `${r.name}/HEAD`))
    return (branches ?? []).filter(b => b.isRemote && !heads.has(b.name)).map(b => b.name)
  }, [branches, remotes])

  const change = async (b: Branch, value: string): Promise<boolean> => {
    setBusy(true)
    try {
      if (value === '') await api.unsetUpstream(b.name)
      else await api.setUpstream(b.name, value)
      return true
    } catch (e) {
      notify(errorMessage(e), 'error')
      return false
    } finally {
      load(); refresh(); setBusy(false)
    }
  }

  return (
    <div className="remote-list">
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      {branches === null && !error && <Spinner size="tiny" label={t('remote.remotes.loadingBranches')} />}
      {branches !== null && local.length === 0 && <div className="muted">{t('remote.remotes.noLocal')}</div>}
      {local.length > 0 && (
        <table className="push-table pull-table">
          <thead><tr><th>{t('remote.remotes.colBranch')}</th><th>{t('remote.remotes.colUpstream')}</th><th /></tr></thead>
          <tbody>
            {local.map(b => (
              <tr key={b.name}>
                <td><span className="push-local" title={b.name}>{b.name}</span></td>
                <td>
                  <UpstreamCombobox value={b.upstream} options={remoteNames} disabled={busy}
                    ariaLabel={t('remote.remotes.upstreamOf', { name: b.name })} onCommit={v => change(b, v)} />
                </td>
                <td>{b.upstreamGone && <Badge appearance="tint" color="danger" size="small">{t('remote.remotes.gone')}</Badge>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
