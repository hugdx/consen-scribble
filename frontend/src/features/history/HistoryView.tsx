import { useCallback, useEffect, useMemo, useRef, useState, type ReactElement } from 'react'
import {
  Badge, Button, Checkbox, Field, Input, Radio, RadioGroup, Spinner, Text,
} from '@fluentui/react-components'
import {
  ArrowRedoRegular, ArrowResetRegular, ArrowSortUpLinesRegular, ArrowUndoRegular, BranchForkRegular, BranchRegular,
  CloudRegular, CopyRegular, DeleteRegular, MergeRegular, SearchRegular, TagRegular, CheckmarkRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type GraphRow, type OpResult, type Ref } from '../../api'
import { useRepo } from '../../state/repo'
import { Dialog } from '../../components/Dialog'
import { MergeDialog } from '../../components/MergeDialog'
import { GraphCell, LANE_W, ROW_H } from './GraphCell'
import { CommitDetails } from './CommitDetails'
import { DeleteBranchDialog } from '../branches/DeleteBranchDialog'
import { CreateTagDialog } from './CreateTagDialog'
import { DeleteTagDialog } from '../branches/DeleteTagDialog'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { ContextMenu, type MenuItem } from '../../components/ContextMenu'
import './history.css'

const PAGE = 500
const OVERSCAN = 10

type Dlg =
  | { kind: 'branch'; hash: string } | { kind: 'tag'; hash: string }
  | { kind: 'reset'; hash: string }
  | { kind: 'merge'; target: string; label: string }
  | { kind: 'deleteBranch'; name: string; remote: boolean }
  | { kind: 'deleteTag'; tag: string }
  | null

function relDate(sec: number): string {
  const d = Date.now() / 1000 - sec
  if (d < 60) return 'just now'
  if (d < 3600) return `${Math.floor(d / 60)} min ago`
  if (d < 86400) return `${Math.floor(d / 3600)} h ago`
  if (d < 86400 * 30) return `${Math.floor(d / 86400)} d ago`
  return new Date(sec * 1000).toLocaleDateString()
}

const REF_STYLE: Record<Ref['kind'], { color: 'brand' | 'success' | 'informative' | 'warning' | 'subtle' | 'danger'; appearance: 'filled' | 'outline' | 'tint' }> = {
  head: { color: 'brand', appearance: 'filled' },
  branch: { color: 'success', appearance: 'tint' },
  remote: { color: 'danger', appearance: 'tint' },
  tag: { color: 'warning', appearance: 'tint' },
  stash: { color: 'subtle', appearance: 'outline' },
}

function RefBadge({ r }: { r: Ref }) {
  const st = REF_STYLE[r.kind] ?? REF_STYLE.stash
  return (
    <Badge size="medium" shape="rounded" color={st.color} appearance={st.appearance} title={r.fullName}
           icon={r.kind === 'tag' ? <TagRegular /> : r.kind === 'branch' || r.kind === 'remote' ? <BranchRegular /> : undefined}
           className={`history-ref history-ref-${r.kind}`}>{r.name}</Badge>
  )
}

export function HistoryView() {
  const { root, revision, run, notify, status } = useRepo()
  const [rows, setRows] = useState<GraphRow[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [allRefs, setAllRefs] = useState(true)
  const [selected, setSelected] = useState<string | null>(null)
  const [maxLanes, setMaxLanes] = useState(1)
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(400)
  const [menu, setMenu] = useState<{ x: number; y: number; row: GraphRow } | null>(null)
  const [dlg, setDlg] = useState<Dlg>(null)
  const [bottomH, setBottomH, bottomInit] = useSplitSize('layout.historyDetailsHeight', 320)

  const scroller = useRef<HTMLDivElement>(null)
  const gen = useRef(0)
  const loadingRef = useRef(false)
  const rowsRef = useRef<GraphRow[]>([])
  rowsRef.current = rows

  useEffect(() => {
    const t = setTimeout(() => setQuery(search.trim()), 250)
    return () => clearTimeout(t)
  }, [search])

  // On a plain refresh (same filters) reload as many rows as are already shown
  // so scroll position and loaded pages survive (capped to keep it cheap).
  const filterKey = useRef('')
  const fetchPage = useCallback(async (reset: boolean, keepRows = 0) => {
    const g = reset ? ++gen.current : gen.current
    if (!reset && loadingRef.current) return
    loadingRef.current = true
    setLoading(true)
    try {
      const skip = reset ? 0 : rowsRef.current.length
      const limit = reset ? Math.min(Math.max(PAGE, keepRows), 5000) : PAGE
      const page = await api.getLog({ skip, limit, allRefs, revision: '', path: '', search: query })
      if (g !== gen.current) return
      setError('')
      setHasMore(page.hasMore)
      setRows(prev => (reset ? page.rows : [...prev, ...page.rows]))
      const ml = page.rows.reduce((m, r) => Math.max(m, r.lanes), 1)
      setMaxLanes(prev => Math.max(reset ? 1 : prev, ml))
    } catch (e) {
      if (g === gen.current) { setError(errorMessage(e)); setHasMore(false) }
    } finally {
      if (g === gen.current) { loadingRef.current = false; setLoading(false) }
    }
  }, [allRefs, query])

  // Reload from scratch on repo refresh / filters.
  useEffect(() => {
    if (!root) return
    loadingRef.current = false
    const key = `${root}\0${allRefs}\0${query}`
    const keep = filterKey.current === key ? rowsRef.current.length : 0
    filterKey.current = key
    fetchPage(true, keep)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [root, revision, fetchPage])

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [])

  const total = rows.length * ROW_H
  const first = Math.max(0, Math.floor(scrollTop / ROW_H) - OVERSCAN)
  const last = Math.min(rows.length, Math.ceil((scrollTop + viewH) / ROW_H) + OVERSCAN)

  useEffect(() => {
    if (hasMore && !loading && scrollTop + viewH > total - ROW_H * 60) fetchPage(false)
  }, [hasMore, loading, scrollTop, viewH, total, fetchPage])

  const selIndex = useMemo(() => rows.findIndex(r => r.commit.hash === selected), [rows, selected])

  const select = useCallback((hash: string) => {
    setSelected(hash)
    const i = rowsRef.current.findIndex(r => r.commit.hash === hash)
    const el = scroller.current
    if (i < 0 || !el) return
    const top = i * ROW_H
    if (top < el.scrollTop) el.scrollTop = top
    else if (top + ROW_H > el.scrollTop + el.clientHeight) el.scrollTop = top + ROW_H - el.clientHeight
  }, [])

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    if (rows.length === 0) return
    const next = selIndex < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, selIndex + (e.key === 'ArrowDown' ? 1 : -1)))
    select(rows[next].commit.hash)
  }

  const op = async (fn: () => Promise<OpResult>, what: string) => {
    const res = await run(fn)
    if (res && !res.success) {
      if (res.conflicts?.length) notify(`${what} stopped with conflicts. Resolve them in the Commit tab:\n${res.conflicts.join('\n')}`, 'error')
      else notify(`${what} failed:\n${res.output}`, 'error')
    }
  }

  const menuItems = (row: GraphRow): MenuItem[] => {
    const h = row.commit.hash, s = row.commit.shortHash
    const sep: MenuItem = { label: '', sep: true, onClick: () => {} }
    return [
      copyItem(row),
      sep,
      { label: `Checkout ${s}`, icon: <CheckmarkRegular />, onClick: () => { run(() => api.checkout(h)) } },
      { label: 'Create branch here…', icon: <BranchForkRegular />, onClick: () => setDlg({ kind: 'branch', hash: h }) },
      { label: 'Create tag here…', icon: <TagRegular />, onClick: () => setDlg({ kind: 'tag', hash: h }) },
      sep,
      mergeItem(row),
      { label: 'Rebase current branch onto this', icon: <ArrowSortUpLinesRegular />, onClick: () => { op(() => api.rebase(h), 'Rebase') } },
      { label: 'Cherry-pick', icon: <ArrowRedoRegular />, onClick: () => { op(() => api.cherryPick(h), 'Cherry-pick') } },
      { label: 'Revert', icon: <ArrowUndoRegular />, onClick: () => { op(() => api.revert(h), 'Revert') } },
      sep,
      { label: 'Reset current branch to here…', icon: <ArrowResetRegular />, danger: true, onClick: () => setDlg({ kind: 'reset', hash: h }) },
      ...deleteItem(row),
      ...deleteTagItem(row),
    ]
  }

  // Branches pointing at the row's commit (minus the checked-out one) can be
  // merged by name, so the merge commit message names the branch.
  const mergeItem = (row: GraphRow): MenuItem => {
    const c = row.commit
    const cur = status && !status.detached ? status.branch : ''
    const branches = (c.refs ?? []).filter(r => (r.kind === 'branch' || r.kind === 'remote') && !(r.kind === 'branch' && r.name === cur))
    const label = 'Merge into current branch…'
    const commitItem: MenuItem = { label: `Commit ${c.shortHash}`, onClick: () => setDlg({ kind: 'merge', target: c.hash, label: c.shortHash }) }
    if (branches.length === 0) return { ...commitItem, label, icon: <MergeRegular /> }
    return {
      label, icon: <MergeRegular />, onClick: () => {},
      children: [
        ...branches.map(r => ({ label: r.name, icon: <BranchRegular />, onClick: () => setDlg({ kind: 'merge', target: r.name, label: r.name }) })),
        { label: '', sep: true, onClick: () => {} },
        commitItem,
      ],
    }
  }

  // "Delete branch" submenu: the local and remote branches pointing at the
  // row's commit, except the checked-out branch and remote HEAD aliases.
  const deleteItem = (row: GraphRow): MenuItem[] => {
    const cur = status && !status.detached ? status.branch : ''
    const refs = (row.commit.refs ?? []).filter(r =>
      (r.kind === 'branch' && r.name !== cur) || (r.kind === 'remote' && !r.name.endsWith('/HEAD')))
    if (refs.length === 0) return []
    return [{
      label: 'Delete branch', icon: <DeleteRegular />, danger: true, onClick: () => {},
      children: refs.map(r => ({
        label: r.name, icon: r.kind === 'remote' ? <CloudRegular /> : <BranchRegular />,
        onClick: () => setDlg({ kind: 'deleteBranch', name: r.name, remote: r.kind === 'remote' }),
      })),
    }]
  }

  // "Copy to clipboard" submenu (Git Extensions' layout): the branch and tag
  // names on the commit, numbered, then hash, message, author and date(s).
  // Each label shows the value it copies, shortened to 40 characters.
  const copyItem = (row: GraphRow): MenuItem => {
    const c = row.commit
    const copy = (what: string, text: string) => () => {
      navigator.clipboard?.writeText(text).then(() => notify(`${what} copied`), () => notify('Copy failed', 'error'))
    }
    const short = (v: string) => { const one = v.replace(/\s+/g, ' ').trim(); return one.length > 40 ? one.slice(0, 39) + '…' : one }
    const value = (label: string, v: string): MenuItem => ({ label: `${label}:   ${short(v)}`, onClick: copy(label, v) })
    const sep: MenuItem = { label: '', sep: true, onClick: () => {} }
    let n = 0
    const refGroup = (title: string, kinds: Ref["kind"][], icon: ReactElement): MenuItem[] => {
      const refs = (c.refs ?? []).filter(r => kinds.includes(r.kind) && !r.name.endsWith('/HEAD'))
      if (refs.length === 0) return []
      return [
        { label: title, disabled: true, onClick: () => {} },
        ...refs.map(r => { n++; return { label: n <= 10 ? `${n % 10}:   ${r.name}` : r.name, icon, onClick: copy(r.name, r.name) } }),
        sep,
      ]
    }
    const date = (sec: number) => new Date(sec * 1000).toLocaleString()
    return {
      label: 'Copy to clipboard', icon: <CopyRegular />, onClick: () => {},
      children: [
        ...refGroup('Branches', ['branch', 'remote'], <BranchRegular />),
        ...refGroup('Tags', ['tag'], <TagRegular />),
        value('Commit hash', c.hash),
        value('Message', c.body ? `${c.subject}\n\n${c.body}` : c.subject),
        value('Author', `${c.authorName} <${c.authorEmail}>`),
        ...(c.authorDate === c.commitDate
          ? [value('Date', date(c.authorDate))]
          : [value('Author date', date(c.authorDate)), value('Commit date', date(c.commitDate))]),
      ],
    }
  }

  // "Delete tag" submenu: the tags on the row's commit (Git Extensions style).
  const deleteTagItem = (row: GraphRow): MenuItem[] => {
    const tags = (row.commit.refs ?? []).filter(r => r.kind === 'tag')
    if (tags.length === 0) return []
    return [{
      label: 'Delete tag', icon: <DeleteRegular />, danger: true, onClick: () => {},
      children: tags.map(r => ({ label: r.name, icon: <TagRegular />, onClick: () => setDlg({ kind: 'deleteTag', tag: r.name }) })),
    }]
  }

  const graphW = Math.min(maxLanes, 24) * LANE_W + 4

  return (
    <div className="history">
      <div className="history-filter">
        <Input className="history-search" size="small" contentBefore={<SearchRegular />}
               placeholder="Search message (or author:name)…" value={search} onChange={(_, d) => setSearch(d.value)} />
        <Checkbox label="All branches" checked={allRefs} onChange={(_, d) => setAllRefs(!!d.checked)} />
        {loading && <Spinner size="extra-tiny" label="Loading…" />}
      </div>
      <div className="history-list" tabIndex={0} onKeyDown={onKeyDown}>
        <div className="history-header">
          <div style={{ width: graphW }}>Graph</div><div className="history-c-subject">Message</div>
          <div className="history-c-author">Author</div><div className="history-c-date">Date</div><div className="history-c-hash">Hash</div>
        </div>
        <div className="history-scroll" ref={scroller} onScroll={e => setScrollTop(e.currentTarget.scrollTop)}>
          {error && <div className="history-empty">{error}</div>}
          {!error && !loading && rows.length === 0 && <div className="history-empty">No commits</div>}
          <div style={{ height: total, position: 'relative' }}>
            {rows.slice(first, last).map((r, k) => {
              const i = first + k, c = r.commit
              return (
                <div key={c.hash} className={`history-row${c.hash === selected ? ' selected' : ''}`}
                     style={{ top: i * ROW_H, height: ROW_H }}
                     onMouseDown={e => { if (e.button === 0 || e.button === 2) setSelected(c.hash) }}
                     onContextMenu={e => { e.preventDefault(); setSelected(c.hash); setMenu({ x: e.clientX, y: e.clientY, row: r }) }}>
                  <div style={{ width: graphW, flex: 'none', overflow: 'hidden' }}><GraphCell row={r} width={Math.max(graphW, r.lanes * LANE_W)} /></div>
                  <div className="history-c-subject" title={c.body ? `${c.subject}\n\n${c.body}` : c.subject}>
                    {c.refs?.map(ref => <RefBadge key={ref.fullName} r={ref} />)}
                    <span className="history-subject">{c.subject}</span>
                  </div>
                  <div className="history-c-author">{c.authorName}</div>
                  <div className="history-c-date" title={new Date(c.authorDate * 1000).toLocaleString()}>{relDate(c.authorDate)}</div>
                  <div className="history-c-hash">{c.shortHash}</div>
                </div>
              )
            })}
          </div>
        </div>
      </div>
      <Splitter dir="row" size={bottomH} onChange={setBottomH} initial={bottomInit} min={120} minRest={140} after />
      <div className="history-bottom" style={{ height: bottomH }}><CommitDetails hash={selected} onSelectHash={select} /></div>

      {menu && <ContextMenu x={menu.x} y={menu.y} items={menuItems(menu.row)} onClose={() => setMenu(null)} />}
      {dlg?.kind === 'branch' && <BranchDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'tag' && <CreateTagDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'merge' && <MergeDialog branch={dlg.target} label={dlg.label} current={status?.detached ? undefined : status?.branch}
        onClose={() => setDlg(null)} onSubmit={o => { setDlg(null); op(() => api.merge(o), `Merge ${dlg.label}`) }} />}
      {dlg?.kind === 'reset' && <ResetDialog hash={dlg.hash} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'deleteBranch' && <DeleteBranchDialog name={dlg.name} remote={dlg.remote} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'deleteTag' && <DeleteTagDialog tag={dlg.tag} onClose={() => setDlg(null)} />}
    </div>
  )
}

function BranchDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { run } = useRepo()
  const [name, setName] = useState('')
  const [checkout, setCheckout] = useState(true)
  const ok = name.trim() !== ''
  const submit = () => { if (!ok) return; onClose(); run(() => api.createBranch(name.trim(), hash, checkout)) }
  return (
    <Dialog title={`Create branch at ${hash.slice(0, 7)}`} onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={!ok} onClick={submit}>Create</Button></>}>
      <Field label="Branch name" required>
        <Input autoFocus value={name} onChange={(_, d) => setName(d.value)} onKeyDown={e => e.key === 'Enter' && submit()} />
      </Field>
      <Checkbox label="Checkout after create" checked={checkout} onChange={(_, d) => setCheckout(!!d.checked)} />
    </Dialog>
  )
}

function ResetDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { run } = useRepo()
  const [mode, setMode] = useState<'soft' | 'mixed' | 'hard'>('mixed')
  const [confirm, setConfirm] = useState(false)
  const doReset = () => { onClose(); run(() => api.resetTo(hash, mode)) }
  return (
    <Dialog title={`Reset current branch to ${hash.slice(0, 7)}`} onClose={onClose} actions={confirm ? <>
      <Button onClick={() => setConfirm(false)}>Back</Button>
      <Button appearance="primary" className="btn-danger" onClick={doReset}>Discard changes and reset</Button></> : <>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" className={mode === 'hard' ? 'btn-danger' : undefined}
              onClick={() => mode === 'hard' ? setConfirm(true) : doReset()}>Reset</Button></>}>
      {confirm ? <Text>A hard reset discards all uncommitted changes in the working tree. This cannot be undone. Continue?</Text> : (
        <RadioGroup value={mode} onChange={(_, d) => setMode(d.value as typeof mode)}>
          {(['soft', 'mixed', 'hard'] as const).map(m => (
            <Radio key={m} value={m} label={<><b>{m}</b> <span className="muted">{m === 'soft' ? '— keep index and working tree' : m === 'mixed' ? '— keep working tree, reset index' : '— discard all changes'}</span></>} />
          ))}
        </RadioGroup>
      )}
    </Dialog>
  )
}
