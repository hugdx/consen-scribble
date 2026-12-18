import { useEffect, useState } from 'react'
import { Button, MessageBar, MessageBarBody, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { IndexLockInfo } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ageText, indexLockWarning, isGitBusyMessage } from './maintenanceText'
import './maintenance.css'
import { useTranslation } from 'react-i18next'

/** Repository › Maintenance › Delete index.lock: never automatic, always a danger confirm. */
export function IndexLockDialog({ onClose, onKill }: { onClose: () => void; onKill: () => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const [info, setInfo] = useState<IndexLockInfo | null>(null)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    api.indexLock().then(i => { if (alive) setInfo(i) }).catch(e => { if (alive) setError(errorMessage(e)) })
    return () => { alive = false }
  }, [])

  const del = async () => {
    setBusy(true); setError('')
    try {
      await api.deleteIndexLock()
      notify(t('maintenance.lock.deleted'))
      refresh()
      onClose()
    } catch (e) {
      setError(errorMessage(e)); setBusy(false)
    }
  }

  const present = info?.exists === true
  const modified = present ? t('maintenance.lock.modified', { age: ageText(info.modified, Date.now()) }) : ''
  if (confirm && info) {
    return <ConfirmDialog confirmKey="deleteIndexLock" title={t('maintenance.lock.title')} okLabel={t('maintenance.lock.delete')} danger
                          text={`${info.path}\n${modified}\n\n${indexLockWarning}`}
                          onOk={() => void del()} onClose={() => setConfirm(false)} />
  }
  return (
    <Dialog title={t('maintenance.lock.title')} onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{present ? t('common.cancel') : t('common.close')}</Button>
      {present && <Button disabled={busy} onClick={onKill}>{t('maintenance.kill.menu')}</Button>}
      {present && <Button appearance="primary" className="btn-danger" disabled={busy} onClick={() => setConfirm(true)}>{t('maintenance.lock.delete')}</Button>}</>}>
      <div className="maint-form">
        {!info && !error && <Spinner size="tiny" label={t('maintenance.lock.checking')} />}
        {info && !present && <Text>{t('maintenance.lock.none')}</Text>}
        {present && <>
          <Text className="maint-path">{info.path}</Text>
          <Text>{modified}</Text>
          <Text>{indexLockWarning}</Text>
        </>}
        {error && (
          <MessageBar intent="error"><MessageBarBody className="pre-wrap">{error}</MessageBarBody>
            {isGitBusyMessage(error) && <Button size="small" onClick={onKill}>{t('maintenance.kill.menu')}</Button>}</MessageBar>
        )}
      </div>
    </Dialog>
  )
}
