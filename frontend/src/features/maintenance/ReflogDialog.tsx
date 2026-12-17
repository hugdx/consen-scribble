import { useCallback, useEffect, useRef, useState } from 'react'
import { Badge, Button, Select, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { ReflogEntry } from '../../api/types'
import { copyText } from '../../components/code/useSelectAll'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { requestHistoryJump } from '../../state/historyJump'
import { CreateBranchDialog } from '../branches/CreateBranchDialog'
import { useCheckout } from '../branches/checkoutStore'
import { ResetDialog } from '../history/HistoryView'
import { reflogKind } from './maintenanceText'
import './maintenance.css'

const PAGE = 500

/** Repository › Reflog: the reflog of HEAD or a local branch, with the actions that bring an old commit back. */
export function ReflogDialog({ onClose }: { onClose: () => void }) {
  const { notify, status, revision } = useRepo()
  const checkout = useCheckout()
  const alive = useRef(true)
  const req = useRef(0)
  const [branches, setBranches] = useState<string[]>([])
  const [ref, setRef] = useState('HEAD')
  const [entries, setEntries] = useState<ReflogEntry[]>([])
  const [full, setFull] = useState(false)
  const [loading, setLoading] = useState(false)
  const [selected, setSelected] = useState('')
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const [sub, setSub] = useState<{ kind: 'reset' | 'branch'; hash: string } | null>(null)

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => {
    api.listBranches().then(l => { if (alive.current) setBranches(l.filter(b => !b.isRemote).map(b => b.name)) })
      .catch(e => { if (alive.current) notify(errorMessage(e), 'error') })
  }, [notify])

  // Answers for an older ref (or an older request) and for a closed dialog are dropped.
  const load = useCallback((skip: number) => {
    const id = ++req.current
    setLoading(true)
    api.reflog(ref, skip, PAGE).then(l => {
      if (!alive.current || id !== req.current) return
      const page = l ?? []
      setEntries(e => skip === 0 ? page : [...e, ...page])
      setFull(page.length === PAGE)
      setLoading(false)
    }).catch(e => {
      if (!alive.current || id !== req.current) return
      setLoading(false); notify(errorMessage(e), 'error')
    })
  }, [ref, notify])
  // First page of the chosen ref, and again after a checkout or reset (revision changes).
  useEffect(() => { load(0) }, [load, revision])

  const switchRef = (r: string) => { req.current++; setRef(r); setEntries([]); setFull(false); setSelected(''); setLoading(true) }
  const sel = entries.find(e => e.selector === selected) ?? null
  const normal = status?.state === 'normal'
  const items = (e: ReflogEntry): MenuItem[] => [
    { label: 'Checkout this commit…', disabled: !normal, onClick: () => checkout(e.hash) },
    { label: 'Reset current branch to here…', disabled: !normal, onClick: () => setSub({ kind: 'reset', hash: e.hash }) },
    { label: 'Create branch here…', onClick: () => setSub({ kind: 'branch', hash: e.hash }) },
    SEP,
    { label: 'Show in history', onClick: () => { onClose(); requestHistoryJump(e.hash) } },
    { label: 'Copy hash', onClick: () => { copyText(e.hash).catch(err => notify(errorMessage(err), 'error')) } },
  ]

  return (
    <Dialog title="Reflog" xwide ignoreBackdropClick onClose={onClose} actions={<Button appearance="primary" onClick={onClose}>Close</Button>}>
      <div className="maint-split">
        <div className="maint-bar">
          <Select value={ref} aria-label="Reference" onChange={(_, d) => switchRef(d.value)}>
            <option value="HEAD">HEAD</option>
            {branches.map(b => <option key={b} value={`refs/heads/${b}`}>{b}</option>)}
          </Select>
          {loading && <Text className="maint-current">Loading…</Text>}
          {!loading && entries.length === 0 && <Text>The reflog is empty.</Text>}
        </div>
        {entries.length > 0 && (
          <div className="maint-tablewrap" style={{ maxHeight: '52vh' }}>
            <table className="maint-table">
              <thead><tr><th>Selector</th><th>Time</th><th>Action</th><th>Hash</th><th>Subject</th></tr></thead>
              <tbody>
                {entries.map(e => (
                  <tr key={e.selector} className={e.selector === selected ? 'selected' : undefined}
                      onClick={() => setSelected(e.selector)}
                      onContextMenu={ev => { ev.preventDefault(); setSelected(e.selector); setMenu({ x: ev.clientX, y: ev.clientY }) }}>
                    <td className="mono">{e.selector}</td>
                    <td>{e.time > 0 ? new Date(e.time * 1000).toLocaleString() : ''}</td>
                    <td><Badge size="small" appearance="tint" shape="rounded">{reflogKind(e.action)}</Badge> {e.action}</td>
                    <td className="mono">{e.shortHash}</td><td>{e.subject}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {full && <div><Button disabled={loading} onClick={() => load(entries.length)}>Load more</Button></div>}
        <div className="maint-actions">
          {(sel ? items(sel) : []).filter(i => !i.sep).map(i => (
            <Button key={i.label} disabled={i.disabled} onClick={i.onClick}>{i.label}</Button>
          ))}
          {!sel && entries.length > 0 && <Text className="maint-current">Select an entry to act on it.</Text>}
        </div>
      </div>
      {menu && sel && <ContextMenu x={menu.x} y={menu.y} items={items(sel)} onClose={() => setMenu(null)} />}
      {sub?.kind === 'reset' && <ResetDialog hash={sub.hash} onClose={() => setSub(null)} />}
      {sub?.kind === 'branch' && <CreateBranchDialog start={sub.hash} onClose={() => setSub(null)} />}
    </Dialog>
  )
}
