import { useCallback, useEffect, useRef, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Text } from '@fluentui/react-components'
import { api, errorMessage, newOpId } from '../../api'
import type { LfsInfo, LfsLock } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { ProgressDialog } from '../remote/ProgressDialog'
import '../maintenance/maintenance.css'

type Job = 'fetch' | 'fetchAll' | 'pull'
const JOB_TITLE: Record<Job, string> = { fetch: 'LFS fetch', fetchAll: 'LFS fetch all', pull: 'LFS pull' }

/** Repository › Git LFS: tracked patterns, locks, fetch and pull. */
export function LfsDialog({ onClose }: { onClose: () => void }) {
  const { notify, refresh } = useRepo()
  const alive = useRef(true)
  const lockOp = useRef('')
  const [info, setInfo] = useState<LfsInfo | null>(null)
  const [busy, setBusy] = useState(false)
  const [pattern, setPattern] = useState('')
  const [lockable, setLockable] = useState(false)
  const [locks, setLocks] = useState<LfsLock[] | null>(null)
  const [locksBusy, setLocksBusy] = useState(false)
  const [locksNote, setLocksNote] = useState('')
  const [lockPath, setLockPath] = useState('')
  const askForceUnlock = useConfirm('lfsForceUnlock')
  const [forceLock, setForceLock] = useState<LfsLock | null>(null)
  const [job, setJob] = useState<Job | null>(null)

  const loadInfo = useCallback(() => {
    api.lfsInfo().then(i => { if (alive.current) setInfo(i) })
      .catch(e => { if (alive.current) notify(errorMessage(e), 'error') })
  }, [notify])

  const loadLocks = useCallback(async () => {
    const id = newOpId('lfslocks')
    lockOp.current = id
    setLocksBusy(true); setLocksNote('')
    try {
      const l = await api.lfsLocks(id)
      if (alive.current) setLocks(l ?? [])
    } catch (e) {
      if (alive.current) {
        const msg = errorMessage(e)
        setLocksNote(isCancelledMessage(msg) ? 'Loading locks was cancelled.' : msg)
      }
    } finally { if (alive.current) setLocksBusy(false) }
  }, [])

  useEffect(() => {
    alive.current = true
    loadInfo()
    void loadLocks()
    return () => { alive.current = false }
  }, [loadInfo, loadLocks])

  /** A local call that changes .gitattributes or hooks: busy while it runs, then reload and refresh. */
  const act = async (fn: () => Promise<void>, done?: string) => {
    if (busy) return
    setBusy(true)
    try {
      await fn()
      if (done) notify(done)
      loadInfo(); refresh()
    } catch (e) { notify(errorMessage(e), 'error') } finally { if (alive.current) setBusy(false) }
  }
  const track = () => {
    const p = pattern.trim()
    if (p === '') return
    void act(async () => { await api.lfsTrack([p], lockable); setPattern('') })
  }
  /** A lock command (network): it runs under its own operation id, so Cancel can stop it. */
  const lockCall = async (fn: (opId: string) => Promise<void>, done: string) => {
    if (busy || locksBusy) return
    const id = newOpId('lfslock')
    lockOp.current = id
    setLocksBusy(true); setLocksNote('')
    try {
      await fn(id)
      notify(done)
      if (alive.current) setLockPath('')
    } catch (e) { notify(errorMessage(e), 'error'); if (alive.current) setLocksBusy(false); return }
    // Reload under a fresh operation id, so Cancel (and Close) stop this load, not the finished command.
    if (!alive.current) return // closed while the command ran: do not start a load nobody can cancel
    await loadLocks()
  }

  if (job) {
    return <ProgressDialog<void> title={JOB_TITLE[job]} onClose={() => setJob(null)}
      start={opId => (job === 'pull' ? api.lfsPull(opId) : api.lfsFetch(opId, job === 'fetchAll'))} />
  }
  if (forceLock) {
    const l = forceLock
    return <ConfirmDialog confirmKey="lfsForceUnlock" title="Force unlock" danger okLabel="Force unlock"
      text={`Break the lock on ${l.path}${l.owner ? ` held by ${l.owner}` : ''}?\n\nThe owner may have uncommitted work on this file.`}
      onOk={() => { void lockCall(id => api.lfsUnlock(id, l.path, true), `Unlocked ${l.path}`) }} onClose={() => setForceLock(null)} />
  }

  const working = busy || locksBusy
  // Closing while only a lock call or reload runs cancels it; a local call (track, install) is never interrupted.
  const close = () => {
    if (busy) return
    if (locksBusy) api.cancelOperation(lockOp.current).catch(e => notify(errorMessage(e), 'error'))
    onClose()
  }
  return (
    <Dialog title="Git LFS" wide ignoreBackdropClick onClose={close} actions={<Button onClick={close} disabled={busy}>Close</Button>}>
      {!info ? <Text>Loading…</Text> : (
        <div className="maint-form">
          <div className="maint-row">
            <Text className="grow">{info.version}</Text>
            {!info.installed && (
              <Button disabled={busy} onClick={() => { void act(() => api.lfsInstall(), 'Git LFS hooks installed') }}>Install Git LFS hooks</Button>
            )}
          </div>
          {!info.installed && <Text className="maint-current">Git LFS is not set up for this repository yet; tracked files are not converted until the hooks are installed.</Text>}

          <Text weight="semibold">Tracked patterns</Text>
          <div className="maint-list">
            {info.patterns.length === 0 && <Text className="maint-current">No patterns are tracked.</Text>}
            {info.patterns.map(p => (
              <div className="maint-row" key={p.pattern + p.source}>
                <span className="grow maint-path">{p.pattern}{p.lockable ? ' (lockable)' : ''}</span>
                {p.source === '.gitattributes'
                  ? <Button size="small" disabled={busy} onClick={() => { void act(() => api.lfsUntrack([p.pattern])) }}>Untrack</Button>
                  : <Text className="maint-current">defined in {p.source}</Text>}
              </div>
            ))}
          </div>
          <div className="maint-row" onKeyDown={enterToSubmit(track)}>
            <Field label="Add pattern" className="grow">
              <Input value={pattern} onChange={(_, d) => setPattern(d.value)} placeholder="*.psd" disabled={busy} />
            </Field>
            <Checkbox checked={lockable} onChange={(_, d) => setLockable(!!d.checked)} disabled={busy} label="Lockable" />
            <Button appearance="primary" disabled={busy || pattern.trim() === ''} onClick={track}>Track</Button>
          </div>
          <Text className="maint-current">Commit .gitattributes to share the tracked patterns.</Text>

          <Text weight="semibold">Locks</Text>
          {locksBusy && <div className="maint-row"><Text className="grow">Contacting the LFS server…</Text>
            <Button size="small" onClick={() => { api.cancelOperation(lockOp.current).catch(e => notify(errorMessage(e), 'error')) }}>Cancel</Button></div>}
          {locksNote !== '' && <MessageBar intent="warning"><MessageBarBody>{locksNote}</MessageBarBody></MessageBar>}
          <div className="maint-list">
            {locks && locks.length === 0 && !locksBusy && (
              <Text className="maint-current">No locks. Locks need an LFS server; a remote without one always shows none.</Text>
            )}
            {(locks ?? []).map(l => (
              <div className="maint-row" key={l.id}>
                <span className="grow"><span className="maint-path">{l.path}</span><br /><Text className="maint-current">{l.owner} {l.lockedAt}</Text></span>
                <Button size="small" disabled={working} onClick={() => { void lockCall(id => api.lfsUnlock(id, l.path, false), `Unlocked ${l.path}`) }}>Unlock</Button>
                <Button size="small" disabled={working} onClick={() => askForceUnlock(() => setForceLock(l), () => { void lockCall(id => api.lfsUnlock(id, l.path, true), `Unlocked ${l.path}`) })}>Force unlock…</Button>
              </div>
            ))}
          </div>
          <div className="maint-row" onKeyDown={enterToSubmit(() => { const p = lockPath.trim(); if (p) void lockCall(id => api.lfsLock(id, p), `Locked ${p}`) })}>
            <Field label="Lock file" className="grow">
              <Input value={lockPath} onChange={(_, d) => setLockPath(d.value)} placeholder="path/to/file.psd" disabled={working} />
            </Field>
            <Button disabled={working || lockPath.trim() === ''} onClick={() => { const p = lockPath.trim(); void lockCall(id => api.lfsLock(id, p), `Locked ${p}`) }}>Lock file…</Button>
            <Button disabled={working} onClick={() => { void loadLocks() }}>Refresh</Button>
          </div>

          <Text weight="semibold">Objects</Text>
          <div className="maint-actions">
            <Button disabled={working} onClick={() => setJob('fetch')}>Fetch</Button>
            <Button disabled={working} onClick={() => setJob('fetchAll')}>Fetch all</Button>
            <Button disabled={working} onClick={() => setJob('pull')}>Pull</Button>
          </div>
        </div>
      )}
    </Dialog>
  )
}
