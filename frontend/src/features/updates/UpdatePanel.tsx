import { useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { Button, Caption1, Checkbox, Spinner, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, newOpId } from '../../api'
import { resultText } from './UpdateBanner'
import { updateSession } from './updateSession'
import type { UpdateResult } from '../../api/types'
import { useSettingsLayers } from '../../state/settings'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import './updates.css'

/** "Check for updates" in About: a manual check, the daily automatic check switch and the privacy note. */
export function UpdatePanel() {
  const { t } = useTranslation()
  const { readOnly } = useSettingsLayers()
  const alive = useRef(true)
  const saving = useRef(false)
  const opId = useRef('')
  const mode = useSyncExternalStore(updateSession.subscribe, updateSession.get).mode
  const [checking, setChecking] = useState(false)
  const [result, setResult] = useState<UpdateResult | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    alive.current = true
    if (updateSession.get().mode === null) {
      api.getUpdateSettings().then(p => { if (updateSession.get().mode === null) updateSession.setMode(p.mode) })
        .catch(e => { if (alive.current) setError(errorMessage(e)) })
    }
    return () => { alive.current = false; if (opId.current) void api.cancelOperation(opId.current).catch(e => console.error(errorMessage(e))) }
  }, [])

  const check = async () => {
    if (opId.current) return
    const id = newOpId('update')
    opId.current = id; setChecking(true); setError(''); setResult(null)
    try {
      const r = await api.checkForUpdates(id, true)
      if (alive.current) setResult(r)
    } catch (e) {
      const m = errorMessage(e)
      if (alive.current && !isCancelledMessage(m)) setError(m)
    } finally { opId.current = ''; if (alive.current) setChecking(false) }
  }
  const cancel = () => { if (opId.current) api.cancelOperation(opId.current).catch(e => setError(errorMessage(e))) }

  const setAuto = async (on: boolean) => {
    if (saving.current || readOnly) return
    saving.current = true; setError('')
    try {
      await api.setUpdateMode(on ? 'on' : 'off')
      updateSession.setMode(on ? 'on' : 'off')
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally { saving.current = false }
  }

  return (
    <div className="update-panel">
      <div className="update-row">
        <Button disabled={checking} onClick={() => void check()}>{t('updates.check')}</Button>
        {checking && <><Spinner size="tiny" label={t('updates.checking')} labelPosition="after" /><Button size="small" onClick={cancel}>{t('common.cancel')}</Button></>}
      </div>
      {result && <Text>{resultText(result, t)}</Text>}
      {result?.available && result.url && (
        <div><Button size="small" onClick={() => api.openUrl(result.url).catch(e => setError(errorMessage(e)))}>{t('updates.downloadPage')}</Button></div>
      )}
      {error && <Text className="update-error">{error}</Text>}
      <Checkbox label={t('updates.auto')} checked={mode === 'on'} disabled={mode === null || readOnly}
                onChange={(_, d) => void setAuto(!!d.checked)} />
      <Caption1 className="muted">{t('updates.privacy')}</Caption1>
    </div>
  )
}
