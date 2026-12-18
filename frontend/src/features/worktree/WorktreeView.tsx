import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, type DiffHunk, type FileChange, type FileDiff } from '../../api'
import {
  Badge, Button, Checkbox, CounterBadge, Input, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Spinner, Text, Textarea, Toolbar, Tooltip,
  type BadgeProps,
} from '@fluentui/react-components'
import {
  AddRegular, ArrowDownRegular, ArrowUndoRegular, ArrowUpRegular, CheckmarkRegular,
  ChevronDoubleDownRegular, ChevronDoubleUpRegular, HistoryRegular, SubtractRegular,
  BroomRegular, EyeOffRegular, FilterRegular, ChevronDownRegular, ChevronRightRegular, FolderFilled, FolderOpenFilled, WarningRegular,
} from '@fluentui/react-icons'
import { FileViewToggle, useFileView } from '../../components/FileViewToggle'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { treeRows, type TreeRow } from '../../components/fileGroups'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { setSettings, useSettings } from '../../state/settings'
import { messageProblems, stripTemplateComments, wrapBody } from './commitMessage'
import { Dialog } from '../../components/Dialog'
import { DiffView } from '../../components/DiffView'
import { BinaryView } from '../../components/BinaryView'
import { isImagePath } from '../history/diffSides'
import { DiffToolbar } from '../../components/DiffToolbar'
import { toDiffOptions } from '../../components/diffOptions'
import { useDiffPrefs } from '../../components/useDiffPrefs'
import { openResolveConflicts } from '../conflicts/conflictsStore'
import { keyName, runCommand, useCommand } from '../../state/hotkeys'
import { CommitOptionsPopover, NO_EXTRAS, type CommitExtras } from './CommitOptionsPopover'
import { FileHistoryDialog } from '../history/FileHistoryDialog'
import { buildHunkPatch, buildLinePatch } from './hunkPatch'
import { nextLineSelection } from '../../components/lineSelection'
import { useWorktreeMenu, type Area } from './useWorktreeMenu'
import { MoreMenu } from './MoreMenu'
import { canDestroy, filterChanges } from './fileFilter'
import { canCommitState, shouldRefillAfterUndo, stageAllPlan } from './commitState'
import { FlaggedFilesDialog } from './FlaggedFilesDialog'
import { CleanDialog } from './CleanDialog'
import './worktree.css'

interface Focus { area: Area; path: string }
const INDENT = 16

const LETTER: Record<string, string> = {
  modified: 'M', added: 'A', deleted: 'D', renamed: 'R', copied: 'C',
  untracked: '?', ignored: '!', conflicted: 'U', typechange: 'T',
}

const STATE_COLOR: Record<string, BadgeProps['color']> = {
  modified: 'warning', typechange: 'warning', added: 'success', deleted: 'danger',
  renamed: 'brand', copied: 'brand', untracked: 'subtle', ignored: 'subtle', conflicted: 'danger',
}

/** Icon-only toolbar button with a tooltip. */
function IconBtn({ label, icon, disabled, onClick }: {
  label: string; icon: React.ReactElement; disabled?: boolean; onClick: () => void
}) {
  return (
    <Tooltip content={label} relationship="label" withArrow>
      <Button appearance="subtle" size="small" icon={icon} disabled={disabled} onClick={onClick} />
    </Tooltip>
  )
}

function FileRow({ f, selected, focused, onClick, onDoubleClick, onContextMenu, depth }: {
  f: FileChange; selected: boolean; focused: boolean
  onClick: (e: React.MouseEvent) => void; onDoubleClick: () => void; onContextMenu: (e: React.MouseEvent) => void
  /** Tree view: indentation level; the directory part is then not repeated. */
  depth?: number
}) {
  // An ignored folder entry ("node_modules/") is shown as a leaf named "node_modules/".
  const trail = f.path.endsWith('/') ? '/' : ''
  const bare = trail ? f.path.slice(0, -1) : f.path
  const i = bare.lastIndexOf('/')
  const dir = depth === undefined && i >= 0 ? bare.slice(0, i + 1) : ''
  const name = (i >= 0 ? bare.slice(i + 1) : bare) + trail
  return (
    <div className={`worktree-row${selected ? ' selected' : ''}${focused ? ' focused' : ''}`}
         style={depth !== undefined ? { paddingLeft: 8 + 16 + depth * INDENT } : undefined}
         onClick={onClick} onDoubleClick={onDoubleClick} onContextMenu={onContextMenu} title={f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}>
      <Badge className="worktree-state" size="small" appearance="tint" shape="rounded"
             color={STATE_COLOR[f.state] ?? 'informative'}>{LETTER[f.state] ?? '?'}</Badge>
      <span className="worktree-path">
        <span className="worktree-dir">{dir}</span><span className="worktree-file">{name}</span>
      </span>
      {f.added >= 0 && f.deleted >= 0 && (f.added > 0 || f.deleted > 0) && (
        <span className="worktree-counts">
          <span className="worktree-plus">+{f.added}</span><span className="worktree-minus">-{f.deleted}</span>
        </span>
      )}
    </div>
  )
}

function Section({ title, total, area, files, rows, selected, focus, activeDir, onRowClick, onRowDouble, onRowContext, onDirContext, onToggleDir, buttons }: {
  title: string; area: Area; files: FileChange[]
  /** Unfiltered file count; when larger than files.length the title shows "(filtered)". */
  total?: number; selected: Set<string>; focus: Focus | null
  /** Tree view rows; null for the flat list. */
  rows: TreeRow<FileChange>[] | null
  onRowClick: (area: Area, path: string, e: React.MouseEvent) => void
  onRowDouble: (area: Area, f: FileChange) => void
  onRowContext: (area: Area, path: string, e: React.MouseEvent) => void
  /** Folder whose context menu was opened last (highlighted). */
  activeDir: string | null
  onDirContext: (area: Area, dir: string, e: React.MouseEvent) => void
  onToggleDir: (area: Area, dir: string) => void
  buttons: React.ReactNode
}) {
  const { t } = useTranslation()
  const fileRow = (f: FileChange, depth?: number) => (
    <FileRow key={f.path} f={f} depth={depth}
      selected={selected.has(f.path)}
      focused={focus?.area === area && focus.path === f.path}
      onClick={e => onRowClick(area, f.path, e)}
      onDoubleClick={() => onRowDouble(area, f)}
      onContextMenu={e => onRowContext(area, f.path, e)} />
  )
  return (
    <div className="worktree-section">
      <div className="worktree-section-head">
        <Text weight="semibold" size={300}>{title}</Text>
        {total !== undefined && total > files.length && <Text size={200} className="worktree-filtered">{t('commit.filtered')}</Text>}
        <CounterBadge count={files.length} showZero size="small" appearance="ghost" color="informative" />
        <Toolbar size="small" className="worktree-section-tools">{buttons}</Toolbar>
      </div>
      <div className="worktree-list" tabIndex={0} data-area={area}>
        {files.length === 0 && <Text italic className="worktree-empty">{t('commit.noFiles')}</Text>}
        {rows ? rows.map(r => r.kind === 'file' ? fileRow(r.item, r.depth) : (
          <div key={`d:${r.path}`} className={`worktree-row worktree-dir-row${activeDir === r.path ? ' focused' : ''}`} title={r.path}
               style={{ paddingLeft: 8 + r.depth * INDENT }} onClick={() => onToggleDir(area, r.path)}
               onContextMenu={e => onDirContext(area, r.path, e)}>
            <span className="worktree-twisty">{r.open ? <ChevronDownRegular /> : <ChevronRightRegular />}</span>
            {r.open ? <FolderOpenFilled className="worktree-folder" /> : <FolderFilled className="worktree-folder" />}
            <span className="worktree-path">{r.label}</span>
          </div>
        )) : files.map(f => fileRow(f))}
      </div>
    </div>
  )
}

export function WorktreeView() {
  const { t } = useTranslation()
  const { status, revision, run, notify } = useRepo()
  const settings = useSettings()
  const [query, setQuery] = useState('')
  const [ignored, setIgnored] = useState<FileChange[]>([])
  const showIgnored = settings.commitShowIgnored
  // Ignored files are not part of `status`; load them on every refresh while shown.
  useEffect(() => {
    if (!showIgnored) { setIgnored([]); return }
    let cancelled = false
    api.listIgnored().then(l => { if (!cancelled) setIgnored(l) }).catch(() => { if (!cancelled) setIgnored([]) })
    return () => { cancelled = true }
  }, [showIgnored, revision])
  const unstagedAll = useMemo(() => [...(status?.unstaged ?? []), ...ignored], [status, ignored])
  // Everything below (selection, ranges, menus) only sees the visible files.
  const unstaged = useMemo(
    () => filterChanges(unstagedAll, { query, showUntracked: settings.commitShowUntracked }),
    [unstagedAll, query, settings.commitShowUntracked])
  const staged = useMemo(() => filterChanges(status?.staged ?? [], { query, showUntracked: true }), [status, query])
  const conflicts = useMemo(() => filterChanges(status?.conflicts ?? [], { query, showUntracked: true }), [status, query])

  const [sel, setSel] = useState<Record<Area, Set<string>>>({
    unstaged: new Set(), staged: new Set(), conflicts: new Set(),
  })
  const [focus, setFocus] = useState<Focus | null>(null)
  const anchor = useRef<Record<Area, string>>({ unstaged: '', staged: '', conflicts: '' })
  const [view, setView] = useFileView('worktree.fileView')
  const [leftW, setLeftW, leftInit] = useSplitSize('layout.worktreeListWidth', 340)
  const [commitH, setCommitH, commitInit] = useSplitSize('layout.worktreeCommitHeight', 150)
  const [collapsed, setCollapsed] = useState<Record<Area, Set<string>>>({
    unstaged: new Set(), staged: new Set(), conflicts: new Set(),
  })
  const [diff, setDiff] = useState<FileDiff | null>(null)
  const [confirm, setConfirm] = useState<null | { kind: 'files'; paths: string[]; untracked: number } | { kind: 'hunk'; hunk: DiffHunk } | { kind: 'lines'; count: number }>(null)
  const [lineSel, setLineSel] = useState<Set<string>>(new Set())
  const [lineAnchor, setLineAnchor] = useState<string | null>(null)

  const [message, setMessage] = useState('')
  const [amend, setAmend] = useState(false)
  const [signOff, setSignOff] = useState(false)
  const [resetAuthor, setResetAuthor] = useState(false)
  const [extras, setExtras] = useState<CommitExtras>(NO_EXTRAS)
  const [busy, setBusy] = useState(false)
  // `warn`: the upstream the commit is already on (from the fresh status that decided to ask), else ''.
  const [undo, setUndo] = useState<{ first: string; warn: string } | null>(null)
  const undoAsking = useRef(false) // a double click must not start a second ask
  const undoRunning = useRef(false) // ... nor undo a second commit
  const askUndo2 = useConfirm('undoCommit')
  const dontAskUndo = useDontAskAgain('undoCommit', undo !== null)
  // 'discardChanges' is locked: always asked, so this renders no checkbox and the Discard handler needs no commit().
  const dontAskDiscard = useDontAskAgain('discardChanges', confirm !== null)
  const [recent, setRecent] = useState<string[]>([])
  // Ctrl+Up/Down history: the cached list, the position in it (-1 = the draft) and the draft.
  const histCache = useRef<string[] | null>(null)
  const histIdx = useRef(-1)
  const histDraft = useRef('')
  const templateErrShown = useRef(false)
  const templateRef = useRef('') // last prefilled template text
  const amendRef = useRef(false) // current Amend state, readable from async callbacks
  const amendLoaded = useRef<string | null>(null) // HEAD message put in the box by Amend

  const lists: Record<Area, FileChange[]> = { unstaged, staged, conflicts }

  // Tree view rows per area, and the files in on-screen order (shift-click ranges follow it).
  const rows = useMemo(() => {
    if (view !== 'tree') return null
    const pathOf = (f: FileChange) => f.path
    return {
      unstaged: treeRows(unstaged, pathOf, collapsed.unstaged),
      staged: treeRows(staged, pathOf, collapsed.staged),
      conflicts: treeRows(conflicts, pathOf, collapsed.conflicts),
    }
  }, [view, unstaged, staged, conflicts, collapsed])
  const shown = (a: Area): FileChange[] =>
    rows ? rows[a].flatMap(r => r.kind === 'file' ? [r.item] : []) : lists[a]

  const toggleDir = (area: Area, dir: string) => setCollapsed(prev => {
    const s = new Set(prev[area])
    if (s.has(dir)) s.delete(dir); else s.add(dir)
    return { ...prev, [area]: s }
  })

  // Keep selection/focus stable across refreshes: drop vanished files only.
  useEffect(() => {
    if (!status) return
    setSel(prev => {
      const next = { ...prev }
      let changed = false
      for (const a of ['unstaged', 'staged', 'conflicts'] as Area[]) {
        const exist = new Set(lists[a].map(f => f.path))
        const kept = new Set([...prev[a]].filter(p => exist.has(p)))
        if (kept.size !== prev[a].size) { next[a] = kept; changed = true }
      }
      return changed ? next : prev
    })
    setFocus(f => {
      if (!f) return f
      if (lists[f.area].some(x => x.path === f.path)) return f
      // The file may have moved to the other list (stage/unstage): follow it.
      const other: Area = f.area === 'staged' ? 'unstaged' : 'staged'
      if (f.area !== 'conflicts' && lists[other].some(x => x.path === f.path)) return { area: other, path: f.path }
      return null
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [status, unstaged, staged, conflicts])

  const diffKey = useRef('')
  // Whitespace mode / treat-as-text the displayed diff was fetched with (they can lag behind the prefs).
  const [fetched, setFetched] = useState({ ws: '', text: false })
  // Load the diff of the focused file whenever focus or revision changes.
  const [diffPrefs] = useDiffPrefs()
  const diffOptsKey = JSON.stringify(toDiffOptions(diffPrefs, 0))
  useEffect(() => {
    if (!focus) { setDiff(null); return }
    let cancelled = false
    // When focus moves to another file *or the other area of the same file*,
    // clear immediately so stale hunks/actions are never shown; on a plain
    // refresh (revision change) keep the old diff to avoid flicker.
    const key = `${focus.area}\0${focus.path}`
    if (diffKey.current !== key) { diffKey.current = key; setDiff(null) }
    if (focus.path.endsWith('/') && focus.area === 'unstaged' && ignored.some(f => f.path === focus.path)) { setDiff(null); return }
    const opts = toDiffOptions(diffPrefs, 0)
    api.getWorkingDiff(focus.path, focus.area === 'staged', opts).then(d => { if (!cancelled) { setDiff(d); setFetched({ ws: opts.ignoreWhitespace, text: opts.treatAsText }) } })
      .catch(() => { if (!cancelled) setDiff(null) })
    return () => { cancelled = true }
  }, [focus, revision, diffOptsKey]) // eslint-disable-line react-hooks/exhaustive-deps

  const onRowClick = useCallback((area: Area, path: string, e: React.MouseEvent) => {
    const list = shown(area)
    const idx = list.findIndex(f => f.path === path)
    setSel(prev => {
      const next: Record<Area, Set<string>> = { unstaged: new Set(), staged: new Set(), conflicts: new Set() }
      if (e.ctrlKey || e.metaKey) {
        next[area] = new Set(prev[area])
        if (next[area].has(path)) next[area].delete(path); else next[area].add(path)
        anchor.current[area] = path
      } else if (e.shiftKey) {
        const ai = Math.max(0, list.findIndex(f => f.path === anchor.current[area]))
        const a = Math.min(ai, idx), b = Math.max(ai, idx)
        next[area] = new Set(list.slice(a, b + 1).map(f => f.path))
      } else {
        next[area] = new Set([path])
        anchor.current[area] = path
      }
      return next
    })
    setFocus({ area, path })
    setCtxDir(null)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unstaged, staged, conflicts, rows])

  const selPaths = (a: Area) => lists[a].filter(f => sel[a].has(f.path)).map(f => f.path)

  // Stage/unstage all: the fast path only when nothing is hidden or ignored.
  const stageVisible = () => {
    const plan = stageAllPlan(unstaged, status?.unstaged ?? [])
    return plan.fast ? run(() => api.stageAll()) : stagePaths(plan.paths)
  }
  const unstageVisible = () => staged.length === (status?.staged.length ?? 0)
    ? run(() => api.unstageAll()) : unstagePaths(staged.map(f => f.path))
  const stagePaths = (paths: string[]) => {
    if (paths.length === 0) return false
    const ign = new Set(unstaged.filter(f => f.state === 'ignored').map(f => f.path))
    const forced = paths.filter(p => ign.has(p))
    const normal = paths.filter(p => !ign.has(p))
    return run(async () => {
      if (normal.length > 0) await api.stage(normal)
      if (forced.length > 0) await api.stageIgnored(forced)
    })
  }
  const unstagePaths = (paths: string[]) => {
    if (paths.length === 0) return
    // A staged rename's deletion lives at oldPath: unstage both sides.
    const withOld = new Set(paths)
    for (const f of staged) if (withOld.has(f.path) && f.oldPath && (f.state === 'renamed' || f.state === 'copied')) withOld.add(f.oldPath)
    return run(() => api.unstage([...withOld]))
  }

  const onRowDouble = (area: Area, f: FileChange) => {
    if (area === 'staged') unstagePaths([f.path]); else stagePaths([f.path])
  }

  const askDiscard = () => discardPaths(selPaths('unstaged'))

  const discardPaths = (all: string[]) => {
    // Ignored folder entries are view-only for destructive actions.
    const blocked = new Set(unstaged.filter(f => !canDestroy([f])).map(f => f.path))
    const paths = all.filter(p => !blocked.has(p))
    if (paths.length === 0) return
    const set = new Set(paths)
    setConfirm({ kind: 'files', paths, untracked: unstaged.filter(f => set.has(f.path) && (f.state === 'untracked' || f.state === 'ignored')).length })
  }

  // ----- context menu (Git Extensions' FormCommit file list menu) -----
  const [history, setHistory] = useState<{ path: string; isDir: boolean } | null>(null)
  const [ctxDir, setCtxDir] = useState<{ area: Area; dir: string } | null>(null)
  const selectOnly = (area: Area, paths: Set<string>) =>
    setSel({ unstaged: new Set(), staged: new Set(), conflicts: new Set(), [area]: paths })
  /** Every folder (and parent folder) of the files of an area under dir. */
  const dirsUnder = (area: Area, dir: string) => {
    const out = new Set<string>()
    for (const f of lists[area]) {
      if (!f.path.startsWith(dir + '/')) continue
      const parts = f.path.split('/')
      for (let i = 1; i < parts.length; i++) {
        const d = parts.slice(0, i).join('/')
        if (d === dir || d.startsWith(dir + '/')) out.add(d)
      }
    }
    return out
  }
  const reveal = (area: Area, path: string) => {
    anchor.current[area] = path
    setSel({ unstaged: new Set(), staged: new Set(), conflicts: new Set(), [area]: new Set([path]) })
    setFocus({ area, path })
    // Open collapsed folders above the file (tree view).
    setCollapsed(prev => ({ ...prev, [area]: new Set([...prev[area]].filter(d => !path.startsWith(d + '/'))) }))
    requestAnimationFrame(() => focusList(area))
  }
  const [flaggedOpen, setFlaggedOpen] = useState(false)
  const [cleanOpen, setCleanOpen] = useState(false)
  const menu = useWorktreeMenu({
    lists, stage: p => void stagePaths(p), unstage: p => void unstagePaths(p), discard: discardPaths,
    history: (path, isDir) => setHistory({ path, isDir }), reveal,
    selectAll: area => { setCtxDir(null); selectOnly(area, new Set(lists[area].map(f => f.path))) },
    expandAll: (area, dir) => setCollapsed(prev => {
      const under = dirsUnder(area, dir)
      return { ...prev, [area]: new Set([...prev[area]].filter(d => !under.has(d))) }
    }),
    collapseAll: (area, dir) => setCollapsed(prev => ({ ...prev, [area]: new Set([...prev[area], ...dirsUnder(area, dir)]) })),
  })
  const target = (area: Area, paths: Set<string>, focusPath: string | undefined) => ({
    area,
    files: lists[area].filter(f => paths.has(f.path)),
    focus: lists[area].find(f => f.path === focusPath) ?? null,
  })
  const onDirContext = (area: Area, dir: string, e: React.MouseEvent) => {
    e.preventDefault()
    // A folder stands for every file under it: select them so it is clear what the menu acts on.
    const paths = new Set(lists[area].filter(f => f.path.startsWith(dir + '/')).map(f => f.path))
    selectOnly(area, paths)
    setCtxDir({ area, dir })
    menu.openMenu(e.clientX, e.clientY, { ...target(area, paths, undefined), dir })
  }
  const onRowContext = (area: Area, path: string, e: React.MouseEvent) => {
    e.preventDefault()
    setCtxDir(null)
    // Right-click on an unselected file selects just that file (like a click).
    let paths = sel[area]
    if (!paths.has(path)) {
      paths = new Set([path])
      anchor.current[area] = path
      setSel({ unstaged: new Set(), staged: new Set(), conflicts: new Set(), [area]: paths })
    }
    setFocus({ area, path })
    menu.openMenu(e.clientX, e.clientY, target(area, paths, path))
  }

  // ----- hunk actions -----
  const hunkAction = async (hunk: DiffHunk, mode: 'stage' | 'unstage' | 'discard') => {
    if (!diff) return
    const patch = buildHunkPatch(diff, hunk)
    await run(() => mode === 'stage' ? api.applyPatch(patch, true, false)
      : mode === 'unstage' ? api.applyPatch(patch, true, true)
      : api.applyPatch(patch, false, true))
  }

  // Selected lines belong to one diff: drop them when it (or the focused file) changes.
  useEffect(() => { setLineSel(new Set()); setLineAnchor(null) }, [diff?.raw, focus])

  // Patches built from a whitespace-ignored or submodule-log diff do not apply, so staging needs the exact diff.
  const exactDiff = diffPrefs.ignoreWhitespace === '' && !diffPrefs.treatAsText && fetched.ws === '' && !fetched.text && !diff?.submodule
  const canLines = exactDiff && !!diff && !!focus && focus.area !== 'conflicts' && !diff.binary && diff.state !== 'renamed' && diff.state !== 'copied'
  const onLineClick = (key: string, e: React.MouseEvent) => {
    if (!diff) return
    setLineSel(nextLineSelection(diff, lineSel, lineAnchor, key, { shift: e.shiftKey, ctrl: e.ctrlKey || e.metaKey }))
    if (!e.shiftKey) setLineAnchor(key)
  }
  const lineAction = async (mode: 'stage' | 'unstage' | 'reset') => {
    if (!diff) return
    let patch: string | null
    try { patch = buildLinePatch(diff, lineSel, mode !== 'stage') } catch (err) { notify(errorMessage(err), 'error'); return }
    if (patch === null) return
    const p = patch
    await run(() => api.applyPatch(p, mode !== 'reset', mode !== 'stage'))
  }
  const lineN = t('commit.line', { count: lineSel.size })
  const ignoredFolder = !!focus && focus.path.endsWith('/') && lists[focus.area].some(f => f.path === focus.path && f.state === 'ignored')
  // Images and binary files get a preview / size summary instead of a text diff.
  const focusFile = focus && focus.area !== 'conflicts' ? (focus.area === 'staged' ? status?.staged : status?.unstaged)?.find(f => f.path === focus.path) : undefined
  const binaryFile = focusFile && !ignoredFolder && (isImagePath(focusFile.path) || diff?.binary) ? focusFile : null
  const canResetLines = focus?.area === 'unstaged' && diff?.state !== 'untracked'

  const onRightKey = (e: React.KeyboardEvent) => {
    if (!canLines || lineSel.size === 0) return
    const el = e.target as HTMLElement
    if (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName)) return
    const k = keyName(e)
    const handled = () => { e.preventDefault(); e.stopPropagation() }
    if (k === 'S' && focus?.area === 'unstaged') { handled(); void lineAction('stage') }
    else if (k === 'U' && focus?.area === 'staged') { handled(); void lineAction('unstage') }
    else if (k === 'R' && canResetLines) { handled(); setConfirm({ kind: 'lines', count: lineSel.size }) }
    else if (k === 'Escape') { handled(); setLineSel(new Set()); setLineAnchor(null) }
  }

  const hunkActions = exactDiff && diff && focus && focus.area !== 'conflicts' && !diff.binary && diff.state !== 'untracked'
    ? (hunk: DiffHunk) => focus.area === 'unstaged' ? (
      <span className="worktree-hunk-actions">
        <Button size="small" icon={<AddRegular />} onClick={() => hunkAction(hunk, 'stage')}>{t('commit.hunk.stage')}</Button>
        <Button size="small" icon={<ArrowUndoRegular />} className="worktree-danger-text"
          onClick={() => setConfirm({ kind: 'hunk', hunk })}>{t('commit.hunk.discard')}</Button>
      </span>
    ) : (
      <span className="worktree-hunk-actions">
        <Button size="small" icon={<SubtractRegular />} onClick={() => hunkAction(hunk, 'unstage')}>{t('commit.hunk.unstage')}</Button>
      </span>
    ) : undefined

  // ----- commit -----
  const canCommit = canCommitState({ busy, message, template: templateRef.current, stagedCount: status?.staged.length ?? 0, amend })

  // commit.template pre-fills an empty message box (not while amending).
  const loadTemplate = async () => {
    try {
      const tpl = await api.commitTemplate()
      const text = tpl === '' ? '' : stripTemplateComments(tpl)
      templateRef.current = text
      if (text !== '') setMessage(cur => cur.trim() === '' ? text : cur)
    } catch (err) {
      if (!templateErrShown.current) { templateErrShown.current = true; notify(errorMessage(err), 'error') }
    }
  }
  useEffect(() => { void loadTemplate() }, []) // eslint-disable-line react-hooks/exhaustive-deps

  // Recent messages: the menu always reloads; Ctrl+Up/Down use a list cached until the repository changes.
  useEffect(() => { histCache.current = null; histIdx.current = -1 }, [revision])
  const loadRecent = async (open: boolean) => {
    if (!open) return
    try { setRecent(await api.recentCommitMessages(20)) } catch (err) { notify(errorMessage(err), 'error') }
  }
  const stepHistory = async (dir: 1 | -1) => {
    if (histCache.current === null) {
      try { histCache.current = await api.recentCommitMessages(20) } catch (err) { notify(errorMessage(err), 'error'); return }
    }
    const list = histCache.current
    const next = Math.max(-1, Math.min(list.length - 1, histIdx.current + dir))
    if (next === histIdx.current) return
    if (histIdx.current === -1) histDraft.current = message
    histIdx.current = next
    setMessage(next === -1 ? histDraft.current : list[next])
  }

  const doCommit = async (push: boolean) => {
    if (!canCommit || (push && amend)) return
    setBusy(true)
    try {
      const hash = await run(() => api.commit({
        message: settings.commitAutoWrap ? wrapBody(message, settings.commitLineLength) : message,
        amend, signOff, resetAuthor, ...extras,
        author: extras.author.trim(), date: extras.date.trim(), gpgSign: extras.gpgSign.trim(),
      }))
      if (hash) {
        setMessage(''); setAmend(false); amendRef.current = false; amendLoaded.current = null; setResetAuthor(false); setExtras(NO_EXTRAS)
        void loadTemplate()
        notify(t('commit.committed', { hash: hash.slice(0, 7) }))
        if (push && !runCommand('quickPush')) {
          notify(t('commit.pushNotStarted'), 'error')
        }
      }
    } finally { setBusy(false) }
  }

  const askUndo = async () => {
    if (undoAsking.current || undoRunning.current) return
    undoAsking.current = true
    try {
      let m = ''
      try { m = await api.lastCommitMessage() } catch (err) { notify(errorMessage(err), 'error'); return }
      const first = m.split('\n')[0]
      // A published commit always asks: the force-push warning must be seen. The status is read fresh (not the
      // state copy, which can be stale); when it cannot be read, ask (without the warning, which is not known).
      let warn = '', published = true
      try {
        const st = await api.getStatus()
        published = !!st.upstream && st.ahead === 0
        if (published) warn = st.upstream
      } catch { /* ask */ }
      if (published) setUndo({ first, warn })
      else askUndo2(() => setUndo({ first, warn: '' }), () => { void doUndo() })
    } finally { undoAsking.current = false }
  }
  const doUndo = async () => {
    if (undoRunning.current) return
    undoRunning.current = true
    setUndo(null)
    setBusy(true)
    try {
      const m = await run(() => api.undoLastCommit())
      if (m !== undefined) {
        setAmend(false); amendRef.current = false; setResetAuthor(false); amendLoaded.current = null
        if (shouldRefillAfterUndo(message, templateRef.current)) setMessage(m)
        notify(t('commit.undone'))
      }
    } finally { setBusy(false); undoRunning.current = false }
  }

  const onAmend = async (checked: boolean) => {
    setAmend(checked)
    amendRef.current = checked
    if (!checked) setResetAuthor(false)
    if (checked && (message.trim() === '' || message === templateRef.current)) {
      try {
        const m = await api.lastCommitMessage()
        if (!amendRef.current) return // unticked while loading
        amendLoaded.current = m
        setMessage(m)
      } catch { /* ignore */ }
    } else if (!checked && amendLoaded.current !== null) {
      // Unticked with HEAD's message still untouched: give the box back its template.
      if (message === amendLoaded.current) setMessage(templateRef.current)
      amendLoaded.current = null
    }
  }

  // ----- keyboard (Git Extensions' FormCommit keys) -----
  const msgRef = useRef<HTMLTextAreaElement>(null)
  const focusList = (a: Area) => document.querySelector<HTMLElement>(`.worktree-list[data-area="${a}"]`)?.focus()
  useCommand('focusPane1', () => focusList('unstaged'))
  useCommand('focusPane2', () => document.querySelector<HTMLElement>('.worktree-right .diff')?.focus())
  useCommand('focusPane3', () => focusList('staged'))
  useCommand('focusPane4', () => msgRef.current?.focus())

  const moveFocus = (d: 1 | -1) => {
    const area = focus?.area ?? 'unstaged'
    const list = shown(area)
    if (list.length === 0) return
    const i = list.findIndex(f => f.path === focus?.path)
    const n = list[Math.max(0, Math.min(list.length - 1, i < 0 ? 0 : i + d))]
    anchor.current[area] = n.path
    setSel({ unstaged: new Set(), staged: new Set(), conflicts: new Set(), [area]: new Set([n.path]) })
    setFocus({ area, path: n.path })
  }

  const onListKey = (e: React.KeyboardEvent) => {
    const k = keyName(e)
    const area = (e.target as HTMLElement).closest<HTMLElement>('.worktree-list')?.dataset.area as Area | undefined
    if (!area) return
    const handled = () => { e.preventDefault(); e.stopPropagation() }
    if (menu.onKey(e, target(area, sel[area], focus?.area === area ? focus.path : undefined))) { handled(); return }
    if (k === 'Ctrl+N' || k === 'Alt+Down' || k === 'Down') { handled(); moveFocus(1) }
    else if (k === 'Ctrl+P' || k === 'Alt+Up' || k === 'Up') { handled(); moveFocus(-1) }
    else if (k === 'S' && area !== 'staged') { handled(); void stagePaths(selPaths(area)) }
    else if (k === 'U' && area === 'staged') { handled(); void unstagePaths(selPaths('staged')) }
    else if (k === 'R' && area === 'unstaged') { handled(); askDiscard() }
    else if (k === 'Ctrl+S') { handled(); void stageVisible() }
    else if (k === 'H' && focus) { handled(); setHistory({ path: focus.path, isDir: false }) }
    else if (k === 'Shift+F4' && focus) { handled(); void api.openWorkingFile(focus.path).catch(err => notify(errorMessage(err), 'error')) }
    else if (k === 'Enter' && focus) { handled(); if (area === 'conflicts') openResolveConflicts(); else onRowDouble(area, lists[area].find(f => f.path === focus.path)!) }
  }

  const maxLen = settings.commitLineLength
  const problems = useMemo(() => messageProblems(message, maxLen), [message, maxLen])
  const firstLen = problems.subjectLength
  const hintClass = firstLen > maxLen ? 'bad' : firstLen > 50 ? 'warn' : ''

  const stageBtns = (
    <>
      <IconBtn label={t('commit.action.stageSelected')} icon={<ArrowDownRegular />} disabled={sel.unstaged.size === 0}
        onClick={() => stagePaths(selPaths('unstaged'))} />
      <IconBtn label={t('commit.action.stageAll')} icon={<ChevronDoubleDownRegular />} disabled={unstaged.length === 0}
        onClick={() => void stageVisible()} />
      <IconBtn label={t('commit.action.discardSelected')} icon={<ArrowUndoRegular />} disabled={sel.unstaged.size === 0}
        onClick={askDiscard} />
      <MoreMenu items={[
        { label: t('commit.action.showUntracked'), checked: settings.commitShowUntracked, onClick: () => setSettings({ commitShowUntracked: !settings.commitShowUntracked }) },
        { label: t('commit.action.showIgnored'), checked: settings.commitShowIgnored, onClick: () => setSettings({ commitShowIgnored: !settings.commitShowIgnored }) },
        { label: t('commit.action.clean'), icon: <BroomRegular />, onClick: () => setCleanOpen(true) },
        { label: t('commit.action.flagged'), icon: <EyeOffRegular />, onClick: () => setFlaggedOpen(true) },
      ]} />
    </>
  )
  const unstageBtns = (
    <>
      <IconBtn label={t('commit.action.unstageSelected')} icon={<ArrowUpRegular />} disabled={sel.staged.size === 0}
        onClick={() => unstagePaths(selPaths('staged'))} />
      <IconBtn label={t('commit.action.unstageAll')} icon={<ChevronDoubleUpRegular />} disabled={staged.length === 0}
        onClick={() => void unstageVisible()} />
    </>
  )
  const conflictBtns = (<>
    <IconBtn label={t('commit.action.resolveConflicts')} icon={<WarningRegular />} onClick={openResolveConflicts} />
    <IconBtn label={t('commit.action.markResolved')} icon={<CheckmarkRegular />} disabled={sel.conflicts.size === 0}
      onClick={() => stagePaths(selPaths('conflicts'))} />
  </>)

  if (!status) return <div className="placeholder"><Spinner size="tiny" label={t('common.loading')} /></div>

  return (
    <div className="worktree">
      <div className="worktree-main">
        <div className="worktree-left" style={{ width: leftW }} onKeyDown={onListKey}>
          <div className="worktree-filter">
            <FileViewToggle value={view} onChange={setView} />
            <Input size="small" className="worktree-filter-input" contentBefore={<FilterRegular />} placeholder={t('commit.filterFiles')}
              aria-label={t('commit.filterFiles')} value={query} onChange={(_, d) => setQuery(d.value)}
              onKeyDown={e => { if (e.key === 'Escape' && query) { e.stopPropagation(); setQuery('') } }} />
          </div>
          {conflicts.length > 0 && (
            <Section title={t('commit.section.conflicts')} total={status.conflicts.length} area="conflicts" files={conflicts} rows={rows?.conflicts ?? null} selected={sel.conflicts} focus={focus}
              onRowClick={onRowClick} onRowDouble={() => openResolveConflicts()} onRowContext={onRowContext} activeDir={ctxDir?.area === 'conflicts' ? ctxDir.dir : null} onDirContext={onDirContext} onToggleDir={toggleDir} buttons={conflictBtns} />
          )}
          <Section title={t('commit.section.unstaged')} total={unstagedAll.length} area="unstaged" files={unstaged} rows={rows?.unstaged ?? null} selected={sel.unstaged} focus={focus}
            onRowClick={onRowClick} onRowDouble={onRowDouble} onRowContext={onRowContext} activeDir={ctxDir?.area === 'unstaged' ? ctxDir.dir : null} onDirContext={onDirContext} onToggleDir={toggleDir} buttons={stageBtns} />
          <Section title={t('commit.section.staged')} total={status.staged.length} area="staged" files={staged} rows={rows?.staged ?? null} selected={sel.staged} focus={focus}
            onRowClick={onRowClick} onRowDouble={onRowDouble} onRowContext={onRowContext} activeDir={ctxDir?.area === 'staged' ? ctxDir.dir : null} onDirContext={onDirContext} onToggleDir={toggleDir} buttons={unstageBtns} />
        </div>
        <Splitter dir="col" size={leftW} onChange={setLeftW} initial={leftInit} min={220} minRest={260} />
        <div className="worktree-right" onKeyDown={onRightKey}>
          {focus && <div className="worktree-diff-title">
            <Text size={200} className="worktree-diff-path">{focus.path}</Text>
            <Badge size="small" appearance="outline" color={focus.area === 'staged' ? 'success' : 'informative'}>
              {focus.area === 'staged' ? t('commit.badge.staged') : t('commit.badge.workingTree')}
            </Badge>
            <span className="spacer" />
            {canLines && lineSel.size > 0 && (focus.area === 'unstaged' ? (<>
              <Button size="small" icon={<AddRegular />} onClick={() => void lineAction('stage')}>{t('commit.stageLines', { lines: lineN })}</Button>
              {canResetLines && (
                <Button size="small" icon={<ArrowUndoRegular />} className="worktree-danger-text"
                  onClick={() => setConfirm({ kind: 'lines', count: lineSel.size })}>{t('commit.resetLines', { lines: lineN })}</Button>
              )}
            </>) : (
              <Button size="small" icon={<SubtractRegular />} onClick={() => void lineAction('unstage')}>{t('commit.unstageLines', { lines: lineN })}</Button>
            ))}
            <DiffToolbar allowStagingWarning />
          </div>}
          {ignoredFolder
            ? <div className="diff-empty">{t('commit.ignoredFolder')}</div>
            : binaryFile ? <BinaryView source={{ kind: 'worktree', staged: focus!.area === 'staged' }} file={binaryFile} />
            : <DiffView diff={diff} renderHunkActions={hunkActions}
                selectedLines={canLines ? lineSel : undefined} onLineClick={canLines ? onLineClick : undefined} />}
        </div>
      </div>

      <Splitter dir="row" after size={commitH} onChange={setCommitH} initial={commitInit} min={110} minRest={200} />
      <div className="worktree-commit" style={{ height: commitH }}>
        <Textarea ref={msgRef} value={message} placeholder={t('commit.messagePlaceholder')} resize="none"
          aria-label={t('commit.message')} className="worktree-msg" textarea={{
            className: settings.commitShowGuide ? 'worktree-msg-input worktree-msg-guide' : 'worktree-msg-input',
            style: settings.commitShowGuide ? { '--commit-guide': `${maxLen}ch` } as React.CSSProperties : undefined,
          }}
          onChange={(_, d) => { histIdx.current = -1; setMessage(d.value) }}
          onKeyDown={e => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) { e.preventDefault(); void doCommit(e.shiftKey); return }
            const k = keyName(e)
            // preventDefault keeps the global Ctrl+Up (Push) / Ctrl+Down (Pull) hotkeys from firing here.
            if (k === 'Ctrl+Up') { e.preventDefault(); void stepHistory(1) }
            else if (k === 'Ctrl+Down') { e.preventDefault(); void stepHistory(-1) }
          }} />
        <div className="worktree-commit-bar">
          <IconBtn label={t('commit.undoLast')} icon={<ArrowUndoRegular />}
            disabled={!status?.headHash || status.state !== 'normal' || busy} onClick={() => void askUndo()} />
          <div className="worktree-hints">
            <Text size={200} className={`worktree-hint ${hintClass}`}>{t('commit.firstLine', { len: firstLen, max: maxLen })}</Text>
            {settings.commitWarnSecondLine && problems.secondLineNotEmpty
              ? <Text size={200} className="worktree-hint warn">{t('commit.secondLine')}</Text>
              : problems.longLines.length > 0
                ? <Text size={200} className="worktree-hint warn">{t('commit.longLine', { line: problems.longLines[0], max: maxLen })}</Text>
                : null}
          </div>
          <Menu onOpenChange={(_, d) => void loadRecent(d.open)}>
            <MenuTrigger disableButtonEnhancement>
              <Tooltip content={t('commit.recentTip')} relationship="label" withArrow>
                <Button appearance="subtle" size="small" icon={<HistoryRegular />} aria-label={t('commit.recent')} />
              </Tooltip>
            </MenuTrigger>
            <MenuPopover>
              <MenuList>
                {recent.length === 0 && <MenuItem disabled>{t('commit.noRecent')}</MenuItem>}
                {recent.map(m => {
                  const first = m.split('\n')[0]
                  return <MenuItem key={m} onClick={() => { histIdx.current = -1; setMessage(m) }}>
                    {first.length > 80 ? first.slice(0, 80) + '…' : first}
                  </MenuItem>
                })}
              </MenuList>
            </MenuPopover>
          </Menu>
          <Checkbox label={t('commit.amend')} checked={amend} onChange={(_, d) => void onAmend(d.checked === true)} />
          <Checkbox label={t('commit.resetAuthor')} checked={resetAuthor} disabled={!amend}
            onChange={(_, d) => setResetAuthor(d.checked === true)} />
          <Checkbox label={t('commit.signOff')} checked={signOff} onChange={(_, d) => setSignOff(d.checked === true)} />
          <CommitOptionsPopover value={extras} onChange={setExtras} />
          <Button appearance="primary" icon={<CheckmarkRegular />} disabled={!canCommit} onClick={() => void doCommit(false)}>
            {amend ? t('commit.amendCommit') : t('commit.commit')}
          </Button>
          <Tooltip content={amend ? t('commit.amendNoPush') : t('commit.commitAndPushTip')}
            relationship="description" withArrow>
            <Button icon={<ArrowUpRegular />} disabled={!canCommit || amend} onClick={() => void doCommit(true)}>
              {t('commit.commitAndPush')}
            </Button>
          </Tooltip>
        </div>
      </div>

      {menu.elements}
      {cleanOpen && <CleanDialog onClose={() => setCleanOpen(false)} />}
      {flaggedOpen && <FlaggedFilesDialog onClose={() => setFlaggedOpen(false)} />}
      {undo !== null && (
        <Dialog title={t('commit.undo.title')} onClose={() => setUndo(null)}
          actions={<>
            <Button appearance="secondary" onClick={() => setUndo(null)}>{t('common.cancel')}</Button>
            <Button appearance="primary" className="worktree-danger-btn" onClick={() => { dontAskUndo.commit(); void doUndo() }}>{t('commit.undo.button')}</Button>
          </>}>
          <div>
            <Text block>{t('commit.undo.question', { first: undo.first })}</Text>
            <Text block>{t('commit.undo.note')}</Text>
            {undo.warn && (
              <Text block weight="semibold" className="worktree-hint bad">
                {t('commit.undo.published', { upstream: undo.warn })}
              </Text>
            )}
            {dontAskUndo.checkbox && <div style={{ marginTop: 10 }}>{dontAskUndo.checkbox}</div>}
          </div>
        </Dialog>
      )}
      {history && <FileHistoryDialog path={history.path} isDir={history.isDir} rev="HEAD" onClose={() => setHistory(null)} />}
      {confirm && (
        <Dialog title={t('commit.discard.title')} onClose={() => setConfirm(null)}
          actions={<>
            <Button appearance="secondary" onClick={() => setConfirm(null)}>{t('common.cancel')}</Button>
            <Button appearance="primary" className="worktree-danger-btn" onClick={async () => {
              const c = confirm
              dontAskDiscard.commit()
              setConfirm(null)
              if (c.kind === 'files') await run(() => api.discard(c.paths))
              else if (c.kind === 'lines') await lineAction('reset')
              else await hunkAction(c.hunk, 'discard')
            }}>{t('commit.discard.button')}</Button>
          </>}>
          {confirm.kind === 'files' ? (
            <div>
              <Text block>{t('commit.discard.files', { n: confirm.paths.length })}</Text>
              {confirm.untracked > 0 && (
                <Text block weight="semibold" className="worktree-hint bad">{t('commit.discard.untracked', { n: confirm.untracked })}</Text>
              )}
            </div>
          ) : confirm.kind === 'lines' ? <Text block>{t('commit.discard.lines', { n: confirm.count })}</Text>
          : <Text block>{t('commit.discard.hunk')}</Text>}
          {dontAskDiscard.checkbox}
        </Dialog>
      )}
    </div>
  )
}
