import { useEffect, useRef, useState } from 'react'
import { Button, Field, MessageBar, MessageBarBody, Switch, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { conePatternWarning, parseSparseLines } from './sparseForm'
import '../maintenance/maintenance.css'

/** Repository › Sparse checkout: one folder (cone mode) or pattern per line. */
export function SparseDialog({ onClose }: { onClose: () => void }) {
  const { notify, refresh } = useRepo()
  const alive = useRef(true)
  const [enabled, setEnabled] = useState(false)
  const [cone, setCone] = useState(true)
  const [text, setText] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [warnings, setWarnings] = useState('')
  const [confirmOff, setConfirmOff] = useState(false)

  useEffect(() => {
    alive.current = true
    api.sparseList().then(s => {
      if (!alive.current) return
      setEnabled(s.enabled); setCone(s.enabled ? s.cone : true); setText((s.patterns ?? []).join('\n')); setLoaded(true)
    }).catch(e => { if (alive.current) setError(errorMessage(e)) })
    return () => { alive.current = false }
  }, [])

  /** A set or disable call: it rewrites the index, so there is no cancel and the dialog stays busy until it returns. */
  const call = async (fn: () => Promise<string | void>, done: string) => {
    if (busy) return
    setBusy(true); setError(''); setWarnings('')
    try {
      const w = await fn()
      refresh()
      if (typeof w === 'string' && w.trim() !== '') { setWarnings(w.trim()); setEnabled(true); notify(done); return }
      notify(done); onClose()
    } catch (e) { if (alive.current) setError(errorMessage(e)) } finally { if (alive.current) setBusy(false) }
  }
  const apply = () => { void call(() => api.sparseSet(parseSparseLines(text, cone), cone), 'Sparse checkout updated') }

  if (confirmOff) {
    return <ConfirmDialog title="Disable sparse checkout" text="Every file will be checked out again." okLabel="Disable"
      onOk={() => { void call(() => api.sparseDisable(), 'Sparse checkout disabled') }} onClose={() => setConfirmOff(false)} />
  }
  const offending = cone ? parseSparseLines(text, true).map(l => ({ l, w: conePatternWarning(l) })).filter(x => x.w !== '') : []
  return (
    <Dialog title="Sparse checkout" wide ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      {enabled && <Button disabled={busy} onClick={() => setConfirmOff(true)}>Disable sparse checkout</Button>}
      <Button onClick={onClose} disabled={busy}>Close</Button>
      <Button appearance="primary" disabled={busy || !loaded} onClick={apply}>Apply</Button></>}>
      <div className="maint-form">
        <Text className="maint-current">{enabled ? 'Sparse checkout is on.' : 'Sparse checkout is off: all files are checked out.'}</Text>
        <Switch checked={cone} onChange={(_, d) => setCone(d.checked)} disabled={busy} label="Cone mode (folders)" />
        <Field label={cone ? 'Folders, one per line' : 'Patterns, one per line (gitignore style)'}>
          <Textarea className="maint-textarea" rows={10} resize="vertical" value={text} disabled={busy || !loaded}
            onChange={(_, d) => setText(d.value)} placeholder={cone ? 'docs\nsrc/app' : '/*\n!/big/'} />
        </Field>
        {offending.map(x => <Text key={x.l} className="maint-error">{x.l}: {x.w}</Text>)}
        {warnings !== '' && <MessageBar intent="warning"><MessageBarBody className="pre-wrap">{warnings}</MessageBarBody></MessageBar>}
        {error !== '' && <MessageBar intent="error"><MessageBarBody className="pre-wrap">{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
