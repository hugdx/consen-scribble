import { useEffect, useState } from 'react'
import { Button, Checkbox, Field, Link } from '@fluentui/react-components'
import { api, type FetchOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from './ProgressDialog'
import { RemoteSelect, useRemotes } from './remoteControls'
import './remote.css'

export function FetchDialog({ onClose, onGo }: { onClose: () => void; onGo: (o: FetchOptions) => void }) {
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
    <Dialog title="Fetch" ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={() => onGo(o)}>Fetch</Button></>}>
      <div className="remote-form">
        <Field label="Remote"><RemoteSelect remotes={remotes} emptyLabel="All remotes" value={o.remote} onChange={remote => setO({ ...o, remote })} /></Field>
        <Checkbox label="Prune deleted remote branches" checked={o.prune} onChange={(_, d) => setO({ ...o, prune: !!d.checked })} />
        <Checkbox label="Fetch all tags" checked={o.tags} onChange={(_, d) => setO({ ...o, tags: !!d.checked })} />
        {shallow && <Checkbox label="Download the full history (unshallow)" checked={o.unshallow} onChange={(_, d) => setO({ ...o, unshallow: !!d.checked })} />}
        {o.remote && <div><Link as="button" onClick={() => setPruning(o.remote)}>Prune remote branches now</Link></div>}
      </div>
      {pruning !== null && (
        <ProgressDialog title={`Prune ${pruning}`} start={id => api.pruneRemote(id, pruning)} onClose={() => setPruning(null)} />
      )}
    </Dialog>
  )
}
