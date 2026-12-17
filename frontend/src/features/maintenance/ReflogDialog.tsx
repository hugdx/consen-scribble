import { useCallback, useEffect, useRef, useState } from 'react'
import { Badge, Button, Select, Text, Tooltip } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { ReflogEntry } from '../../api/types'
import { copyText } from '../../components/code/useSelectAll'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { requestHistoryJump } from '../../state/historyJump'
import { CreateBranchDialog } from '../branches/CreateBranchDialog'
import { CheckoutCommitDialog, ResetDialog, useCheckoutCommit } from '../history/CommitActionDialogs'
import { reflogKey, reflogKind, reflogPage, reflogReloadLimit } from './maintenanceText'
import './maintenance.css'

const PAGE = 500

/** Repository › Reflog: the reflog of HEAD or a local branch, with the actions that bring an old commit back. */
export function ReflogDialog({ onClose }: { onClose: () => void }) {
  const { notify, status, revision } = useRepo()
  const alive = useRef(true)
  const req = useRef(0)
  const [branches, setBranches] = useState<string[]>([])
  const [ref, setRef] = useState('HEAD')
  const [entries, setEntries] = useState<ReflogEntry[]>([])
  const [full, setFull] = useState(false)
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState('')
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const [sub, setSub] = useState<{ kind: 'reset' | 'branch' | 'checkout'; hash: string } | null>(null)
  const count = useRef(0) // entries currently loaded, read by the reload

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => {
    api.listBranches().then(l => { if (alive.current) setBranches(l.filter(b => !b.isRemote).map(b => b.name)) })
      .catch(e => { if (alive.current) notify(errorMessage(e), 'error') })
  }, [notify])

  // Answers for an older ref (or an older request) and for a closed dialog are dropped.
  const load = useCallback((skip: number, limit: number) => {
    const id = ++req.current
    setLoading(true)
    api.reflog(ref, skip, limit + 1).then(l => {
      if (!alive.current || id !== req.current) return
      const { entries: page, more } = reflogPage(l ?? [], limit)
      setEntries(e => skip === 0 ? page : [...e, ...page])
      setFull(more)
      setLoading(false)
    }).catch(e => {
      if (!alive.current || id !== req.current) return
      setLoading(false); notify(errorMessage(e), 'error')
    })
  }, [ref, notify])
  // First page of the chosen ref. After a revision change the pages already loaded are fetched again (the selection is kept by identity).
  const first = useRef(true)
  useEffect(() => {
    load(0, first.current ? PAGE : reflogReloadLimit(count.current, PAGE, 999))
    first.current = false
  }, [load, revision])
  useEffect(() => { count.current = entries.length }, [entries])

  const switchRef = (r: string) => { req.current++; first.current = true; setRef(r); setEntries([]); setFull(false); setSelected(''); setLoading(true) }
  const sel = entries.find(e => reflogKey(e) === selected) ?? null
  const locked = sub !== null
  const normal = status?.state === 'normal'
  const askCheckout = useCheckoutCommit()
  const items = (e: ReflogEntry): MenuItem[] => [
    { label: 'Checkout this commit…', disabled: !normal || locked, onClick: () => askCheckout(e.hash, () => setSub({ kind: 'checkout', hash: e.hash })) },
    { label: 'Reset current branch to here…', disabled: !normal || locked, onClick: () => setSub({ kind: 'reset', hash: e.hash }) },
    { label: 'Create branch here…', disabled: locked, onClick: () => setSub({ kind: 'branch', hash: e.hash }) },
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
                  <tr key={e.selector} className={reflogKey(e) === selected ? 'selected' : undefined}
                      onClick={() => setSelected(reflogKey(e))}
                      onContextMenu={ev => { ev.preventDefault(); setSelected(reflogKey(e)); setMenu({ x: ev.clientX, y: ev.clientY }) }}>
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
        {full && <div><Button disabled={loading} onClick={() => load(entries.length, PAGE)}>Load more</Button></div>}
        <div className="maint-actions">
          {(sel ? items(sel) : []).filter(i => !i.sep).map(i => (
            i.label === 'Show in history'
              ? <Tooltip key={i.label} content="Unreachable commits appear only with View › Reflog" relationship="description">
                  <Button disabled={i.disabled} onClick={i.onClick}>{i.label}</Button></Tooltip>
              : <Button key={i.label} disabled={i.disabled} onClick={i.onClick}>{i.label}</Button>
          ))}
          {!sel && entries.length > 0 && <Text className="maint-current">Select an entry to act on it.</Text>}
        </div>
      </div>
      {menu && sel && <ContextMenu x={menu.x} y={menu.y} items={items(sel)} onClose={() => setMenu(null)} />}
      {sub?.kind === 'checkout' && <CheckoutCommitDialog hash={sub.hash} onClose={() => setSub(null)} />}
      {sub?.kind === 'reset' && <ResetDialog hash={sub.hash} onClose={() => setSub(null)} />}
      {sub?.kind === 'branch' && <CreateBranchDialog start={sub.hash} onClose={() => setSub(null)} />}
    </Dialog>
  )
}
