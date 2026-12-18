import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, MessageBar, MessageBarActions, MessageBarBody, MessageBarTitle, Spinner } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { requestHistoryJump } from '../../state/historyJump'
import { BisectRunDialog } from './BisectRunDialog'
import { BisectResetConfirm, useBisectLoad, useBisectMark, useStopBisect } from './BisectShared'
import { bisectMenuModel } from './bisectText'
import './bisect.css'

/** Shown while a bisect is in progress: remaining steps, the first bad commit, mark / run / stop. */
export function BisectBanner() {
  const { t } = useTranslation()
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
        <MessageBarBody><MessageBarTitle>{t('bisect.banner.bisecting')}</MessageBarTitle>{error && !loading && t('bisect.banner.unreadable')}</MessageBarBody>
        <MessageBarActions>
          <Button size="small" onClick={() => stop(() => setStopOpen(true))}>{t('bisect.banner.stop')}</Button>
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
  const markText = (v: 'good' | 'bad' | 'skip') => (v === 'skip' ? t('bisect.skip') : t('bisect.markAs', { term: v === 'good' ? b.termGood : b.termBad }))
  const title = b.firstBad ? t('bisect.title.firstBad', { term: b.termBad, hash: b.firstBad.slice(0, 10) })
    : b.candidates.length > 0 ? t('bisect.title.onlySkipped', { n: b.candidates.length })
    : b.good.length === 0 && !b.bad ? t('bisect.title.markBoth', { bad: b.termBad, good: b.termGood })
    : !b.bad ? t('bisect.title.markBad', { bad: b.termBad })
    : b.good.length === 0 ? t('bisect.title.markGood', { good: b.termGood })
    : b.remaining < 0 ? t('bisect.title.markCurrent')
    : t('bisect.title.remaining', { revisions: b.remaining, steps: b.steps })
  const where = b.firstBad
    ? t('bisect.banner.firstBad', { term: b.termBad, hash: shown.slice(0, 8), subject })
    : t('bisect.banner.current', { hash: shown.slice(0, 8), subject })
  return (
    <MessageBar intent="info" layout="multiline" className="branches-banner">
      <MessageBarBody>
        <MessageBarTitle>{title}</MessageBarTitle>
        {shown && where}
      </MessageBarBody>
      <MessageBarActions>
        {busy && <Spinner size="tiny" />}
        <Button size="small" disabled={busy} onClick={() => { void verdict('good') }}>{markText('good')}</Button>
        <Button size="small" disabled={busy} onClick={() => { void verdict('bad') }}>{markText('bad')}</Button>
        <Button size="small" disabled={busy} onClick={() => { void verdict('skip') }}>{markText('skip')}</Button>
        <Button size="small" disabled={busy || !canRun} onClick={() => setRunOpen(true)}>{t('bisect.banner.runScript')}</Button>
        {b.firstBad && <Button size="small" disabled={busy} onClick={() => requestHistoryJump(b.firstBad)}>{t('bisect.banner.showInHistory')}</Button>}
        <Button size="small" appearance="subtle" disabled={busy} onClick={() => setLogOpen(true)}>{t('bisect.banner.log')}</Button>
        <Button size="small" disabled={busy} onClick={() => stop(() => setStopOpen(true))}>{t('bisect.banner.stop')}</Button>
      </MessageBarActions>
      {runOpen && <BisectRunDialog termBad={b.termBad} termGood={b.termGood} onClose={() => setRunOpen(false)} />}
      {logOpen && (
        <Dialog wide title={t('bisect.banner.logTitle')} onClose={() => setLogOpen(false)} actions={<Button onClick={() => setLogOpen(false)}>{t('common.close')}</Button>}>
          <pre className="bisect-log">{b.log}</pre>
        </Dialog>
      )}
      {stopOpen && <BisectResetConfirm start={b.start} onClose={() => setStopOpen(false)} />}
    </MessageBar>
  )
}
