import { useEffect, useMemo, useRef, useState } from 'react'
import { Button, Checkbox, Input, MessageBar, MessageBarBody, Text } from '@fluentui/react-components'
import { api, errorMessage, newOpId, onProgress } from '../../api'
import type { LostObject, ObjectPreview, RecoverKind } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { isCancelledMessage, lostObjectsView, recoverName } from './maintenanceText'
import './maintenance.css'
import { useTranslation } from 'react-i18next'

/** Rows drawn at once: a repository can have thousands of dangling blobs, the filter narrows them. */
const MAX_ROWS = 500

/** Repository › Recover lost objects: dangling commits and tags (optionally blobs and trees) and how to get them back. */
export function LostObjectsDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const opId = useRef(newOpId('lostobjects'))
  const started = useRef(false)
  const alive = useRef(false)
  const previewReq = useRef(0)
  const [objects, setObjects] = useState<LostObject[] | null>(null) // null while scanning
  const [progress, setProgress] = useState('')
  const [scanError, setScanError] = useState('')
  const [scanCancelled, setScanCancelled] = useState(false)
  const [truncated, setTruncated] = useState(false)
  const [showAll, setShowAll] = useState(false)
  const [filter, setFilter] = useState('')
  const [selected, setSelected] = useState('')
  const [preview, setPreview] = useState<ObjectPreview | null>(null)
  const [previewError, setPreviewError] = useState('')
  const [naming, setNaming] = useState<{ kind: RecoverKind; name: string } | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    alive.current = true
    const off = onProgress(e => { if (e.opId === opId.current && e.line && alive.current) setProgress(e.line) })
    if (!started.current) {
      started.current = true
      api.lostObjects(opId.current).then(r => { if (alive.current) { setObjects(r?.objects ?? []); setTruncated(!!r?.truncated) } })
        .catch(e => {
          if (!alive.current) return
          const msg = errorMessage(e)
          const c = isCancelledMessage(msg)
          setScanCancelled(c)
          setScanError(c ? t('maintenance.lost.scanCancelled') : msg)
          setObjects([])
        })
    }
    return () => { alive.current = false; off() }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const scanning = objects === null
  const visible = useMemo(() => {
    const f = filter.trim().toLowerCase()
    const v = lostObjectsView(objects ?? [], showAll)
    return f ? v.filter(o => `${o.hash} ${o.type} ${o.author} ${o.subject}`.toLowerCase().includes(f)) : v
  }, [objects, showAll, filter])
  // A selection hidden by the filter or the blobs/trees toggle is dropped.
  const sel = visible.find(o => o.hash === selected) ?? null
  useEffect(() => { if (selected && !sel) { previewReq.current++; setSelected(''); setPreview(null); setNaming(null) } }, [selected, sel])

  const select = (o: LostObject) => {
    setSelected(o.hash); setNaming(null); setPreview(null); setPreviewError('')
    const id = ++previewReq.current
    api.objectPreview(o.hash).then(p => { if (alive.current && id === previewReq.current) setPreview(p) })
      .catch(e => { if (alive.current && id === previewReq.current) setPreviewError(errorMessage(e)) })
  }

  const startNaming = (kind: RecoverKind) => { if (sel) setNaming({ kind, name: recoverName(sel) }) }
  const recover = async () => {
    if (!sel || !naming || busy) return
    const name = naming.name.trim()
    if (!name) return
    setBusy(true)
    try {
      await api.recoverObject(sel.hash, naming.kind, name)
      notify(naming.kind === 'branch' ? t('maintenance.lost.branchCreated', { name }) : t('maintenance.lost.tagCreated', { name }))
      setObjects(l => (l ?? []).filter(o => o.hash !== sel.hash))
      setSelected(''); setPreview(null); setNaming(null)
      refresh()
    } catch (e) { notify(errorMessage(e), 'error') } finally { setBusy(false) }
  }
  const saveAs = async () => {
    if (!sel || busy) return
    setBusy(true)
    try {
      const dest = await api.pickSaveFile(t('maintenance.lost.saveBlobAs'), `${sel.hash.slice(0, 7)}.bin`, t('maintenance.lost.allFiles'), '*')
      if (dest) { await api.saveLostBlob(sel.hash, dest); notify(t('maintenance.lost.saved', { dest })) }
    } catch (e) { notify(errorMessage(e), 'error') } finally { setBusy(false) }
  }

  return (
    <Dialog title={t('maintenance.lost.title')} xwide ignoreBackdropClick onClose={scanning || busy ? () => {} : onClose} actions={<>
      {scanning && <Button onClick={() => { api.cancelOperation(opId.current).catch(e => notify(errorMessage(e), 'error')) }}>{t('maintenance.lost.cancelScan')}</Button>}
      <Button appearance={scanning ? 'secondary' : 'primary'} disabled={scanning || busy} onClick={onClose}>{t('common.close')}</Button></>}>
      <div className="maint-split">
        <Text className="maint-current">{t('maintenance.lost.intro')}</Text>
        {scanning && <Text className="maint-current">{progress || t('maintenance.lost.scanning')}</Text>}
        {scanError && <MessageBar intent={scanCancelled ? 'info' : 'error'}><MessageBarBody className="remote-error">{scanError}</MessageBarBody></MessageBar>}
        {!scanning && objects && objects.length === 0 && !scanError && <Text>{t('maintenance.lost.none')}</Text>}
        {!scanning && objects && objects.length > 0 && <>
          <div className="maint-bar">
            <Checkbox checked={showAll} onChange={(_, d) => setShowAll(!!d.checked)} label={t('maintenance.lost.showAll')} />
            <Input value={filter} placeholder={t('maintenance.lost.filter')} onChange={(_, d) => setFilter(d.value)} />
            <Text className="maint-current">{t('maintenance.lost.shown', { n: visible.length })}</Text>
          </div>
          <div className="maint-tablewrap">
            <table className="maint-table">
              <thead><tr><th>{t('maintenance.lost.colType')}</th><th>{t('maintenance.lost.colHash')}</th><th>{t('maintenance.lost.colDate')}</th><th>{t('maintenance.lost.colAuthor')}</th><th>{t('maintenance.lost.colSubject')}</th></tr></thead>
              <tbody>
                {visible.slice(0, MAX_ROWS).map(o => (
                  <tr key={o.hash} className={o.hash === selected ? 'selected' : undefined} onClick={() => { if (!busy) select(o) }}>
                    <td>{o.type}</td><td className="mono">{o.hash.slice(0, 7)}</td>
                    <td>{o.date > 0 ? new Date(o.date * 1000).toLocaleString() : ''}</td><td>{o.author}</td><td>{o.subject}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {truncated && <Text className="maint-current">{t('maintenance.lost.truncated', { n: objects.length.toLocaleString('en-US') })}</Text>}
          {visible.length > MAX_ROWS && <Text className="maint-current">{t('maintenance.lost.capped', { max: MAX_ROWS, total: visible.length })}</Text>}
          {sel && <>
            <div className="maint-actions">
              {naming ? <>
                <Input autoFocus value={naming.name} disabled={busy} aria-label={naming.kind === 'branch' ? t('maintenance.lost.branchName') : t('maintenance.lost.tagName')}
                       onChange={(_, d) => setNaming({ ...naming, name: d.value })} onKeyDown={enterToSubmit(() => void recover())} />
                <Button appearance="primary" disabled={busy || naming.name.trim() === ''} onClick={() => void recover()}>
                  {naming.kind === 'branch' ? t('maintenance.lost.createBranch') : t('maintenance.lost.createTag')}</Button>
                <Button disabled={busy} onClick={() => setNaming(null)}>{t('hosting.back')}</Button>
              </> : <>
                {sel.type === 'commit' && <Button disabled={busy} onClick={() => startNaming('branch')}>{t('maintenance.lost.createBranchEllipsis')}</Button>}
                <Button disabled={busy} onClick={() => startNaming('tag')}>{t('maintenance.lost.createTagEllipsis')}</Button>
                {sel.type === 'blob' && <Button disabled={busy} onClick={() => void saveAs()}>{t('maintenance.lost.saveAs')}</Button>}
              </>}
            </div>
            <pre className="maint-preview">{previewError || (preview ? preview.text + (preview.truncated ? `\n${t('maintenance.lost.truncatedPreview')}` : '') : t('maintenance.lost.loadingPreview'))}</pre>
          </>}
        </>}
      </div>
    </Dialog>
  )
}
