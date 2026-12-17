import { useEffect, useRef, useState } from 'react'
import { Button, Dropdown, Field, MessageBar, MessageBarBody, Option, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { TrackingResult } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useRemotesState } from '../remote/remoteControls'
import '../maintenance/maintenance.css'

/** Tools › Create local tracking branches: one local branch per remote branch that has none yet. */
export function TrackingBranchesDialog({ onClose }: { onClose: () => void }) {
  const { notify, refresh } = useRepo()
  const { remotes, error: remotesError } = useRemotesState()
  const alive = useRef(true)
  const [remoteName, setRemoteName] = useState('')
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<TrackingResult | null>(null)
  const [error, setError] = useState('')

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => { if (remotesError) notify(remotesError, 'error') }, [remotesError, notify])

  const remote = remoteName || remotes[0]?.name || ''
  const create = async () => {
    if (busy || !remote) return
    setBusy(true); setError(''); setResult(null)
    try {
      const res = await api.createTrackingBranches(remote)
      if (alive.current) setResult(res)
      refresh()
    } catch (e) { if (alive.current) setError(errorMessage(e)) } finally { if (alive.current) setBusy(false) }
  }

  return (
    <Dialog title="Create local tracking branches" wide ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button disabled={busy} onClick={onClose}>Close</Button>
      <Button appearance="primary" disabled={busy || !remote} onClick={() => void create()}>Create</Button></>}>
      <div className="maint-form">
        <Text className="maint-current">Creates a local branch for every branch of the remote that has no local branch of the same name. The checked-out branch does not change.</Text>
        <Field label="Remote">
          <Dropdown disabled={busy} value={remote} selectedOptions={[remote]} onOptionSelect={(_, d) => { setRemoteName(d.optionValue ?? ''); setResult(null) }}>
            {remotes.map(r => <Option key={r.name} value={r.name}>{r.name}</Option>)}
          </Dropdown>
        </Field>
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
        {result && <div className="maint-list">
          {result.created.length === 0 && result.skipped.length === 0 && <Text>The remote has no branches.</Text>}
          {result.created.map(n => <Text key={`c:${n}`}>Created: {n}</Text>)}
          {result.skipped.map(s => <Text key={`s:${s.name}`}>Skipped: {s.name} — {s.reason}</Text>)}
        </div>}
      </div>
    </Dialog>
  )
}
