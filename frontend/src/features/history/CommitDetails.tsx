import { useEffect, useMemo, useRef, useState } from 'react'
import { Button, CounterBadge, Dropdown, Option, Spinner, Tab, TabList, Text, Textarea, Tooltip } from '@fluentui/react-components'
import {
  DocumentTextRegular, BranchCompareRegular, FolderListRegular, ShieldKeyholeRegular, WrenchRegular,
  ChevronDownRegular, ChevronRightRegular, FolderFilled, FolderOpenFilled,
} from '@fluentui/react-icons'
import { api, errorMessage, type CommitDetail, type Containment, type FileChange, type FileDiff, type Signature } from '../../api'
import { DiffView } from '../../components/DiffView'
import { BinaryView } from '../../components/BinaryView'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { DiffToolbar } from '../../components/DiffToolbar'
import { toDiffOptions } from '../../components/diffOptions'
import { useDiffPrefs } from '../../components/useDiffPrefs'
import { difftoolOptions, isImagePath, type DiffSource } from './diffSides'
import { loadFileDiff } from './diffSource'
import { FileViewToggle, useFileView } from '../../components/FileViewToggle'
import { treeRows } from '../../components/fileGroups'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { FileTreePanel } from './FileTreePanel'
import { RefLabel, RefLabels } from './RefLabel'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { keyName, runCommand, useCommand } from '../../state/hotkeys'
import { Avatar } from '../hosting/Avatar'
import { LinkedText } from '../hosting/LinkedText'
import { FileHistoryDialog } from './FileHistoryDialog'
import { BuildReportPane } from '../buildstatus/BuildReportPane'

const STATE_ICON: Record<string, string> = {
  modified: 'M', added: 'A', deleted: 'D', renamed: 'R', copied: 'C', untracked: 'U', conflicted: '!', typechange: 'T',
}

export type DetailTab = 'commit' | 'diff' | 'tree' | 'gpg' | 'build'
const TABS: { id: DetailTab; label: string; icon: React.ReactElement }[] = [
  { id: 'commit', label: 'Commit', icon: <DocumentTextRegular /> },
  { id: 'diff', label: 'Diff', icon: <BranchCompareRegular /> },
  { id: 'tree', label: 'File tree', icon: <FolderListRegular /> },
  { id: 'gpg', label: 'GPG', icon: <ShieldKeyholeRegular /> },
  { id: 'build', label: 'Build', icon: <WrenchRegular /> },
]
const TAB_KEY = 'history.detailTab'

function initialTab(): DetailTab {
  const t = localStorage.getItem(TAB_KEY)
  return t === 'diff' || t === 'tree' || t === 'gpg' || t === 'build' ? t : 'commit'
}

/** Bottom panel of the history view: Commit / Diff / File tree tabs for the selected commit. */
export function CommitDetails({ hash, onSelectHash, onFilterPath, buildEnabled = false, tabRequest, onBuildRefresh }: {
  hash: string | null; onSelectHash: (h: string) => void
  /** Build status is on for this repository: the Build tab is shown. */
  buildEnabled?: boolean
  /** Opens a tab (the grid's Build cell); a new seq is a new request. */
  tabRequest?: { tab: DetailTab; seq: number } | null
  /** The Build tab's Refresh also refreshes the grid column. */
  onBuildRefresh?: () => void
  /** "Filter file in grid" from the File tree tab. */
  onFilterPath?: (pathspec: string) => void
}) {
  const [storedTab, setTabState] = useState<DetailTab>(initialTab)
  // A stored Build tab is not shown (and not forgotten) while build status is off.
  const tab: DetailTab = storedTab === 'build' && !buildEnabled ? 'commit' : storedTab
  const tabs = TABS.filter(t => t.id !== 'build' || buildEnabled)
  const [detail, setDetail] = useState<CommitDetail | null>(null)
  const [err, setErr] = useState('')
  // Bumped after a note changes so the detail (and its notes) are fetched again.
  const [reload, setReload] = useState(0)
  const loadedHash = useRef<string | null>(null)

  const setTab = (t: DetailTab) => { setTabState(t); localStorage.setItem(TAB_KEY, t) }
  const later = (fn: () => void) => setTimeout(fn, 0)
  const focusSel = (sel: string) => later(() => document.querySelector<HTMLElement>(sel)?.focus())
  useCommand('focusPane2', () => { setTab('commit'); focusSel('.history-meta') })
  useCommand('focusPane3', () => { setTab('diff'); focusSel('.history-filelist-scroll') })
  useCommand('focusPane4', () => { setTab('tree'); later(() => runCommand('fileTreeFocus')) })
  const cycle = (d: number) => setTab(tabs[(tabs.findIndex(t => t.id === tab) + d + tabs.length) % tabs.length].id)
  const handledReq = useRef(tabRequest?.seq ?? 0) // a request made before this mount was already served
  useEffect(() => {
    if (tabRequest && tabRequest.seq !== handledReq.current) { handledReq.current = tabRequest.seq; setTab(tabRequest.tab) }
  }, [tabRequest?.seq]) // eslint-disable-line react-hooks/exhaustive-deps
  useCommand('nextTab', () => cycle(1))
  useCommand('prevTab', () => cycle(-1))
  useCommand('findFileInCommit', hash ? () => { setTab('tree'); later(() => runCommand('fileTreeFind')) } : null)

  useEffect(() => {
    // A reload of the same commit keeps showing the old detail until the new one arrives.
    if (loadedHash.current !== hash) { setDetail(null); loadedHash.current = hash }
    setErr('')
    if (!hash) return
    let live = true
    api.getCommitDetail(hash).then(d => live && setDetail(d)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [hash, reload])

  const placeholder = !hash ? 'Select a commit' : err || (!detail ? 'Loading…' : '')
  return (
    <div className="history-details">
      <TabList className="history-dtabs" size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as DetailTab)}>
        {tabs.map(t => (
          <Tab key={t.id} value={t.id} icon={t.icon}>
            {t.label}{t.id === 'diff' && detail ? <> <CounterBadge size="small" appearance="ghost" count={detail.files?.length ?? 0} showZero overflowCount={9999} /></> : null}
          </Tab>
        ))}
      </TabList>
      <div className="history-dbody">
        {/* The file tree tab stays mounted so its expansion/filter survive tab and commit switches. */}
        <div className="history-dpane" hidden={tab !== 'tree'}>
          {hash ? <FileTreePanel hash={hash} active={tab === 'tree'} onSelectHash={onSelectHash} onFilterPath={onFilterPath} /> : <div className="history-details-empty">Select a commit</div>}
        </div>
        {tab !== 'tree' && (tab === 'gpg' && hash ? <SignaturePane hash={hash} /> : tab === 'build' && hash ? <BuildReportPane hash={hash} onRefreshed={onBuildRefresh} /> : placeholder
          ? <div className="history-details-empty">{hash && !err && !detail ? <Spinner size="tiny" label={placeholder} /> : placeholder}</div>
          : tab === 'commit'
            ? <CommitInfo detail={detail!} onSelectHash={onSelectHash} onNoteChanged={() => setReload(n => n + 1)} />
            : <CommitDiff source={{ kind: 'commit', hash: hash!, parents: detail!.commit.parents ?? [], parent: 0 }} files={detail!.files ?? []} onFilterPath={onFilterPath} onSelectHash={onSelectHash} />)}
      </div>
    </div>
  )
}

const STATUS_TEXT: Record<string, string> = {
  G: 'Good signature',
  U: 'Good signature, unknown validity',
  X: 'Good signature, signature expired',
  Y: 'Good signature, key expired',
  R: 'Good signature, key revoked',
  B: 'Bad signature',
  E: 'Cannot check the signature (missing key or gpg)',
  N: 'This commit is not signed',
}

/** GPG tab body: loads the signature of the selected commit lazily (only while the tab is shown). */
function SignaturePane({ hash }: { hash: string }) {
  const [sig, setSig] = useState<{ hash: string; sig: Signature } | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    setErr('')
    let live = true
    api.getSignature(hash).then(s => live && setSig({ hash, sig: s })).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [hash])
  if (err) return <div className="history-details-empty">{err}</div>
  if (sig?.hash !== hash) return <div className="history-details-empty"><Spinner size="tiny" label="Loading…" /></div>
  const s = sig.sig
  const good = 'GUXYR'.includes(s.status) && s.status !== ''
  const cls = s.status === 'G' ? 'sig-good' : good ? 'sig-warn' : s.status === 'B' ? 'sig-bad' : 'muted'
  return (
    <div className="history-meta" tabIndex={-1}>
      <div className={`history-meta-line history-sig-status ${cls}`}>
        <ShieldKeyholeRegular /> <b>{STATUS_TEXT[s.status] ?? `Unknown status (${s.status})`}</b>
      </div>
      {s.signer && <div className="history-meta-line"><span className="muted">Signer</span> {s.signer}</div>}
      {s.key && <div className="history-meta-line"><span className="muted">Key</span> <code>{s.key}</code></div>}
      {s.fingerprint && <div className="history-meta-line"><span className="muted">Fingerprint</span> <code>{s.fingerprint}</code></div>}
      {s.trust && s.trust !== 'undefined' && <div className="history-meta-line"><span className="muted">Trust</span> {s.trust}</div>}
      {s.output && <pre className="history-meta-body">{s.output}</pre>}
    </div>
  )
}

const CHIP_LIMIT = 20

/** Local then remote branches (or tags) as ref chips; first 20, the rest behind "+N more". */
function ChipList({ items, empty }: { items: { name: string; kind: 'branch' | 'remote' | 'tag' }[]; empty: string }) {
  const [all, setAll] = useState(false)
  if (items.length === 0) return <span className="muted">{empty}</span>
  const shown = all ? items : items.slice(0, CHIP_LIMIT)
  return (
    <span className="ref-list">
      {shown.map(i => <RefLabel key={`${i.kind}:${i.name}`} r={{ name: i.name, fullName: i.name, kind: i.kind }} />)}
      {!all && items.length > CHIP_LIMIT && <a onClick={() => setAll(true)}>+{items.length - CHIP_LIMIT} more</a>}
    </span>
  )
}

/** Contained-in lines; fetched lazily for the one selected commit. */
function ContainedLines({ hash }: { hash: string }) {
  const [res, setRes] = useState<{ hash: string; c: Containment } | null>(null)
  const [err, setErr] = useState<{ hash: string; msg: string } | null>(null)
  useEffect(() => {
    // Debounced so arrowing through the grid does not stack for-each-ref processes.
    let live = true
    setErr(null)
    const t = setTimeout(() => {
      api.containedIn(hash).then(c => { if (live) { setErr(null); setRes({ hash, c }) } }).catch(e => live && setErr({ hash, msg: errorMessage(e) }))
    }, 150)
    return () => { live = false; clearTimeout(t) }
  }, [hash])
  if (err?.hash === hash) return <div className="history-meta-line muted">Contained in: {err.msg}</div>
  if (res?.hash !== hash) return null
  const c = res.c
  const branches = [
    ...(c.branches ?? []).map(name => ({ name, kind: 'branch' as const })),
    ...(c.remotes ?? []).map(name => ({ name, kind: 'remote' as const })),
  ]
  const tags = (c.tags ?? []).map(name => ({ name, kind: 'tag' as const }))
  return <>
    <div className="history-meta-line"><span className="muted">Contained in branches</span>{' '}<ChipList key={`b${hash}`} items={branches} empty="No branches" /></div>
    <div className="history-meta-line"><span className="muted">Contained in tags</span>{' '}<ChipList key={`t${hash}`} items={tags} empty="No tags" /></div>
    {c.nearestTag && <div className="history-meta-line"><span className="muted">Derives from tag</span>{' '}
      <RefLabel r={{ name: c.nearestTag, fullName: c.nearestTag, kind: 'tag' }} />
      {c.distance > 0 && <> + {c.distance} commit{c.distance === 1 ? '' : 's'}</>}
    </div>}
  </>
}

function NoteDialog({ initial, onSave, onClose }: { initial: string; onSave: (text: string) => void; onClose: () => void }) {
  const [text, setText] = useState(initial)
  return (
    <Dialog wide title={initial ? 'Edit note' : 'Add note'} onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={!text.trim()} onClick={() => onSave(text)}>Save</Button>
    </>}>
      <Textarea rows={8} autoFocus style={{ width: '100%' }} value={text} onChange={(_, d) => setText(d.value)} />
    </Dialog>
  )
}

function CommitInfo({ detail, onSelectHash, onNoteChanged }: {
  detail: CommitDetail; onSelectHash: (h: string) => void; onNoteChanged: () => void
}) {
  const c = detail.commit
  const { status, run, notify } = useRepo()
  const [noteDlg, setNoteDlg] = useState<'edit' | 'remove' | null>(null)
  const askRemoveNote = useConfirm('removeNote')
  const dontAskNote = useDontAskAgain('removeNote', noteDlg === 'remove')
  const saveNote = async (text: string) => {
    setNoteDlg(null)
    const ok = await run(async () => { await api.setNote(c.hash, text); return true })
    if (ok) { notify('Note saved'); onNoteChanged() }
  }
  const removeNote = async () => {
    setNoteDlg(null)
    const ok = await run(async () => { await api.removeNote(c.hash); return true })
    if (ok) { notify('Note removed'); onNoteChanged() }
  }
  const files = detail.files ?? []
  const added = files.reduce((n, f) => n + Math.max(0, f.added), 0)
  const deleted = files.reduce((n, f) => n + Math.max(0, f.deleted), 0)
  return (
    <div className="history-meta" tabIndex={-1}>
      <Text as="h3" size={400} weight="semibold" block className="history-meta-subject">{c.subject}</Text>
      <div className="history-meta-line"><span className="muted">Commit</span> <code>{c.hash}</code></div>
      {c.parents.length > 0 && (
        <div className="history-meta-line"><span className="muted">Parents</span>{' '}
          {c.parents.map(p => <a key={p} onClick={() => onSelectHash(p)}><code>{p.slice(0, 10)}</code> </a>)}
        </div>
      )}
      <div className="history-meta-author">
        <Avatar name={c.authorName} email={c.authorEmail} px={48} />
        <div className="history-meta-line"><span className="muted">Author</span> {c.authorName} &lt;{c.authorEmail}&gt;</div>
      </div>
      <div className="history-meta-line"><span className="muted">Date</span> {new Date(c.authorDate * 1000).toLocaleString()}</div>
      {c.committer && c.commitDate !== c.authorDate &&
        <div className="history-meta-line"><span className="muted">Committed</span> {c.committer}, {new Date(c.commitDate * 1000).toLocaleString()}</div>}
      {c.refs?.length > 0 &&
        <div className="history-meta-line"><span className="muted">Refs</span>{' '}
          <span className="ref-list"><RefLabels refs={c.refs} currentBranch={status && !status.detached ? status.branch : undefined} /></span>
        </div>}
      <div className="history-meta-line"><span className="muted">Changes</span> {files.length} file{files.length === 1 ? '' : 's'},{' '}
        <span className="plus">+{added}</span> <span className="minus">-{deleted}</span></div>
      <ContainedLines hash={c.hash} />
      <pre className="history-meta-body"><LinkedText text={`${c.subject}${c.body ? `\n\n${c.body}` : ''}`} revision={c.hash} /></pre>
      <div className="history-notes">
        {c.notes && <>
          <Text as="h4" size={300} weight="semibold" block>Notes</Text>
          <pre className="history-meta-body history-notes-text">{c.notes}</pre>
        </>}
        <a onClick={() => setNoteDlg('edit')}>{c.notes ? 'Edit note…' : 'Add note…'}</a>
        {c.notes && <> <a onClick={() => askRemoveNote(() => setNoteDlg('remove'), () => { void removeNote() })}>Remove note…</a></>}
      </div>
      {noteDlg === 'edit' && <NoteDialog initial={c.notes ?? ''} onSave={saveNote} onClose={() => setNoteDlg(null)} />}
      {noteDlg === 'remove' && (
        <Dialog title="Remove note" onClose={() => setNoteDlg(null)} actions={<>
          <Button onClick={() => setNoteDlg(null)}>Cancel</Button>
          <Button appearance="primary" onClick={() => { dontAskNote.commit(); void removeNote() }}>Remove</Button>
        </>}>
          <div>Remove the note of {c.hash.slice(0, 8)}? This cannot be undone.</div>
          {dontAskNote.checkbox && <div style={{ marginTop: 10 }}>{dontAskNote.checkbox}</div>}
        </Dialog>
      )}
    </div>
  )
}

const INDENT = 16
const EMPTY_FILES: FileChange[] = []

export function CommitDiff({ source, files: propFiles, onFilterPath, onSelectHash }: {
  source: DiffSource; files: FileChange[]
  /** Diff tab keys: F filters the history by the file, H opens its history. */
  onFilterPath?: (pathspec: string) => void
  onSelectHash?: (hash: string) => void
}) {
  const { notify, revision } = useRepo()
  const hash = source.kind === 'commit' ? source.hash : ''
  const parents = source.kind === 'commit' ? source.parents : []
  const isMerge = parents.length > 1
  const [prefs] = useDiffPrefs()
  // Which parent a merge is diffed against (DiffOptions.parent); resets when the commit changes.
  const [parentSel, setParentSel] = useState({ hash, parent: 0 })
  const parent = isMerge && parentSel.hash === hash ? parentSel.parent : 0
  const [parentFiles, setParentFiles] = useState<{ key: string; files: FileChange[] } | null>(null)
  const needParentFiles = source.kind === 'commit' && isMerge && parent !== 0
  const filesKey = `${hash}\0${parent}`
  useEffect(() => {
    if (!needParentFiles) { setParentFiles(null); return }
    let live = true
    api.getCommitFiles(hash, parent).then(f => live && setParentFiles({ key: filesKey, files: f ?? [] }))
      .catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [needParentFiles, hash, parent, filesKey])
  const files = needParentFiles ? (parentFiles?.key === filesKey ? parentFiles.files : EMPTY_FILES) : propFiles
  const optsKey = JSON.stringify(toDiffOptions(prefs, parent))
  const [history, setHistory] = useState<string | null>(null)
  const [path, setPath] = useState<string | null>(null)
  const [diff, setDiff] = useState<FileDiff | null>(null)
  const [err, setErr] = useState('')
  const [menu, setMenu] = useState<{ x: number; y: number; f: FileChange } | null>(null)
  const [tools, setTools] = useState<string[] | null>(null)
  const [view, setView] = useFileView('history.diffFileView')
  const [listW, setListW, listInit] = useSplitSize('layout.diffFileListWidth', 360)
  // Collapsed folders survive commit switches (keyed by folder path).
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set())

  const rows = useMemo(() => view === 'tree' ? treeRows(files, f => f.path, collapsed) : null, [view, files, collapsed])
  const shown = useMemo(() => rows ? rows.flatMap(r => r.kind === 'file' ? [r.item] : []) : files, [rows, files])

  // Keep the selected file when moving between commits that both touch it;
  // otherwise default to the first file on screen.
  const file = files.find(f => f.path === path) ?? shown[0] ?? files[0] ?? null

  // A compare against the working tree must follow repository refreshes.
  const srcKey = source.kind === 'compare' ? `${source.base}\0${source.target}\0${source.target ? 0 : revision}` : hash
  useEffect(() => {
    setDiff(null); setErr('')
    if (!file) return
    let live = true
    loadFileDiff({ ...source, parent } as DiffSource, file, toDiffOptions(prefs, parent))
      .then(d => live && setDiff(d)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [srcKey, file?.path, optsKey]) // eslint-disable-line react-hooks/exhaustive-deps

  const toggle = (dir: string) => setCollapsed(prev => {
    const s = new Set(prev)
    if (s.has(dir)) s.delete(dir); else s.add(dir)
    return s
  })

  const fail = (e: unknown) => notify(errorMessage(e), 'error')
  // The source with the parent actually shown (a merge can be diffed against any parent).
  const effSource = { ...source, parent } as DiffSource
  const runDifftool = (f: FileChange | null, tool: string) => {
    const o = difftoolOptions(effSource, f, tool)
    if (o) api.runDifftool(o).catch(fail)
  }
  const openRevision = (f: FileChange) => {
    // A deleted file only exists in the parent.
    void api.openRevisionFile(f.state === 'deleted' ? `${hash}^` : hash, f.path).catch(fail)
  }
  const openMenu = (e: React.MouseEvent, f: FileChange) => {
    e.preventDefault()
    setPath(f.path); setTools(null)
    setMenu({ x: e.clientX, y: e.clientY, f })
    api.listDifftools().then(setTools).catch(() => setTools([]))
  }
  const menuItems = (f: FileChange): MenuItem[] => {
    const off = difftoolOptions(effSource, f, '') === null // root commit
    const commit = source.kind === 'commit'
    return [
      { label: 'Open with difftool', shortcut: 'D', bold: true, disabled: off, onClick: () => runDifftool(f, '') },
      {
        label: 'Open with', disabled: off, onClick: () => {},
        children: tools === null ? [{ label: 'Loading…', disabled: true, onClick: () => {} }]
          : tools.length === 0 ? [{ label: '(no tools found)', disabled: true, onClick: () => {} }]
          : tools.map(t => ({ label: t, onClick: () => runDifftool(f, t) })),
      },
      { label: 'Diff all files with difftool', disabled: off, onClick: () => runDifftool(null, '') },
      SEP,
      ...(commit ? [{ label: 'File history', shortcut: 'H', onClick: () => setHistory(f.path) }] : []),
      ...(onFilterPath ? [{ label: 'Filter file in grid', shortcut: 'F', onClick: () => onFilterPath(f.path) }] : []),
      ...(commit ? [{ label: 'Open this revision', shortcut: 'Ctrl+F3', onClick: () => openRevision(f) }] : []),
    ]
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    const k = keyName(e)
    if (file && k === 'D') { e.preventDefault(); runDifftool(file, ''); return }
    if (file && k === 'F' && onFilterPath) { e.preventDefault(); onFilterPath(file.path); return }
    if (file && source.kind === 'commit' && k === 'H') { e.preventDefault(); setHistory(file.path); return }
    if (file && source.kind === 'commit' && k === 'Ctrl+F3') {
      e.preventDefault()
      openRevision(file)
      return
    }
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const i = shown.findIndex(f => f.path === file?.path)
    const next = shown[Math.min(shown.length - 1, Math.max(0, i + (e.key === 'ArrowDown' ? 1 : -1)))]
    if (next) setPath(next.path)
  }

  const fileRow = (f: FileChange, depth?: number) => {
    const name = depth === undefined ? f.path : f.path.slice(f.path.lastIndexOf('/') + 1)
    return (
      <div key={f.path} className={`history-file${file?.path === f.path ? ' selected' : ''}`}
           style={depth !== undefined ? { paddingLeft: 8 + 16 + depth * INDENT } : undefined}
           onClick={() => setPath(f.path)} onContextMenu={e => openMenu(e, f)} title={f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}>
        <Tooltip content={f.state} relationship="description">
          <span className={`history-state history-state-${f.state}`}>{STATE_ICON[f.state] ?? '?'}</span>
        </Tooltip>
        <span className="history-file-path">
          {depth === undefined && f.oldPath ? `${f.oldPath} → ` : ''}{name}
          {depth !== undefined && f.oldPath && <span className="muted"> ← {f.oldPath}</span>}
        </span>
        <span className="history-file-counts">
          {f.binary || f.added < 0 ? 'bin' : <><span className="plus">+{f.added}</span> <span className="minus">-{f.deleted}</span></>}
        </span>
      </div>
    )
  }

  const short = (h: string) => h.slice(0, 8)
  const parentLabels = [
    ...parents.map((h, i) => ({ value: i === 0 ? 0 : i + 1, text: i === 0 ? `First parent (${short(h)})` : `Parent ${i + 1} (${short(h)})` })),
    { value: -1, text: 'Combined diff (all parents)' },
  ]
  const parentPicker = isMerge && (
    <Dropdown size="small" className="history-parent-select" aria-label="Diff against parent"
              value={parentLabels.find(o => o.value === parent)?.text ?? ''} selectedOptions={[String(parent)]}
              onOptionSelect={(_, d) => setParentSel({ hash, parent: Number(d.optionValue) })}>
      {parentLabels.map(o => <Option key={o.value} value={String(o.value)}>{o.text}</Option>)}
    </Dropdown>
  )

  return (
    <div className="history-files">
      <div className="history-filelist" style={{ width: listW }}>
        <FileViewToggle value={view} onChange={setView} />
        <div className="history-filelist-scroll" tabIndex={0} onKeyDown={onKeyDown}>
          {rows ? rows.map(r => r.kind === 'file' ? fileRow(r.item, r.depth) : (
            <div key={`d:${r.path}`} className="history-file history-dir-row" title={r.path}
                 style={{ paddingLeft: 8 + r.depth * INDENT }} onClick={() => toggle(r.path)}>
              <span className="history-twisty">{r.open ? <ChevronDownRegular /> : <ChevronRightRegular />}</span>
              {r.open ? <FolderOpenFilled className="history-folder" /> : <FolderFilled className="history-folder" />}
              <span className="history-file-path">{r.label}</span>
            </div>
          )) : files.map(f => fileRow(f))}
          {files.length === 0 && (needParentFiles && parentFiles?.key !== filesKey && !err
            ? <div className="history-details-empty"><Spinner size="tiny" label="Loading…" /></div>
            : <div className="history-details-empty">No file changes</div>)}
        </div>
      </div>
      <Splitter dir="col" size={listW} onChange={setListW} initial={listInit} min={180} minRest={240} />
      <div className="history-diff">
        {(file || isMerge) && <div className="history-diff-title">
          <Text size={200} className="history-diff-path">{diff?.path ?? file?.path ?? ''}</Text>
          <span className="spacer" />
          {parentPicker}
          <DiffToolbar />
        </div>}
        {file && (isImagePath(file.path) || (diff?.binary && diff.path === file.path)) ? <BinaryView source={effSource} file={file} />
          : err ? <div className="diff-empty">{err}</div> : <DiffView diff={diff} />}
      </div>
      {menu && <ContextMenu x={menu.x} y={menu.y} items={menuItems(menu.f)} onClose={() => setMenu(null)} />}
      {history && source.kind === 'commit' && <FileHistoryDialog path={history} isDir={false} rev={hash} onSelectCommit={onSelectHash} onClose={() => setHistory(null)} />}
    </div>
  )
}
