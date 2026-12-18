import { useEffect, useRef, useState } from 'react'
import { Button, MessageBar, MessageBarActions, MessageBarBody, Spinner } from '@fluentui/react-components'
import { DismissRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, newOpId } from '../../api'
import { tk } from '../../i18n'
import type { UpdatePrefs, UpdateResult } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { bannerKind, updateMessage } from './updateText'
import './updates.css'

interface Startup { prefs: UpdatePrefs; result: UpdateResult | null }

/**
 * The startup read and automatic check, shared by every mount: React StrictMode runs the effect twice,
 * and the check must be sent once. In "ask" and "off" mode nothing is sent (the Go gate refuses it too).
 * An automatic check never shows an error: it goes to the console.
 */
let startup: Promise<Startup | null> | null = null
function runStartup(): Promise<Startup | null> {
  startup ??= api.getUpdateSettings().then(async (prefs): Promise<Startup> => {
    if (prefs.mode !== 'on') return { prefs, result: null }
    const result = await api.checkForUpdates(newOpId('update'), false).catch(e => { console.error(errorMessage(e)); return null })
    return { prefs, result }
  }).catch(e => { console.error(errorMessage(e)); return null })
  return startup
}

function resultText(r: UpdateResult): string {
  const m = updateMessage(r)
  return tk(m.key, m.key, m.params)
}

/** Under the setup banner: the first-run question (nothing is sent before the answer) and the "update available" notice. */
export function UpdateBanner() {
  const { t } = useTranslation()
  const alive = useRef(true)
  const busy = useRef(false)
  const [mode, setMode] = useState<'ask' | 'on' | 'off'>('off')
  const [result, setResult] = useState<UpdateResult | null>(null)
  const [oneOff, setOneOff] = useState(false)
  const [hidden, setHidden] = useState(false)
  const [working, setWorking] = useState(false)
  const [error, setError] = useState('')
  const [notesOpen, setNotesOpen] = useState(false)

  useEffect(() => {
    alive.current = true
    void runStartup().then(s => {
      if (!alive.current || !s) return
      setMode(s.prefs.mode)
      setResult(s.result)
    })
    return () => { alive.current = false }
  }, [])

  // Runs one action at a time; a failure shows inline in the banner.
  const act = async (fn: () => Promise<void>) => {
    if (busy.current) return
    busy.current = true; setWorking(true); setError('')
    try { await fn() } catch (e) {
      const m = errorMessage(e)
      if (alive.current && !isCancelledMessage(m)) setError(m)
    } finally { busy.current = false; if (alive.current) setWorking(false) }
  }
  const enable = () => act(async () => {
    await api.setUpdateMode('on')
    if (alive.current) { setMode('on'); setOneOff(false) }
    const r = await api.checkForUpdates(newOpId('update'), false)
    if (alive.current) setResult(r)
  })
  const decline = () => act(async () => {
    await api.setUpdateMode('off')
    if (alive.current) setMode('off')
  })
  const checkNow = () => act(async () => {
    const r = await api.checkForUpdates(newOpId('update'), true)
    if (alive.current) { setResult(r); setOneOff(true) }
  })
  const skip = (latest: string) => act(async () => {
    await api.skipUpdateVersion(latest)
    if (alive.current) setHidden(true)
  })
  const openUrl = (url: string) => act(() => api.openUrl(url))

  if (hidden) return null
  // A one-off check made while still asking shows its release even though the mode is not "on".
  const kind = oneOff && mode === 'ask' && result?.available ? bannerKind('on', result) : bannerKind(mode, result)
  const close = <Button appearance="transparent" size="small" icon={<DismissRegular />} title={t('common.close')} onClick={() => setHidden(true)} />

  if (kind === 'ask') {
    return (
      <MessageBar intent="info" layout="multiline" className="update-banner">
        <MessageBarBody>
          {t('updates.askText')}
          {result && !result.available && <div>{resultText(result)}</div>}
          {error && <div className="update-error">{error}</div>}
        </MessageBarBody>
        <MessageBarActions containerAction={close}>
          {working && <Spinner size="tiny" />}
          <Button size="small" appearance="primary" disabled={working} onClick={() => void enable()}>{t('updates.enable')}</Button>
          <Button size="small" disabled={working} onClick={() => void checkNow()}>{t('updates.checkNow')}</Button>
          <Button size="small" disabled={working} onClick={() => void decline()}>{t('updates.decline')}</Button>
        </MessageBarActions>
      </MessageBar>
    )
  }
  if (kind === 'available' && result) {
    return (
      <>
        <MessageBar intent="info" layout="multiline" className="update-banner">
          <MessageBarBody>
            {t('updates.bannerText', { version: result.latest })}
            {error && <div className="update-error">{error}</div>}
          </MessageBarBody>
          <MessageBarActions containerAction={close}>
            {result.notes && <Button size="small" disabled={working} onClick={() => setNotesOpen(true)}>{t('updates.whatsNew')}</Button>}
            {result.url && <Button size="small" appearance="primary" disabled={working} onClick={() => void openUrl(result.url)}>{t('updates.downloadPage')}</Button>}
            <Button size="small" disabled={working} onClick={() => void skip(result.latest)}>{t('updates.skipVersion')}</Button>
          </MessageBarActions>
        </MessageBar>
        {notesOpen && (
          <Dialog title={t('updates.notesTitle', { version: result.latest })} wide onClose={() => setNotesOpen(false)}
                  actions={<Button appearance="primary" onClick={() => setNotesOpen(false)}>{t('common.close')}</Button>}>
            <pre className="update-notes">{result.notes}</pre>
          </Dialog>
        )}
      </>
    )
  }
  return null
}
