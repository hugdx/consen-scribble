import { useCallback, useEffect, useState } from 'react'
import {
  Button, Input, Table, TableBody, TableCell, TableCellLayout, TableHeader, TableHeaderCell, TableRow, Tooltip,
} from '@fluentui/react-components'
import { AddRegular, CheckmarkRegular, DeleteRegular, DismissRegular, EditRegular } from '@fluentui/react-icons'
import { api, errorMessage, type Remote } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import './remote.css'

export function RemotesDialog({ onClose }: { onClose: () => void }) {
  const { notify, refresh } = useRepo()
  const [remotes, setRemotes] = useState<Remote[]>([])
  const [editing, setEditing] = useState<string | null>(null)
  const [editUrl, setEditUrl] = useState('')
  const [confirmDel, setConfirmDel] = useState<string | null>(null)
  const [name, setName] = useState('')
  const [url, setUrl] = useState('')

  const load = useCallback(() => {
    api.listRemotes().then(r => setRemotes(r ?? [])).catch(e => notify(errorMessage(e), 'error'))
  }, [notify])
  useEffect(load, [load])

  const act = async (fn: () => Promise<void>) => {
    try { await fn(); load(); refresh() } catch (e) { notify(errorMessage(e), 'error') }
  }

  return (
    <Dialog title="Remotes" wide onClose={onClose} actions={<Button onClick={onClose}>Close</Button>}>
      <div className="remote-list">
        {remotes.length === 0 ? <div className="muted">No remotes configured.</div> : (
          <Table size="small" className="remote-table" aria-label="Remotes">
            <TableHeader>
              <TableRow>
                <TableHeaderCell style={{ width: 120 }}>Name</TableHeaderCell>
                <TableHeaderCell>URL</TableHeaderCell>
                <TableHeaderCell style={{ width: 100 }} />
              </TableRow>
            </TableHeader>
            <TableBody>
              {remotes.map(r => (
                <TableRow key={r.name}>
                  <TableCell><span className="remote-name">{r.name}</span></TableCell>
                  {editing === r.name ? <>
                    <TableCell>
                      <Input size="small" style={{ width: '100%' }} value={editUrl} autoFocus onChange={(_, d) => setEditUrl(d.value)} />
                    </TableCell>
                    <TableCell>
                      <div className="remote-actions">
                        <Tooltip content="Save" relationship="label">
                          <Button size="small" appearance="primary" icon={<CheckmarkRegular />}
                            onClick={() => act(async () => { await api.setRemoteURL(r.name, editUrl); setEditing(null) })} />
                        </Tooltip>
                        <Tooltip content="Cancel" relationship="label">
                          <Button size="small" appearance="subtle" icon={<DismissRegular />} onClick={() => setEditing(null)} />
                        </Tooltip>
                      </div>
                    </TableCell>
                  </> : confirmDel === r.name ? <>
                    <TableCell><TableCellLayout>Remove “{r.name}”?</TableCellLayout></TableCell>
                    <TableCell>
                      <div className="remote-actions">
                        <Button size="small" className="remote-danger"
                          onClick={() => act(async () => { await api.removeRemote(r.name); setConfirmDel(null) })}>Remove</Button>
                        <Tooltip content="Cancel" relationship="label">
                          <Button size="small" appearance="subtle" icon={<DismissRegular />} onClick={() => setConfirmDel(null)} />
                        </Tooltip>
                      </div>
                    </TableCell>
                  </> : <>
                    <TableCell><span className="remote-url" title={r.fetchUrl}>{r.fetchUrl}</span></TableCell>
                    <TableCell>
                      <div className="remote-actions">
                        <Tooltip content="Edit URL" relationship="label">
                          <Button size="small" appearance="subtle" icon={<EditRegular />}
                            onClick={() => { setEditing(r.name); setEditUrl(r.fetchUrl) }} />
                        </Tooltip>
                        <Tooltip content="Remove" relationship="label">
                          <Button size="small" appearance="subtle" icon={<DeleteRegular />} onClick={() => setConfirmDel(r.name)} />
                        </Tooltip>
                      </div>
                    </TableCell>
                  </>}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
        <div className="remote-row">
          <Input placeholder="name" style={{ width: 120 }} value={name} onChange={(_, d) => setName(d.value)} />
          <Input className="grow" placeholder="URL" value={url} onChange={(_, d) => setUrl(d.value)} />
          <Button icon={<AddRegular />} disabled={!name.trim() || !url.trim()}
            onClick={() => act(async () => { await api.addRemote(name, url); setName(''); setUrl('') })}>Add</Button>
        </div>
      </div>
    </Dialog>
  )
}
