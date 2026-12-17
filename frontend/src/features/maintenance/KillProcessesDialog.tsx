import { useEffect, useState } from 'react'
import { Button, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { GitProcess } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ageText, killConfirmFor, processLabel } from './maintenanceText'
import './maintenance.css'

/** Repository › Maintenance › Kill git processes: stops the git commands the app started. */
export function KillProcessesDialog({ onClose, onLockFound }: { onClose: () => void; onLockFound: () => void }) {
  const { notify, refresh } = useRepo()
  const [procs, setProcs] = useState<GitProcess[] | null>(null)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false) // the last refresh failed (reported once per run of failures)

  useEffect(() => {
    let alive = true
    let reported = false
    const load = () => api.runningGitProcesses().then(l => {
      if (alive) { setProcs(l ?? []); reported = false; setFailed(false) }
    }).catch(e => {
      if (!alive) return
      setFailed(true)
      if (!reported) { reported = true; notify(errorMessage(e), 'error') }
    })
    void load()
    const t = window.setInterval(() => { void load() }, 1000)
    return () => { alive = false; window.clearInterval(t) }
  }, [notify])

  const kill = async () => {
    setBusy(true)
    try {
      const n = await api.killGitProcesses()
      notify(`Stopped ${n} git process(es)`)
      refresh()
      let lockFound = false
      try { lockFound = (await api.indexLock()).exists } catch (e) { notify(errorMessage(e), 'error') }
      if (lockFound) onLockFound(); else onClose()
    } catch (e) {
      notify(errorMessage(e), 'error'); setBusy(false)
    }
  }

  if (confirm) {
    return <ConfirmDialog confirmKey="killGitProcesses" title="Kill git processes" text={killConfirmFor(procs ?? [])} okLabel="Kill" danger
                          onOk={() => void kill()} onClose={() => setConfirm(false)} />
  }
  const now = Date.now()
  return (
    <Dialog title="Kill git processes" onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>Close</Button>
      <Button appearance="primary" className="btn-danger" disabled={busy || !procs || procs.length === 0}
              onClick={() => setConfirm(true)}>Kill all</Button></>}>
      <div className="maint-form">
        {procs && procs.length === 0 && <Text>No git command started by the app is running.</Text>}
        {procs && procs.length > 0 && (
          <div className="maint-list">
            {procs.map(p => (
              <div key={p.id} className="maint-proc">
                <div className="maint-proc-cmd">{processLabel(p)}</div>
                <div className="maint-proc-meta">{p.dir} · started {ageText(p.started / 1000, now)}</div>
              </div>
            ))}
          </div>
        )}
        {failed && <Text className="maint-current">The list could not be refreshed.</Text>}
      </div>
    </Dialog>
  )
}
