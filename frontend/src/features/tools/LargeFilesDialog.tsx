import { useEffect, useRef, useState } from 'react'
import { Button, Field, Input, Link, MessageBar, MessageBarBody, Text } from '@fluentui/react-components'
import { api, errorMessage, newOpId, onProgress } from '../../api'
import type { BlobCommit, LargeBlob, LargeFilesResult } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { requestHistoryJump } from '../../state/historyJump'
import { useRepo } from '../../state/repo'
import { formatBytes, isCancelledMessage } from '../maintenance/maintenanceText'
import { largeFilePathLabel, parseMegabytes } from './toolsText'
import '../maintenance/maintenance.css'
import { useTranslation } from 'react-i18next'

const BLOB_COMMITS = 50

/** Tools › Find large files: the biggest blobs of the whole object database, with the commits that touch one. */
export function LargeFilesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const alive = useRef(true)
  const opId = useRef('')
  const commitsReq = useRef(0)
  const [size, setSize] = useState('1')
  const [scanning, setScanning] = useState(false)
  const [progress, setProgress] = useState('')
  const [result, setResult] = useState<LargeFilesResult | null>(null)
  const [error, setError] = useState('')
  const [cancelled, setCancelled] = useState(false)
  const [selected, setSelected] = useState('')
  const [commits, setCommits] = useState<BlobCommit[] | null>(null)
  const [commitsError, setCommitsError] = useState('')
  const bytes = parseMegabytes(size)

  useEffect(() => {
    alive.current = true
    const off = onProgress(e => { if (e.opId === opId.current && e.line && alive.current) setProgress(e.line) })
    return () => { alive.current = false; off() }
  }, [])

  const scan = async () => {
    if (scanning || bytes === null) return
    const id = newOpId('largefiles')
    opId.current = id
    commitsReq.current++
    setScanning(true); setError(''); setCancelled(false); setProgress(t('tools.large.scanning')); setResult(null); setSelected(''); setCommits(null); setCommitsError('')
    try {
      const res = await api.largeFiles(id, bytes)
      if (alive.current) setResult({ blobs: res.blobs ?? [], truncated: res.truncated })
    } catch (e) {
      if (!alive.current) return
      const msg = errorMessage(e)
      const c = isCancelledMessage(msg)
      setCancelled(c)
      setError(c ? t('maintenance.lost.scanCancelled') : msg)
    } finally { if (alive.current) setScanning(false) }
  }

  const select = (b: LargeBlob) => {
    if (b.hash === selected) return
    setSelected(b.hash); setCommits(null); setCommitsError('')
    const id = ++commitsReq.current
    api.blobCommits(b.hash, BLOB_COMMITS).then(c => { if (alive.current && id === commitsReq.current) setCommits(c ?? []) })
      .catch(e => { if (alive.current && id === commitsReq.current) setCommitsError(errorMessage(e)) })
  }

  const show = (hash: string) => { onClose(); requestHistoryJump(hash) }

  return (
    <Dialog title={t('tools.large.title')} xwide ignoreBackdropClick onClose={scanning ? () => {} : onClose} actions={<>
      {scanning && <Button onClick={() => { api.cancelOperation(opId.current).catch(e => notify(errorMessage(e), 'error')) }}>{t('maintenance.lost.cancelScan')}</Button>}
      <Button appearance={scanning ? 'secondary' : 'primary'} disabled={scanning} onClick={onClose}>{t('common.close')}</Button></>}>
      <div className="maint-split">
        <div className="maint-bar">
          <Field label={t('tools.large.minSize')} validationState={bytes === null ? 'error' : 'none'}>
            <Input value={size} disabled={scanning} onChange={(_, d) => setSize(d.value)} onKeyDown={enterToSubmit(() => void scan())} />
          </Field>
          <Button appearance="primary" disabled={scanning || bytes === null} onClick={() => void scan()}>{t('tools.large.find')}</Button>
        </div>
        {scanning && <Text className="maint-current">{progress}</Text>}
        {error && <MessageBar intent={cancelled ? 'info' : 'error'}><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
        {result && result.blobs.length === 0 && <Text>{t('tools.large.none')}</Text>}
        {result && result.blobs.length > 0 && <>
          <div className="maint-tablewrap">
            <table className="maint-table">
              <thead><tr><th>{t('tools.large.colPath')}</th><th>{t('tools.large.colSize')}</th><th>{t('tools.large.colDisk')}</th><th>{t('maintenance.lost.colHash')}</th></tr></thead>
              <tbody>
                {result.blobs.map(b => (
                  <tr key={b.hash} className={b.hash === selected ? 'selected' : undefined} onClick={() => select(b)}>
                    <td>{largeFilePathLabel(b.path)}</td><td>{formatBytes(b.size)}</td><td>{formatBytes(b.diskSize)}</td>
                    <td className="mono">{b.hash.slice(0, 7)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {result.truncated && <Text className="maint-current">{t('tools.large.truncated')}</Text>}
        </>}
        {selected && <div className="maint-list">
          {commitsError && <MessageBar intent="error"><MessageBarBody className="remote-error">{commitsError}</MessageBarBody></MessageBar>}
          {!commitsError && commits === null && <Text className="maint-current">{t('tools.large.loadingCommits')}</Text>}
          {commits && commits.length === 0 && <Text>{t('tools.large.noCommits')}</Text>}
          {commits && commits.map(c => (
            <div key={c.hash} className="maint-bar">
              <span className="mono">{c.shortHash}</span>
              <span>{c.date > 0 ? new Date(c.date * 1000).toLocaleDateString() : ''}</span>
              <span>{c.subject}</span>
              <Link as="button" onClick={() => show(c.hash)}>{t('maintenance.reflog.showInHistory')}</Link>
            </div>
          ))}
          {commits && commits.length >= BLOB_COMMITS && <Text className="maint-current">{t('tools.large.firstCommits', { n: BLOB_COMMITS })}</Text>}
        </div>}
      </div>
    </Dialog>
  )
}
