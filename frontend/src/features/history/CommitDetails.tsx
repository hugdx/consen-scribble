import { useEffect, useMemo, useState } from 'react'
import { CounterBadge, Dropdown, Option, Spinner, Tab, TabList, Text, Tooltip } from '@fluentui/react-components'
import {
  DocumentTextRegular, BranchCompareRegular, FolderListRegular,
  ChevronDownRegular, ChevronRightRegular, FolderFilled, FolderOpenFilled,
} from '@fluentui/react-icons'
import { api, errorMessage, type CommitDetail, type FileChange, type FileDiff } from '../../api'
import { DiffView } from '../../components/DiffView'
import { BinaryView } from '../../components/BinaryView'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { DiffToolbar } from '../../components/DiffToolbar'
import { toDiffOptions } from '../../components/diffOptions'
import { useDiffPrefs } from '../../components/useDiffPrefs'
import { difftoolOptions, isImagePath, loadFileDiff, type DiffSource } from './diffSource'
import { FileViewToggle, useFileView } from '../../components/FileViewToggle'
import { treeRows } from '../../components/fileGroups'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { FileTreePanel } from './FileTreePanel'
import { RefLabels } from './RefLabel'
import { useRepo } from '../../state/repo'
import { keyName, runCommand, useCommand } from '../../state/hotkeys'
import { FileHistoryDialog } from './FileHistoryDialog'

const STATE_ICON: Record<string, string> = {
  modified: 'M', added: 'A', deleted: 'D', renamed: 'R', copied: 'C', untracked: 'U', conflicted: '!', typechange: 'T',
}

type DetailTab = 'commit' | 'diff' | 'tree'
const TABS: { id: DetailTab; label: string; icon: React.ReactElement }[] = [
  { id: 'commit', label: 'Commit', icon: <DocumentTextRegular /> },
  { id: 'diff', label: 'Diff', icon: <BranchCompareRegular /> },
  { id: 'tree', label: 'File tree', icon: <FolderListRegular /> },
]
const TAB_KEY = 'history.detailTab'

function initialTab(): DetailTab {
  const t = localStorage.getItem(TAB_KEY)
  return t === 'diff' || t === 'tree' ? t : 'commit'
}

/** Bottom panel of the history view: Commit / Diff / File tree tabs for the selected commit. */
export function CommitDetails({ hash, onSelectHash, onFilterPath }: {
  hash: string | null; onSelectHash: (h: string) => void
  /** "Filter file in grid" from the File tree tab. */
  onFilterPath?: (pathspec: string) => void
}) {
  const [tab, setTabState] = useState<DetailTab>(initialTab)
  const [detail, setDetail] = useState<CommitDetail | null>(null)
  const [err, setErr] = useState('')

  const setTab = (t: DetailTab) => { setTabState(t); localStorage.setItem(TAB_KEY, t) }
  const later = (fn: () => void) => setTimeout(fn, 0)
  const focusSel = (sel: string) => later(() => document.querySelector<HTMLElement>(sel)?.focus())
  useCommand('focusPane2', () => { setTab('commit'); focusSel('.history-meta') })
  useCommand('focusPane3', () => { setTab('diff'); focusSel('.history-filelist-scroll') })
  useCommand('focusPane4', () => { setTab('tree'); later(() => runCommand('fileTreeFocus')) })
  const cycle = (d: number) => setTab(TABS[(TABS.findIndex(t => t.id === tab) + d + TABS.length) % TABS.length].id)
  useCommand('nextTab', () => cycle(1))
  useCommand('prevTab', () => cycle(-1))
  useCommand('findFileInCommit', hash ? () => { setTab('tree'); later(() => runCommand('fileTreeFind')) } : null)

  useEffect(() => {
    setDetail(null); setErr('')
    if (!hash) return
    let live = true
    api.getCommitDetail(hash).then(d => live && setDetail(d)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [hash])

  const placeholder = !hash ? 'Select a commit' : err || (!detail ? 'Loading…' : '')
  return (
    <div className="history-details">
      <TabList className="history-dtabs" size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as DetailTab)}>
        {TABS.map(t => (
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
        {tab !== 'tree' && (placeholder
          ? <div className="history-details-empty">{hash && !err && !detail ? <Spinner size="tiny" label={placeholder} /> : placeholder}</div>
          : tab === 'commit'
            ? <CommitInfo detail={detail!} onSelectHash={onSelectHash} />
            : <CommitDiff source={{ kind: 'commit', hash: hash!, parents: detail!.commit.parents ?? [], parent: 0 }} files={detail!.files ?? []} onFilterPath={onFilterPath} onSelectHash={onSelectHash} />)}
      </div>
    </div>
  )
}

function CommitInfo({ detail, onSelectHash }: { detail: CommitDetail; onSelectHash: (h: string) => void }) {
  const c = detail.commit
  const { status } = useRepo()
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
      <div className="history-meta-line"><span className="muted">Author</span> {c.authorName} &lt;{c.authorEmail}&gt;</div>
      <div className="history-meta-line"><span className="muted">Date</span> {new Date(c.authorDate * 1000).toLocaleString()}</div>
      {c.committer && c.commitDate !== c.authorDate &&
        <div className="history-meta-line"><span className="muted">Committed</span> {c.committer}, {new Date(c.commitDate * 1000).toLocaleString()}</div>}
      {c.refs?.length > 0 &&
        <div className="history-meta-line"><span className="muted">Refs</span>{' '}
          <span className="ref-list"><RefLabels refs={c.refs} currentBranch={status && !status.detached ? status.branch : undefined} /></span>
        </div>}
      <div className="history-meta-line"><span className="muted">Changes</span> {files.length} file{files.length === 1 ? '' : 's'},{' '}
        <span className="plus">+{added}</span> <span className="minus">-{deleted}</span></div>
      <pre className="history-meta-body">{c.subject}{c.body ? `\n\n${c.body}` : ''}</pre>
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
