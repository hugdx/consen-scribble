import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Button, MessageBar, MessageBarActions, MessageBarBody, Spinner } from '@fluentui/react-components'
import { DismissRegular } from '@fluentui/react-icons'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, newOpId } from '../../api'
import type { UpdateResult } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useSettingsLayers } from '../../state/settings'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { sessionBanner, updateSession } from './updateSession'
import { updateMessage } from './updateText'
import './updates.css'

/**
 * The startup read and automatic check run once per app run (React StrictMode runs effects twice, and opening a
 * repository remounts the banner). The outcome goes into updateSession. In "ask" and "off" mode nothing is sent
 * (the Go gate refuses it too). An automatic check never shows an error: it goes to the console.
 */
let started = false
function runStartup() {
  if (started) return
  started = true
  void api.getUpdateSettings().then(async prefs => {
    if (prefs.mode !== 'on') { updateSession.load(prefs.mode, null); return }
    const result = await api.checkForUpdates(newOpId('update'), false).catch(e => { console.error(errorMessage(e)); return null })
    updateSession.load(prefs.mode, result)
  }).catch(e => console.error(errorMessage(e)))
}

export function resultText(r: UpdateResult, t: TFunction): string {
  const m = updateMessage(r)
  return String(t(m.key as 'updates.available', m.params as never)) // the keys are all in the catalogues: see updateSession.test.ts
}

/** Under the setup banner: the first-run question (nothing is sent before the answer) and the "update available" notice. */
export function UpdateBanner() {
  const { t } = useTranslation()
  const { readOnly } = useSettingsLayers()
  const st = useSyncExternalStore(updateSession.subscribe, updateSession.get)
  const alive = useRef(true)
  const busy = useRef(false)
  const opId = useRef('')
  const [working, setWorking] = useState(false)
  const [notesOpen, setNotesOpen] = useState(false)

  useEffect(() => {
    alive.current = true
    runStartup()
    return () => {
      alive.current = false
      // A check started from this banner is cancelled with it; its late result is ignored.
      if (opId.current) api.cancelOperation(opId.current).catch(e => console.error(errorMessage(e)))
    }
  }, [])

  // One action at a time; a failure is logged and shown in the banner.
  const act = async (fn: () => Promise<void>) => {
    if (busy.current) return
    busy.current = true; setWorking(true); updateSession.setError('')
    try { await fn() } catch (e) {
      const m = errorMessage(e)
      if (!isCancelledMessage(m)) { console.error(m); updateSession.setError(m) }
    } finally { busy.current = false; opId.current = ''; if (alive.current) setWorking(false) }
  }
  const check = async (manual: boolean) => {
    const id = newOpId('update')
    opId.current = id
    const r = await api.checkForUpdates(id, manual)
    if (alive.current) updateSession.setResult(r, manual && updateSession.get().mode === 'ask')
  }
  const enable = () => act(async () => {
    await api.setUpdateMode('on')
    updateSession.setMode('on')
    await check(false)
  })
  const decline = () => act(async () => {
    await api.setUpdateMode('off')
    updateSession.setMode('off')
  })
  const skip = (latest: string) => act(async () => {
    await api.skipUpdateVersion(latest)
    updateSession.skip()
  })

  const kind = sessionBanner(st)
  const result = st.result
  const close = <Button appearance="transparent" size="small" icon={<DismissRegular />} title={t('common.close')}
                        aria-label={t('common.close')} onClick={() => updateSession.hide()} />
  const spinner = working && <Spinner size="tiny" label={t('updates.checking')} labelPosition="after" />

  if (kind === 'ask') {
    return (
      <MessageBar intent="info" layout="multiline" className="update-banner">
        <MessageBarBody>
          {t('updates.askText')}
          {result && !result.available && <div>{resultText(result, t)}</div>}
          {st.error && <div className="update-error">{st.error}</div>}
        </MessageBarBody>
        <MessageBarActions containerAction={close}>
          {spinner}
          {!readOnly && <Button size="small" appearance="primary" disabled={working} onClick={() => void enable()}>{t('updates.enable')}</Button>}
          <Button size="small" disabled={working} onClick={() => void act(() => check(true))}>{t('updates.checkNow')}</Button>
          {!readOnly && <Button size="small" disabled={working} onClick={() => void decline()}>{t('updates.decline')}</Button>}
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
            {st.error && <div className="update-error">{st.error}</div>}
          </MessageBarBody>
          <MessageBarActions containerAction={close}>
            {spinner}
            {result.notes && <Button size="small" disabled={working} onClick={() => setNotesOpen(true)}>{t('updates.whatsNew')}</Button>}
            {result.url && <Button size="small" appearance="primary" disabled={working} onClick={() => void act(() => api.openUrl(result.url))}>{t('updates.downloadPage')}</Button>}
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
  if (kind === 'error') {
    return (
      <MessageBar intent="error" layout="multiline" className="update-banner">
        <MessageBarBody>{st.error}</MessageBarBody>
        <MessageBarActions containerAction={close} />
      </MessageBar>
    )
  }
  return null
}
