import { useEffect, useState, type ReactNode } from 'react'
import { Button, Field, Spinner, Text, Textarea } from '@fluentui/react-components'
import {
  AddRegular, ArchiveRegular, ArrowCounterclockwiseRegular, ArrowMaximizeVerticalRegular, ArrowMinimizeVerticalRegular, SelectAllOnRegular, ArrowDownRegular, ArrowUndoRegular, ArrowUpRegular, CheckmarkRegular,
  CopyRegular, DeleteRegular, DocumentDismissRegular, EyeOffRegular, WrenchRegular, FolderOpenRegular, HistoryRegular,
  OpenRegular, PersonBoardRegular, SearchRegular, TextBulletListSquareEditRegular, WarningRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type DiffHunk, type FileChange, type FileDiff, type WorktreePathInfo } from '../../api'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { DiffView, DiffWrapToggle } from '../../components/DiffView'
import { useRepo } from '../../state/repo'
import { useAppInfo } from '../about/AboutDialog'
import { BlameView } from '../history/BlameView'
import { difftoolOptions } from '../history/diffSides'
import { ConfirmDialog, FindFileDialog } from '../history/FileTreeDialogs'
import { driveToUnix } from '../history/useFileTreeMenu'
import { openResolveConflicts } from '../conflicts/conflictsStore'
import { buildHunkPatch } from './hunkPatch'
import { canDestroy, canStashFiles } from './fileFilter'
import { StashFilesDialog } from '../stash/StashMenu'
import { FlaggedFilesDialog } from './FlaggedFilesDialog'

export type Area = 'unstaged' | 'staged' | 'conflicts'

type Dlg =
  | { kind: 'resetHead'; paths: string[]; removed: number }
  | { kind: 'delete'; paths: string[] }
  | { kind: 'hunks'; path: string; mode: 'stage' | 'reset' }
  | { kind: 'blame'; path: string }
  | { kind: 'ignore'; paths: string[]; exclude: boolean }
  | { kind: 'stashFiles'; paths: string[]; untracked: boolean }
  | { kind: 'find' }
  | { kind: 'flagged' }
  | null

interface Target {
  area: Area; files: FileChange[]; focus: FileChange | null
  /** Set when the menu was opened on a folder (tree view): files are those under it. */
  dir?: string
}

/**
 * The Commit tab's file list context menu, modelled on Git Extensions'
 * FormCommit (a subset of its items, same order and hotkeys). Returns a
 * function opening the menu for the selected files of an area, a keyboard
 * handler for the lists and the elements to render (menu and dialogs).
 */
export function useWorktreeMenu({ lists, stage, unstage, discard, history, reveal, selectAll, expandAll, collapseAll }: {
  lists: Record<Area, FileChange[]>
  stage: (paths: string[]) => void
  unstage: (paths: string[]) => void
  /** Discard unstaged changes (asks first). */
  discard: (paths: string[]) => void
  history: (path: string, isDir: boolean) => void
  /** Select and show a file (Find file). */
  reveal: (area: Area, path: string) => void
  /** Folder menu: select every file of the list, expand / collapse the folder's subtree. */
  selectAll: (area: Area) => void
  expandAll: (area: Area, dir: string) => void
  collapseAll: (area: Area, dir: string) => void
}) {
  const { root, run, notify } = useRepo()
  const info = useAppInfo()
  const windows = info?.platform.startsWith('windows') ?? false
  const [menu, setMenu] = useState<{ x: number; y: number; t: Target; wt: WorktreePathInfo | null } | null>(null)
  const [dlg, setDlg] = useState<Dlg>(null)

  const fail = (e: unknown) => notify(errorMessage(e), 'error')
  const copy = (what: string, text: string) =>
    navigator.clipboard?.writeText(text).then(() => notify(`${what} copied`), () => notify('Copy failed', 'error'))
  const fullNative = (p: string) => {
    const sep = windows ? '\\' : '/'
    return root.replace(/[\\/]+$/, '') + sep + (windows ? p.replace(/\//g, '\\') : p)
  }
  const paths = (t: Target) => t.files.map(f => f.path)
  const single = (t: Target) => t.files.length === 1 ? t.files[0] : null

  /** A staged rename/copy also needs its source path reset. */
  const withOldPaths = (t: Target) => {
    const out = new Set(paths(t))
    for (const f of t.files) if (f.oldPath && (f.state === 'renamed' || f.state === 'copied')) out.add(f.oldPath)
    return [...out]
  }

  // ---- actions (shared by the menu and the hotkeys) ----
  const act = {
    resetHead: (t: Target) => {
      if (!canDestroy(t.files)) return
      const removed = t.files.filter(f => f.state === 'untracked' || f.state === 'ignored' || f.state === 'added' || f.state === 'renamed' || f.state === 'copied').length
      setDlg({ kind: 'resetHead', paths: withOldPaths(t), removed })
    },
    open: (f: FileChange) => { api.openWorkingFile(f.path).catch(fail) },
    delete: (t: Target) => canDestroy(t.files) && setDlg({ kind: 'delete', paths: paths(t) }),
    history: (f: FileChange) => history(f.path, false),
    blame: (f: FileChange) => setDlg({ kind: 'blame', path: f.path }),
    find: () => setDlg({ kind: 'find' }),
    difftool: (t: Target, f: FileChange) => {
      const o = difftoolOptions({ kind: 'worktree', staged: t.area === 'staged' }, f, '')
      if (o) api.runDifftool(o).catch(fail)
    },
  }
  const difftoolable = (t: Target, f: FileChange | null) =>
    t.area !== 'conflicts' && !!f && f.state !== 'untracked' && f.state !== 'ignored' && f.state !== 'conflicted'

  const blameable = (f: FileChange | null, wt: WorktreePathInfo | null) =>
    !!f && !!wt?.exists && f.state !== 'untracked' && f.state !== 'ignored' && f.state !== 'added' && f.state !== 'conflicted'
  const hunkable = (f: FileChange | null) => !!f && f.state !== 'untracked' && f.state !== 'ignored' && f.state !== 'conflicted'

  /** Index flags apply to tracked files only. */
  const taggable = (t: Target) => t.files.length > 0 && !t.files.some(f => f.state === 'untracked' || f.state === 'ignored')
  const flag = (t: Target, kind: 'assume' | 'skip') => {
    const ps = paths(t)
    void run(() => (kind === 'assume' ? api.setAssumeUnchanged(ps, true) : api.setSkipWorktree(ps, true))
      .then(() => notify(`Marked ${ps.length} file(s) ${kind === 'assume' ? 'assume-unchanged' : 'skip-worktree'}`)))
  }

  const items = (t: Target, wt: WorktreePathInfo | null): MenuItem[] => {
    const dir = t.dir
    const one = dir === undefined ? single(t) : null
    const f = t.focus ?? one
    /** Path the single-item actions (open, show, copy, history) act on. */
    const where = dir ?? f?.path
    const exists = !!wt?.exists
    const n = t.files.length
    const ps = paths(t)
    const shown = dir !== undefined ? [dir] : ps
    const show = (cond: boolean, m: MenuItem | MenuItem[]): MenuItem[] => cond ? (Array.isArray(m) ? m : [m]) : []
    const lines = (fn: (p: string) => string) => shown.map(fn).join('\n')

    const copyPaths: MenuItem = {
      label: 'Copy path(s)', icon: <CopyRegular />, onClick: () => {},
      children: [
        { label: 'Copy relative path(s) - POSIX', onClick: () => copy('Relative path', lines(p => p)) },
        ...show(windows, { label: 'Copy relative path(s) - native', onClick: () => copy('Relative path', lines(p => p.replace(/\//g, '\\'))) }),
        { label: 'Copy full path(s) - native', bold: true, shortcut: 'Ctrl+C', onClick: () => copy('Full path', lines(fullNative)) },
        ...show(windows, [
          { label: 'Copy full path(s) - WSL', onClick: () => copy('WSL path', lines(p => driveToUnix(fullNative(p), '/mnt/'))) },
          { label: 'Copy full path(s) - Cygwin', onClick: () => copy('Cygwin path', lines(p => driveToUnix(fullNative(p), '/cygdrive/'))) },
        ]),
      ],
    }

    const stashFiles: MenuItem[] = [
      { label: 'Stash selected files…', icon: <ArchiveRegular />, disabled: !canStashFiles(t.files),
        onClick: () => setDlg({ kind: 'stashFiles', paths: withOldPaths(t), untracked: t.files.some(x => x.state === 'untracked') }) },
    ]
    const head: MenuItem[] = t.area === 'unstaged' ? [
      { label: 'Stage selected', icon: <ArrowDownRegular />, shortcut: 'S', onClick: () => stage(ps) },
      {
        label: 'Reset file(s) to', icon: <ArrowUndoRegular />, onClick: () => {},
        children: [
          { label: 'Index (discard unstaged changes)', shortcut: 'R', danger: true, disabled: !canDestroy(t.files), onClick: () => discard(ps) },
          { label: 'HEAD (discard all changes)', danger: true, disabled: !canDestroy(t.files), onClick: () => act.resetHead(t) },
        ],
      },
      ...stashFiles,
      { label: 'Reset chunk of file…', icon: <ArrowCounterclockwiseRegular />, disabled: !hunkable(one), onClick: () => one && setDlg({ kind: 'hunks', path: one.path, mode: 'reset' }) },
      { label: 'Interactive add…', icon: <AddRegular />, disabled: !hunkable(one), onClick: () => one && setDlg({ kind: 'hunks', path: one.path, mode: 'stage' }) },
    ] : t.area === 'staged' ? [
      { label: 'Unstage selected', icon: <ArrowUpRegular />, shortcut: 'U', onClick: () => unstage(ps) },
      {
        label: 'Reset file(s) to', icon: <ArrowUndoRegular />, onClick: () => {},
        children: [{ label: 'HEAD (discard all changes)', danger: true, disabled: !canDestroy(t.files), onClick: () => act.resetHead(t) }],
      },
      ...stashFiles,
    ] : [
      { label: 'Resolve merge conflicts…', icon: <WarningRegular />, bold: true, onClick: openResolveConflicts },
      { label: 'Mark resolved', icon: <CheckmarkRegular />, onClick: () => stage(ps) },
    ]

    // A folder is ignored as a whole ("/dir/"), files one by one.
    const ignorePaths = dir !== undefined ? [dir + '/'] : ps
    const folder: MenuItem[] = dir === undefined ? [] : [
      { label: 'Select all', icon: <SelectAllOnRegular />, onClick: () => selectAll(t.area) },
      { label: 'Collapse all', icon: <ArrowMinimizeVerticalRegular />, onClick: () => collapseAll(t.area, dir) },
      { label: 'Expand all', icon: <ArrowMaximizeVerticalRegular />, onClick: () => expandAll(t.area, dir) },
      SEP,
    ]

    return [
      ...folder,
      ...head,
      SEP,
      ...show(dir === undefined && t.area !== 'conflicts', { label: 'Open with difftool', icon: <OpenRegular />, shortcut: 'D', disabled: n !== 1 || !difftoolable(t, f), onClick: () => f && act.difftool(t, f) }),
      { label: 'Open working directory file', icon: <OpenRegular />, shortcut: 'Shift+F4', disabled: !where || !exists, onClick: () => where && api.openWorkingFile(where).catch(fail) },
      ...show(t.area !== 'conflicts', { label: 'Delete file', icon: <DeleteRegular />, shortcut: 'Del', danger: true, disabled: !canDestroy(t.files) || (n > 1 ? false : !exists), onClick: () => act.delete(t) }),
      SEP,
      copyPaths,
      { label: 'Show in folder', icon: <FolderOpenRegular />, disabled: !where || !exists, onClick: () => where && api.showInFolder(where).catch(fail) },
      SEP,
      { label: 'File history', icon: <HistoryRegular />, shortcut: 'H', disabled: !where, onClick: () => where && history(where, dir !== undefined) },
      { label: 'Blame', icon: <PersonBoardRegular />, shortcut: 'B', disabled: !blameable(f, wt), onClick: () => f && act.blame(f) },
      { label: 'Find file…', icon: <SearchRegular />, shortcut: 'Ctrl+F', onClick: act.find },
      ...show(t.area !== 'conflicts', [
        SEP,
        {
          label: 'Advanced', icon: <WrenchRegular />, onClick: () => {},
          children: [
            { label: 'Assume unchanged', disabled: !taggable(t), onClick: () => flag(t, 'assume') },
            { label: 'Skip worktree', disabled: !taggable(t), onClick: () => flag(t, 'skip') },
          ],
        },
        SEP,
        { label: 'Assumed-unchanged / skip-worktree files…', icon: <EyeOffRegular />, onClick: () => setDlg({ kind: 'flagged' }) },
      ]),
      ...show(t.area === 'unstaged', [
        SEP,
        { label: 'Add file to .gitignore', icon: <DocumentDismissRegular />, onClick: () => setDlg({ kind: 'ignore', paths: ignorePaths, exclude: false }) },
        { label: 'Add file to .git/info/exclude', icon: <EyeOffRegular />, onClick: () => setDlg({ kind: 'ignore', paths: ignorePaths, exclude: true }) },
      ]),
    ]
  }

  const stat = (f: FileChange | null) => f ? api.worktreePathInfo(f.path).catch(() => null) : Promise.resolve(null)

  const openMenu = (x: number, y: number, t: Target) => {
    if (t.files.length === 0) return
    const where = t.dir ?? (t.focus ?? single(t))?.path
    void (where ? api.worktreePathInfo(where).catch(() => null) : Promise.resolve(null)).then(wt => setMenu({ x, y, t, wt }))
  }

  /** Hotkeys of the items above not already handled by the list. Returns true when handled. */
  const onKey = (e: React.KeyboardEvent, t: Target): boolean => {
    const ctrl = e.ctrlKey || e.metaKey
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key
    if (ctrl && !e.shiftKey && !e.altKey && k === 'f') { act.find(); return true }
    if (t.files.length === 0) return false
    const plain = !ctrl && !e.shiftKey && !e.altKey
    const f = t.focus ?? single(t)
    if (k === 'c' && ctrl && !e.shiftKey && !e.altKey) { void copy('Full path', paths(t).map(fullNative).join('\n')); return true }
    if (k === 'Delete' && plain && t.area !== 'conflicts') { act.delete(t); return true }
    if (k === 'd' && plain && f && t.files.length === 1 && difftoolable(t, f)) { act.difftool(t, f); return true }
    if (k === 'b' && plain && f) {
      void stat(f).then(wt => blameable(f, wt) ? act.blame(f) : notify(`No blame for ${f.path}`, 'error'))
      return true
    }
    return false
  }

  const close = () => setDlg(null)
  let dialog: ReactNode = null
  switch (dlg?.kind) {
    case 'resetHead': {
      const d = dlg
      dialog = <ConfirmDialog confirmKey="discardChanges" title="Reset to HEAD" danger okLabel="Reset"
        text={`Reset ${d.paths.length === 1 ? d.paths[0] : `${d.paths.length} files`} to HEAD?\n\nAll staged and unstaged changes will be lost.${d.removed ? `\n${d.removed} file(s) not in HEAD will be deleted from disk.` : ''}`}
        onOk={() => void run(() => api.resetToHead(d.paths))} onClose={close} />
      break
    }
    case 'delete': {
      const d = dlg
      dialog = <ConfirmDialog confirmKey="discardChanges" title="Delete file" danger okLabel="Delete"
        text={`Delete ${d.paths.length === 1 ? d.paths[0] : `${d.paths.length} files`} from the working directory?\n\nThis cannot be undone.`}
        onOk={() => void run(() => api.deleteFiles(d.paths))} onClose={close} />
      break
    }
    case 'hunks': dialog = <HunkDialog path={dlg.path} mode={dlg.mode} onClose={close} />; break
    case 'blame':
      dialog = (
        <Dialog xwide title={`Blame — ${dlg.path}`} onClose={close}
          actions={<Button appearance="primary" onClick={close}>Close</Button>}>
          <div className="wt-dlg-pane"><BlameView rev="" path={dlg.path} /></div>
        </Dialog>
      )
      break
    case 'stashFiles': dialog = <StashFilesDialog paths={dlg.paths} includeUntracked={dlg.untracked} onClose={close} />; break
    case 'flagged': dialog = <FlaggedFilesDialog onClose={close} />; break
    case 'ignore': dialog = <IgnoreDialog paths={dlg.paths} exclude={dlg.exclude} onClose={close} />; break
    case 'find': {
      const all = [...new Set([...lists.unstaged, ...lists.staged, ...lists.conflicts].map(f => f.path))]
      const areaOf = (p: string): Area =>
        lists.conflicts.some(f => f.path === p) ? 'conflicts' : lists.unstaged.some(f => f.path === p) ? 'unstaged' : 'staged'
      dialog = <FindFileDialog paths={all} onPick={p => reveal(areaOf(p), p)} onClose={close} />
      break
    }
  }

  const elements = <>
    {menu && <ContextMenu x={menu.x} y={menu.y} items={items(menu.t, menu.wt)} onClose={() => setMenu(null)} />}
    {dialog}
  </>

  return { openMenu, onKey, elements }
}

/**
 * "Interactive add…" (stage chosen chunks) and "Reset chunk of file…"
 * (discard chosen chunks from the working tree) for one file's unstaged diff.
 */
function HunkDialog({ path, mode, onClose }: { path: string; mode: 'stage' | 'reset'; onClose: () => void }) {
  const { run, revision } = useRepo()
  const [diff, setDiff] = useState<FileDiff | null>(null)
  const [err, setErr] = useState('')
  const [armed, setArmed] = useState(-1)

  useEffect(() => {
    let live = true
    api.getWorkingDiff(path, false)
      .then(d => { if (live) { setDiff(d); setErr(''); setArmed(-1) } })
      .catch(e => { if (live) setErr(errorMessage(e)) })
    return () => { live = false }
  }, [path, revision])

  const apply = (hunk: DiffHunk) => {
    if (!diff) return
    const patch = buildHunkPatch(diff, hunk)
    void run(() => mode === 'stage' ? api.applyPatch(patch, true, false) : api.applyPatch(patch, false, true))
  }

  const actions = diff && !diff.binary && diff.state !== 'untracked'
    ? (hunk: DiffHunk, i: number) => (
      <span className="worktree-hunk-actions">
        {mode === 'stage'
          ? <Button size="small" icon={<AddRegular />} onClick={() => apply(hunk)}>Stage chunk</Button>
          : armed === i
            ? <Button size="small" appearance="primary" className="worktree-danger-btn" icon={<ArrowUndoRegular />} onClick={() => apply(hunk)}>Click again to reset</Button>
            : <Button size="small" icon={<ArrowUndoRegular />} className="worktree-danger-text" onClick={() => setArmed(i)}>Reset chunk</Button>}
      </span>
    ) : undefined

  const empty = diff && diff.hunks.length === 0
  return (
    <Dialog xwide title={`${mode === 'stage' ? 'Interactive add' : 'Reset chunk of file'} — ${path}`} onClose={onClose} actions={<>
      <DiffWrapToggle /><span className="spacer" />
      <Button appearance="primary" onClick={onClose}>Close</Button></>}>
      <div className="wt-dlg-pane">
        {err ? <Text className="pre-wrap">{err}</Text>
          : !diff ? <Spinner size="tiny" label="Loading…" />
          : empty ? <div className="diff-empty">No unstaged changes left in this file</div>
          : <DiffView diff={diff} renderHunkActions={actions} />}
      </div>
    </Dialog>
  )
}

/** "Add file to .gitignore" / "Add file to .git/info/exclude": editable patterns, appended on OK. */
function IgnoreDialog({ paths, exclude, onClose }: { paths: string[]; exclude: boolean; onClose: () => void }) {
  const { run, notify } = useRepo()
  // Leading '/' anchors a pattern at the top; escape characters special to gitignore.
  const [text, setText] = useState(() => paths.map(p => '/' + p.replace(/([\\*?[\]!#])/g, '\\$1').replace(/ +$/, m => m.replace(/ /g, '\\ '))).join('\n'))
  const file = exclude ? '.git/info/exclude' : '.gitignore'
  const ok = () => {
    const patterns = text.split('\n').map(s => s.trim()).filter(Boolean)
    onClose()
    void run(() => api.addIgnorePatterns(patterns, exclude).then(() => notify(`Added ${patterns.length} pattern(s) to ${file}`)))
  }
  return (
    <Dialog wide title={`Add to ${file}`} onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" icon={<TextBulletListSquareEditRegular />} disabled={!text.trim()} onClick={ok}>Add</Button></>}>
      <Field label={`Patterns to append to ${file} (one per line)`}>
        <Textarea value={text} onChange={(_, d) => setText(d.value)} resize="vertical" rows={Math.min(12, Math.max(4, paths.length + 1))}
                  textarea={{ className: 'mono' }} />
      </Field>
    </Dialog>
  )
}
