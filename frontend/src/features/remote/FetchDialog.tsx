import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Field, Link } from '@fluentui/react-components'
import { api, type FetchOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from './ProgressDialog'
import { RemoteSelect, useRemotes } from './remoteControls'
import './remote.css'

export function FetchDialog({ onClose, onGo }: { onClose: () => void; onGo: (o: FetchOptions) => void }) {
  const { t } = useTranslation()
  const remotes = useRemotes()
  const [o, setO] = useState<FetchOptions>({ remote: '', prune: true, tags: false, unshallow: false })
  const [shallow, setShallow] = useState(false)
  const [pruning, setPruning] = useState<string | null>(null)
  useEffect(() => {
    let live = true
    api.isShallowRepository().then(v => { if (live) setShallow(v) }).catch(() => {})
    return () => { live = false }
  }, [])
  return (
    <Dialog title={t('remote.fetch.title')} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => onGo(o)}>{t('remote.fetch.title')}</Button></>}>
      <div className="remote-form">
        <Field label={t('remote.fetch.remote')}><RemoteSelect remotes={remotes} emptyLabel={t('remote.fetch.allRemotes')} value={o.remote} onChange={remote => setO({ ...o, remote })} /></Field>
        <Checkbox label={t('remote.fetch.prune')} checked={o.prune} onChange={(_, d) => setO({ ...o, prune: !!d.checked })} />
        <Checkbox label={t('remote.fetch.tags')} checked={o.tags} onChange={(_, d) => setO({ ...o, tags: !!d.checked })} />
        {shallow && <Checkbox label={t('remote.fetch.unshallow')} checked={o.unshallow} onChange={(_, d) => setO({ ...o, unshallow: !!d.checked })} />}
        {o.remote && <div><Link as="button" onClick={() => setPruning(o.remote)}>{t('remote.fetch.pruneNow')}</Link></div>}
      </div>
      {pruning !== null && (
        <ProgressDialog title={t('remote.fetch.pruneTitle', { name: pruning })} start={id => api.pruneRemote(id, pruning)} onClose={() => setPruning(null)} />
      )}
    </Dialog>
  )
}
