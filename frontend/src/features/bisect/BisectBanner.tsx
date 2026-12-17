import { useEffect, useState } from 'react'
import { Button, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle, Spinner } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { requestHistoryJump } from '../../state/historyJump'
import { BisectRunDialog } from './BisectRunDialog'
import { BisectResetConfirm, useBisectLoad, useBisectMark, useStopBisect } from './BisectShared'
import { bisectMenuModel, bisectTitle, verdictLabel } from './bisectText'
import './bisect.css'

/** Shown while a bisect is in progress: remaining steps, the first bad commit, mark / run / stop. */
export function BisectBanner() {
  const { status } = useRepo()
  const { info: b, loading, error } = useBisectLoad()
  const mark = useBisectMark()
  const stop = useStopBisect()
  const [busy, setBusy] = useState(false)
  const [runOpen, setRunOpen] = useState(false)
  const [logOpen, setLogOpen] = useState(false)
  const [stopOpen, setStopOpen] = useState(false)
  const [subject, setSubject] = useState('')

  // Subject of the first bad commit when found, else of the commit being tested (best effort).
  const shown = b ? (b.firstBad || b.current) : ''
  useEffect(() => {
    setSubject('')
    if (!shown) return
    let live = true
    api.getCommitDetail(shown).then(d => { if (live) setSubject(d.commit.subject) }, () => {})
    return () => { live = false }
  }, [shown])

  if (!status?.bisecting) return null
  // Loading, or the session info failed to load: still offer a way out.
  if (!b) {
    return (
      <MessageBar intent="info" layout="multiline" className="branches-banner">
        <MessageBarBody><MessageBarTitle>Bisecting</MessageBarTitle>{error && !loading && 'The bisect state could not be read.'}</MessageBarBody>
        <MessageBarActions>
          <Button size="small" onClick={() => stop(() => setStopOpen(true))}>Stop bisect…</Button>
        </MessageBarActions>
        {stopOpen && <BisectResetConfirm start="" onClose={() => setStopOpen(false)} />}
      </MessageBar>
    )
  }
  const canRun = !bisectMenuModel(true, b, status.state).find(i => i.id === 'run')!.disabled
  const verdict = async (v: 'good' | 'bad' | 'skip') => {
    setBusy(true)
    try { await mark('', v) } finally { setBusy(false) }
  }
  const what = b.firstBad ? `First ${b.termBad} commit: ` : 'Current: '
  return (
    <MessageBar intent="info" layout="multiline" className="branches-banner">
      <MessageBarBody>
        <MessageBarTitle>{bisectTitle(b)}</MessageBarTitle>
        {shown && `${what}${shown.slice(0, 8)} ${subject}`}
      </MessageBarBody>
      <MessageBarActions>
        {busy && <Spinner size="tiny" />}
        <Button size="small" disabled={busy} onClick={() => { void verdict('good') }}>{verdictLabel(b, 'good')}</Button>
        <Button size="small" disabled={busy} onClick={() => { void verdict('bad') }}>{verdictLabel(b, 'bad')}</Button>
        <Button size="small" disabled={busy} onClick={() => { void verdict('skip') }}>{verdictLabel(b, 'skip')}</Button>
        <Button size="small" disabled={busy || !canRun} onClick={() => setRunOpen(true)}>Run script…</Button>
        {b.firstBad && <Button size="small" disabled={busy} onClick={() => requestHistoryJump(b.firstBad)}>Show in history</Button>}
        <Button size="small" appearance="subtle" disabled={busy} onClick={() => setLogOpen(true)}>Log</Button>
        <Button size="small" disabled={busy} onClick={() => stop(() => setStopOpen(true))}>Stop bisect…</Button>
      </MessageBarActions>
      {runOpen && <BisectRunDialog termBad={b.termBad} termGood={b.termGood} onClose={() => setRunOpen(false)} />}
      {logOpen && (
        <Dialog wide title="Bisect log" onClose={() => setLogOpen(false)} actions={<Button onClick={() => setLogOpen(false)}>Close</Button>}>
          <pre className="bisect-log">{b.log}</pre>
        </Dialog>
      )}
      {stopOpen && <BisectResetConfirm start={b.start} onClose={() => setStopOpen(false)} />}
    </MessageBar>
  )
}
