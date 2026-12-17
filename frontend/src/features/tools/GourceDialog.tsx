import { useEffect, useRef, useState } from 'react'
import { Button, Field, Input, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import '../maintenance/maintenance.css'

export const GOURCE_MISSING = 'Gource was not found. Install it (https://gource.io) and make sure it is on PATH.'

/** Tools › Gource: a repository history visualisation in its own window. */
export function GourceDialog({ onClose }: { onClose: () => void }) {
  const { notify } = useRepo()
  const alive = useRef(true)
  const [path, setPath] = useState<string | null>(null) // null while looking
  const [extra, setExtra] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    alive.current = true
    api.gourcePath().then(p => { if (alive.current) setPath(p) })
      .catch(e => { if (alive.current) { setPath(''); notify(errorMessage(e), 'error') } })
    return () => { alive.current = false }
  }, [notify])

  const start = async () => {
    if (busy || !path) return
    setBusy(true)
    try { await api.runGource(extra.trim()); onClose() } catch (e) { notify(errorMessage(e), 'error') } finally { if (alive.current) setBusy(false) }
  }
  const missing = path === ''
  return (
    <Dialog title="Gource" ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{missing ? 'Close' : 'Cancel'}</Button>
      {!missing && <Button appearance="primary" disabled={busy || path === null} onClick={() => { void start() }}>Start</Button>}</>}>
      {path === null && <Text>Looking for Gource…</Text>}
      {missing && <Text className="pre-wrap">{GOURCE_MISSING}</Text>}
      {path && (
        <div className="maint-form" onKeyDown={enterToSubmit(() => { void start() })}>
          <Text className="maint-path">{path}</Text>
          <Field label="Extra arguments" hint="Separated by spaces; quotes are not supported.">
            <Input value={extra} onChange={(_, d) => setExtra(d.value)} placeholder="--seconds-per-day 0.5" disabled={busy} />
          </Field>
        </div>
      )}
    </Dialog>
  )
}
