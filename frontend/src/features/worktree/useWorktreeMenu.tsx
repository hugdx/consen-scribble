import { useEffect, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Spinner, Text, Textarea } from '@fluentui/react-components'
import {
  AddRegular, ArchiveRegular, ArrowCounterclockwiseRegular, ArrowMaximizeVerticalRegular, ArrowMinimizeVerticalRegular, SelectAllOnRegular, ArrowDownRegular, ArrowUndoRegular, ArrowUpRegular, ArrowSwapRegular, CheckmarkRegular,
  CopyRegular, DeleteRegular, DocumentDismissRegular, EyeOffRegular, WrenchRegular, FolderOpenRegular, HistoryRegular,
  OpenRegular, PersonBoardRegular, SearchRegular, TextBulletListSquareEditRegular, WarningRegular, LightbulbRegular,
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
  | { kind: 'moveFile'; path: string }
  | { kind: 'stopTracking'; paths: string[] }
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
  const { t: tr } = useTranslation() // not `t`: the menu helpers below name their Target `t`
  const { root, run, notify } = useRepo()
  const info = useAppInfo()
  const windows = info?.platform.startsWith('windows') ?? false
  const [menu, setMenu] = useState<{ x: number; y: number; t: Target; wt: WorktreePathInfo | null } | null>(null)
  const [dlg, setDlg] = useState<Dlg>(null)

  const fail = (e: unknown) => notify(errorMessage(e), 'error')
  const copy = (what: string, text: string) =>
    navigator.clipboard?.writeText(text).then(() => notify(tr('commit.menu.copied', { what })), () => notify(tr('commit.menu.copyFailed'), 'error'))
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
    moveFile: (f: FileChange) => setDlg({ kind: 'moveFile', path: f.path }),
    stopTracking: (t: Target) => setDlg({ kind: 'stopTracking', paths: paths(t) }),
    difftool: (t: Target, f: FileChange) => {
      const o = difftoolOptions({ kind: 'worktree', staged: t.area === 'staged' }, f, '')
      if (o) api.runDifftool(o).catch(fail)
    },
    copyAiPrompt: (t: Target) => {
      const staged = t.area === 'staged'
      const diffs = paths(t).map(async p => {
        const d = await api.getWorkingDiff(p, staged)
        return d.binary ? `--- ${p} (binary)` : d.raw
      })
      void Promise.all(diffs).then(results => {
        const prompt = results.join('\n\n') + '\n\n---\n\nPlease review these changes and suggest improvements.'
        navigator.clipboard?.writeText(prompt)
          .then(() => notify(tr('commit.menu.aiPromptCopied')))
          .catch(() => notify(tr('commit.menu.copyFailed'), 'error'))
      })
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
      .then(() => notify(tr(kind === 'assume' ? 'commit.markedAssume' : 'commit.markedSkip', { n: ps.length }))))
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
      label: tr('commit.menu.copyPaths'), icon: <CopyRegular />, onClick: () => {},
      children: [
        { label: tr('commit.menu.copyRelativePosix'), onClick: () => copy(tr('commit.menu.relativePath'), lines(p => p)) },
        ...show(windows, { label: tr('commit.menu.copyRelativeNative'), onClick: () => copy(tr('commit.menu.relativePath'), lines(p => p.replace(/\//g, '\\'))) }),
        { label: tr('commit.menu.copyFullNative'), bold: true, shortcut: 'Ctrl+C', onClick: () => copy(tr('commit.menu.fullPath'), lines(fullNative)) },
        ...show(windows, [
          { label: tr('commit.menu.copyFullWsl'), onClick: () => copy(tr('commit.menu.wslPath'), lines(p => driveToUnix(fullNative(p), '/mnt/'))) },
          { label: tr('commit.menu.copyFullCygwin'), onClick: () => copy(tr('commit.menu.cygwinPath'), lines(p => driveToUnix(fullNative(p), '/cygdrive/'))) },
        ]),
      ],
    }

    const stashFiles: MenuItem[] = [
      { label: tr('commit.menu.stashSelected'), icon: <ArchiveRegular />, disabled: !canStashFiles(t.files),
        onClick: () => setDlg({ kind: 'stashFiles', paths: withOldPaths(t), untracked: t.files.some(x => x.state === 'untracked') }) },
    ]
    const head: MenuItem[] = t.area === 'unstaged' ? [
      { label: tr('commit.action.stageSelected'), icon: <ArrowDownRegular />, shortcut: 'S', onClick: () => stage(ps) },
      {
        label: tr('commit.menu.resetTo'), icon: <ArrowUndoRegular />, onClick: () => {},
        children: [
          { label: tr('commit.menu.resetIndex'), shortcut: 'R', danger: true, disabled: !canDestroy(t.files), onClick: () => discard(ps) },
          { label: tr('commit.menu.resetHead'), danger: true, disabled: !canDestroy(t.files), onClick: () => act.resetHead(t) },
        ],
      },
      ...stashFiles,
      { label: tr('commit.menu.resetChunk'), icon: <ArrowCounterclockwiseRegular />, disabled: !hunkable(one), onClick: () => one && setDlg({ kind: 'hunks', path: one.path, mode: 'reset' }) },
      { label: tr('commit.menu.interactiveAdd'), icon: <AddRegular />, disabled: !hunkable(one), onClick: () => one && setDlg({ kind: 'hunks', path: one.path, mode: 'stage' }) },
    ] : t.area === 'staged' ? [
      { label: tr('commit.action.unstageSelected'), icon: <ArrowUpRegular />, shortcut: 'U', onClick: () => unstage(ps) },
      {
        label: tr('commit.menu.resetTo'), icon: <ArrowUndoRegular />, onClick: () => {},
        children: [{ label: tr('commit.menu.resetHead'), danger: true, disabled: !canDestroy(t.files), onClick: () => act.resetHead(t) }],
      },
      ...stashFiles,
    ] : [
      { label: tr('commit.action.resolveConflicts'), icon: <WarningRegular />, bold: true, onClick: openResolveConflicts },
      { label: tr('commit.action.markResolved'), icon: <CheckmarkRegular />, onClick: () => stage(ps) },
    ]

    // A folder is ignored as a whole ("/dir/"), files one by one.
    const ignorePaths = dir !== undefined ? [dir + '/'] : ps
    const folder: MenuItem[] = dir === undefined ? [] : [
      { label: tr('commit.menu.selectAll'), icon: <SelectAllOnRegular />, onClick: () => selectAll(t.area) },
      { label: tr('commit.menu.collapseAll'), icon: <ArrowMinimizeVerticalRegular />, onClick: () => collapseAll(t.area, dir) },
      { label: tr('commit.menu.expandAll'), icon: <ArrowMaximizeVerticalRegular />, onClick: () => expandAll(t.area, dir) },
      SEP,
    ]

    return [
      ...folder,
      ...head,
      SEP,
      ...show(dir === undefined && t.area !== 'conflicts', { label: tr('commit.menu.openDifftool'), icon: <OpenRegular />, shortcut: 'D', disabled: n !== 1 || !difftoolable(t, f), onClick: () => f && act.difftool(t, f) }),
      { label: tr('commit.menu.openWorkingFile'), icon: <OpenRegular />, shortcut: 'Shift+F4', disabled: !where || !exists, onClick: () => where && api.openWorkingFile(where).catch(fail) },
      ...show(dir === undefined && !!one, { label: tr('commit.menu.moveRename'), icon: <ArrowSwapRegular />, shortcut: 'M', disabled: !exists, onClick: () => f && act.moveFile(f) }),
      ...show(t.area !== 'conflicts', { label: tr('commit.menu.deleteFile'), icon: <DeleteRegular />, shortcut: 'Del', danger: true, disabled: !canDestroy(t.files) || (n > 1 ? false : !exists), onClick: () => act.delete(t) }),
      SEP,
      copyPaths,
      ...show(t.area !== 'conflicts', { label: tr('commit.menu.copyAiPrompt'), icon: <LightbulbRegular />, shortcut: 'Ctrl+I', onClick: () => act.copyAiPrompt(t) }),
      { label: tr('commit.menu.showInFolder'), icon: <FolderOpenRegular />, disabled: !where || !exists, onClick: () => where && api.showInFolder(where).catch(fail) },
      SEP,
      { label: tr('commit.menu.fileHistory'), icon: <HistoryRegular />, shortcut: 'H', disabled: !where, onClick: () => where && history(where, dir !== undefined) },
      { label: tr('commit.menu.blame'), icon: <PersonBoardRegular />, shortcut: 'B', disabled: !blameable(f, wt), onClick: () => f && act.blame(f) },
      { label: tr('commit.menu.findFile'), icon: <SearchRegular />, shortcut: 'Ctrl+F', onClick: act.find },
      ...show(t.area !== 'conflicts', [
        SEP,
        {
          label: tr('commit.menu.advanced'), icon: <WrenchRegular />, onClick: () => {},
          children: [
            { label: tr('commit.menu.assumeUnchanged'), disabled: !taggable(t), onClick: () => flag(t, 'assume') },
            { label: tr('commit.menu.skipWorktree'), disabled: !taggable(t), onClick: () => flag(t, 'skip') },
            { label: tr('commit.menu.stopTracking'), disabled: !taggable(t), onClick: () => act.stopTracking(t) },
          ],
        },
        SEP,
        { label: tr('commit.action.flagged'), icon: <EyeOffRegular />, onClick: () => setDlg({ kind: 'flagged' }) },
      ]),
      ...show(t.area === 'unstaged', [
        SEP,
        { label: tr('commit.menu.addGitignore'), icon: <DocumentDismissRegular />, onClick: () => setDlg({ kind: 'ignore', paths: ignorePaths, exclude: false }) },
        { label: tr('commit.menu.addExclude'), icon: <EyeOffRegular />, onClick: () => setDlg({ kind: 'ignore', paths: ignorePaths, exclude: true }) },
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
    if (k === 'c' && ctrl && !e.shiftKey && !e.altKey) { void copy(tr('commit.menu.fullPath'), paths(t).map(fullNative).join('\n')); return true }
    if (k === 'Delete' && plain && t.area !== 'conflicts') { act.delete(t); return true }
    if (k === 'd' && plain && f && t.files.length === 1 && difftoolable(t, f)) { act.difftool(t, f); return true }
    if (k === 'b' && plain && f) {
      void stat(f).then(wt => blameable(f, wt) ? act.blame(f) : notify(tr('commit.noBlame', { path: f.path }), 'error'))
      return true
    }
    if (k === 'm' && plain && t.files.length === 1 && f) {
      void stat(f).then(wt => { if (wt?.exists) act.moveFile(f) })
      return true
    }
    if (k === 'i' && ctrl && !e.shiftKey && !e.altKey && t.area !== 'conflicts') { act.copyAiPrompt(t); return true }
    return false
  }

  const close = () => setDlg(null)
  let dialog: ReactNode = null
  switch (dlg?.kind) {
    case 'resetHead': {
      const d = dlg
      dialog = <ConfirmDialog confirmKey="discardChanges" title={tr('commit.resetHead.title')} danger okLabel={tr('commit.resetHead.ok')}
        text={tr('commit.resetHead.text', { what: d.paths.length === 1 ? d.paths[0] : tr('commit.nFiles', { n: d.paths.length }) })
          + (d.removed ? '\n' + tr('commit.resetHead.removed', { n: d.removed }) : '')}
        onOk={() => void run(() => api.resetToHead(d.paths))} onClose={close} />
      break
    }
    case 'delete': {
      const d = dlg
      dialog = <ConfirmDialog confirmKey="discardChanges" title={tr('commit.menu.deleteFile')} danger okLabel={tr('commit.delete')}
        text={tr('commit.deleteText', { what: d.paths.length === 1 ? d.paths[0] : tr('commit.nFiles', { n: d.paths.length }) })}
        onOk={() => void run(() => api.deleteFiles(d.paths))} onClose={close} />
      break
    }
    case 'hunks': dialog = <HunkDialog path={dlg.path} mode={dlg.mode} onClose={close} />; break
    case 'blame':
      dialog = (
        <Dialog xwide title={tr('commit.blameTitle', { path: dlg.path })} onClose={close}
          actions={<Button appearance="primary" onClick={close}>{tr('common.close')}</Button>}>
          <div className="wt-dlg-pane"><BlameView rev="" path={dlg.path} /></div>
        </Dialog>
      )
      break
    case 'stashFiles': dialog = <StashFilesDialog paths={dlg.paths} includeUntracked={dlg.untracked} onClose={close} />; break
    case 'flagged': dialog = <FlaggedFilesDialog onClose={close} />; break
    case 'ignore': dialog = <IgnoreDialog paths={dlg.paths} exclude={dlg.exclude} onClose={close} />; break
    case 'moveFile': dialog = <MoveFileDialog path={dlg.path} onClose={close} />; break
    case 'stopTracking': {
      const d = dlg
      const what = d.paths.length === 1 ? d.paths[0] : tr('commit.nFiles', { n: d.paths.length })
      dialog = <ConfirmDialog confirmKey="discardChanges" title={tr('commit.stopTracking.title')} okLabel={tr('commit.stopTracking.ok')}
        text={tr('commit.stopTracking.text', { what })}
        onOk={() => void run(() => api.stopTracking(d.paths).then(() => notify(tr('commit.stopTracking.done', { n: d.paths.length }))))} onClose={close} />
      break
    }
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
  const { t } = useTranslation()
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
          ? <Button size="small" icon={<AddRegular />} onClick={() => apply(hunk)}>{t('commit.hunks.stageChunk')}</Button>
          : armed === i
            ? <Button size="small" appearance="primary" className="worktree-danger-btn" icon={<ArrowUndoRegular />} onClick={() => apply(hunk)}>{t('commit.hunks.confirmReset')}</Button>
            : <Button size="small" icon={<ArrowUndoRegular />} className="worktree-danger-text" onClick={() => setArmed(i)}>{t('commit.hunks.resetChunk')}</Button>}
      </span>
    ) : undefined

  const empty = diff && diff.hunks.length === 0
  return (
    <Dialog xwide title={t(mode === 'stage' ? 'commit.hunks.titleStage' : 'commit.hunks.titleReset', { path })} onClose={onClose} actions={<>
      <DiffWrapToggle /><span className="spacer" />
      <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
      <div className="wt-dlg-pane">
        {err ? <Text className="pre-wrap">{err}</Text>
          : !diff ? <Spinner size="tiny" label={t('common.loading')} />
          : empty ? <div className="diff-empty">{t('commit.hunks.none')}</div>
          : <DiffView diff={diff} renderHunkActions={actions} />}
      </div>
    </Dialog>
  )
}

/** Move/Rename a file (git mv). */
function MoveFileDialog({ path, onClose }: { path: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [newPath, setNewPath] = useState(path)

  const ok = () => {
    if (newPath === path) return
    void run(() =>
      api.moveFile(path, newPath)
        .then(() => notify(t('commit.move.moved', { path, dest: newPath })))
        .catch(e => notify(t('commit.move.moveFailed') + ': ' + String(e)))
    )
    onClose()
  }

  return (
    <Dialog title={t('commit.move.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={newPath === path || !newPath.trim()} onClick={ok}>
        {t('commit.move.move')}
      </Button>
    </>}>
      <Field label={t('commit.move.oldPath')}><Text><span style={{ userSelect: 'all' }}>{path}</span></Text></Field>
      <Field label={t('commit.move.newPath')}><input className="w-full" value={newPath} onChange={e => setNewPath((e.target as HTMLInputElement).value)} /></Field>
    </Dialog>
  )
}

/** "Add file to .gitignore" / "Add file to .git/info/exclude": editable patterns, appended on OK. */
function IgnoreDialog({ paths, exclude, onClose }: { paths: string[]; exclude: boolean; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  // Leading '/' anchors a pattern at the top; escape characters special to gitignore.
  const [text, setText] = useState(() => paths.map(p => '/' + p.replace(/([\\*?[\]!#])/g, '\\$1').replace(/ +$/, m => m.replace(/ /g, '\\ '))).join('\n'))
  const file = exclude ? '.git/info/exclude' : '.gitignore'
  const ok = () => {
    const patterns = text.split('\n').map(s => s.trim()).filter(Boolean)
    onClose()
    void run(() => api.addIgnorePatterns(patterns, exclude).then(() => notify(t('commit.ignore.added', { n: patterns.length, file }))))
  }
  return (
    <Dialog wide title={t('commit.ignore.title', { file })} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" icon={<TextBulletListSquareEditRegular />} disabled={!text.trim()} onClick={ok}>{t('commit.ignore.add')}</Button></>}>
      <Field label={t('commit.ignore.patterns', { file })}>
        <Textarea value={text} onChange={(_, d) => setText(d.value)} resize="vertical" rows={Math.min(12, Math.max(4, paths.length + 1))}
                  textarea={{ className: 'mono' }} />
      </Field>
    </Dialog>
  )
}
