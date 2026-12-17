import { useEffect, useState } from 'react'
import { Button, MessageBar, MessageBarBody, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { IndexLockInfo } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ageText, indexLockWarning, isGitBusyMessage } from './maintenanceText'
import './maintenance.css'

/** Repository › Maintenance › Delete index.lock: never automatic, always a danger confirm. */
export function IndexLockDialog({ onClose, onKill }: { onClose: () => void; onKill: () => void }) {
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
      notify('Deleted index.lock')
      refresh()
      onClose()
    } catch (e) {
      setError(errorMessage(e)); setBusy(false)
    }
  }

  const present = info?.exists === true
  const modified = present ? `Modified ${ageText(info.modified, Date.now())}` : ''
  if (confirm && info) {
    return <ConfirmDialog confirmKey="deleteIndexLock" title="Delete index.lock" okLabel="Delete" danger
                          text={`${info.path}\n${modified}\n\n${indexLockWarning}`}
                          onOk={() => void del()} onClose={() => setConfirm(false)} />
  }
  return (
    <Dialog title="Delete index.lock" onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{present ? 'Cancel' : 'Close'}</Button>
      {present && <Button disabled={busy} onClick={onKill}>Kill git processes…</Button>}
      {present && <Button appearance="primary" className="btn-danger" disabled={busy} onClick={() => setConfirm(true)}>Delete</Button>}</>}>
      <div className="maint-form">
        {!info && !error && <Spinner size="tiny" label="Checking…" />}
        {info && !present && <Text>There is no index.lock in this repository.</Text>}
        {present && <>
          <Text className="maint-path">{info.path}</Text>
          <Text>{modified}</Text>
          <Text>{indexLockWarning}</Text>
        </>}
        {error && (
          <MessageBar intent="error"><MessageBarBody className="pre-wrap">{error}</MessageBarBody>
            {isGitBusyMessage(error) && <Button size="small" onClick={onKill}>Kill git processes…</Button>}</MessageBar>
        )}
      </div>
    </Dialog>
  )
}
