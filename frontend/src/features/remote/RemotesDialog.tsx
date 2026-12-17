import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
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
  const [tab, setTab] = useState<Tabs>('remotes')
  const [busy, setBusy] = useState(false)
  const [bgWaiting, setBgWaiting] = useState(false)
  useEffect(() => onBgWaiting(setBgWaiting), [])
  return (
    <Dialog title="Remotes" xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<Button disabled={busy} onClick={onClose}>Close</Button>}>
      <TabList size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as Tabs)}>
        <Tab value="remotes" disabled={busy}>Remotes</Tab>
        <Tab value="pull" disabled={busy}>Default pull</Tab>
      </TabList>
      {busy && bgWaiting && <div className="muted">Waiting for the background fetch to finish…</div>}
      {tab === 'remotes' ? <RemotesTab busy={busy} setBusy={setBusy} /> : <DefaultPullTab busy={busy} setBusy={setBusy} />}
    </Dialog>
  )
}

function RemotesTab({ busy, setBusy }: { busy: boolean; setBusy: (b: boolean) => void }) {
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
        <div className="remotes-names" role="listbox" aria-label="Remotes">
          {remotes.length === 0 && !error && <div className="muted">No remotes configured.</div>}
          {remotes.map(r => (
            <button key={r.name} type="button" role="option" aria-selected={r.name === current?.name} disabled={busy}
              className={'remotes-item' + (r.name === current?.name ? ' selected' : '')} onClick={() => setSelected(r.name)}>
              <span className="remote-name">{r.name}</span>
              <span className="remote-url" title={r.fetchUrl}>{r.fetchUrl}</span>
            </button>
          ))}
        </div>
        <div className="remotes-add">
          <Input placeholder="name" value={newName} disabled={busy} onChange={(_, d) => setNewName(d.value)} />
          <Input placeholder="URL" value={newUrl} disabled={busy} onChange={(_, d) => setNewUrl(d.value)} />
          <Button icon={<AddRegular />} disabled={busy || !newName.trim() || !newUrl.trim()}
            onClick={async () => {
              const name = newName.trim()
              if (await act(() => api.addRemote(name, newUrl.trim()))) { setNewName(''); setNewUrl(''); setSelected(name) }
            }}>Add</Button>
        </div>
      </div>
      <div className="remotes-right">
        {current
          ? <RemoteDetail key={current.name} remote={current} busy={busy} act={act} onRenamed={setSelected} />
          : <div className="muted">Select or add a remote.</div>}
      </div>
    </div>
  )
}

function RemoteDetail({ remote, busy, act, onRenamed }: {
  remote: Remote; busy: boolean; act: (fn: () => Promise<void>) => Promise<boolean>; onRenamed: (name: string) => void
}) {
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
        <Field label="Name" className="grow">
          <Input value={name} disabled={busy} onChange={(_, d) => setName(d.value)} />
        </Field>
        <Button disabled={busy || !trimmed || trimmed === remote.name || plan.length > 0}
          title={plan.length > 0 ? 'Save or discard the other changes first' : undefined}
          onClick={async () => { if (await act(() => api.renameRemote(remote.name, trimmed))) onRenamed(trimmed) }}>Rename</Button>
      </div>
      <Field label="URL">
        <Input value={form.url} disabled={busy} onChange={(_, d) => setForm(f => ({ ...f, url: d.value }))} />
      </Field>
      <Field label="Push URL">
        <Checkbox label="Use a separate push URL" checked={form.separatePush} disabled={busy}
          onChange={(_, d) => setForm(f => ({ ...f, separatePush: !!d.checked, pushUrl: d.checked && !f.pushUrl.trim() ? f.url : f.pushUrl }))} />
        {form.separatePush && <Input value={form.pushUrl} disabled={busy} placeholder="Push URL" onChange={(_, d) => setForm(f => ({ ...f, pushUrl: d.value }))} />}
      </Field>
      <Field label="Fetch refspecs" hint="One per line">
        <Textarea rows={3} resize="vertical" value={form.refspecs} disabled={busy} onChange={(_, d) => setForm(f => ({ ...f, refspecs: d.value }))} />
      </Field>
      {confirm ? (
        <div className="remote-row">
          <span className="grow">{confirm === 'remove'
            ? `Remove remote “${remote.name}”? Its remote-tracking branches are deleted.`
            : `Delete remote-tracking branches of “${remote.name}” that no longer exist on the remote?`}</span>
          <Button appearance="primary" className="btn-danger" disabled={busy}
            onClick={() => {
              const c = confirm
              dontAsk.commit()
              setConfirm('')
              if (c === 'remove') removeIt()
              else setPruning(true)
            }}>{confirm === 'remove' ? 'Remove' : 'Prune'}</Button>
          <Button disabled={busy} onClick={() => setConfirm('')}>Cancel</Button>
          {dontAsk.checkbox}
        </div>
      ) : (
        <div className="remote-row">
          <Button appearance="primary" disabled={busy || plan.length === 0} onClick={save}>Save</Button>
          <Button disabled={busy} onClick={() => askPrune(() => setConfirm('prune'), () => setPruning(true))}>Prune stale branches</Button>
          <Button disabled={busy} onClick={() => askRemove(() => setConfirm('remove'), removeIt)}>Remove…</Button>
        </div>
      )}
      {pruning && (
        <ProgressDialog title={`Prune ${remote.name}`} start={id => api.pruneRemote(id, remote.name)}
          onClose={() => { setPruning(false); void act(async () => {}) }} />
      )}
    </div>
  )
}

function DefaultPullTab({ busy, setBusy }: { busy: boolean; setBusy: (b: boolean) => void }) {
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
      {branches === null && !error && <Spinner size="tiny" label="Loading branches…" />}
      {branches !== null && local.length === 0 && <div className="muted">No local branches.</div>}
      {local.length > 0 && (
        <table className="push-table pull-table">
          <thead><tr><th>Branch</th><th>Upstream</th><th /></tr></thead>
          <tbody>
            {local.map(b => (
              <tr key={b.name}>
                <td><span className="push-local" title={b.name}>{b.name}</span></td>
                <td>
                  <UpstreamCombobox value={b.upstream} options={remoteNames} disabled={busy}
                    ariaLabel={`Upstream of ${b.name}`} onCommit={v => change(b, v)} />
                </td>
                <td>{b.upstreamGone && <Badge appearance="tint" color="danger" size="small">Gone</Badge>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
