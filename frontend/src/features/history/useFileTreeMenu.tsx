import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import {
  ArchiveRegular, ArrowCounterclockwiseRegular, ArrowMinimizeVerticalRegular, ArrowMaximizeVerticalRegular,
  CopyRegular, FilterRegular, GlobeRegular, FolderOpenRegular, HistoryRegular, OpenRegular, PersonBoardRegular, SaveRegular, SearchRegular, BoxRegular,
} from '@fluentui/react-icons'
import { api, type WorktreePathInfo } from '../../api'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { useRepo } from '../../state/repo'
import { useAppInfo } from '../about/AboutDialog'
import { ArchiveDialog, ConfirmDialog, FindFileDialog } from './FileTreeDialogs'
import { FileHistoryDialog } from './FileHistoryDialog'
import { openInBrowser } from '../hosting/OpenInBrowser'
import { useHostedRemotes } from '../hosting/useHostedRemotes'

/** A file-tree item the menu acts on. */
export interface TreeItem { kind: 'dir' | 'file'; path: string; submodule?: boolean }

type Dlg =
  | { kind: 'reset'; item: TreeItem }
  | { kind: 'archive'; path: string }
  | { kind: 'find' }
  | { kind: 'history'; item: TreeItem }
  | null

/** C:\a\b → /mnt/c/a/b (WSL) or /cygdrive/c/a/b (Cygwin). */
export function driveToUnix(full: string, prefix: string): string {
  const m = /^([A-Za-z]):[\\/]?(.*)$/.exec(full)
  if (!m) return full.replace(/\\/g, '/')
  return `${prefix}${m[1].toLowerCase()}/${m[2].replace(/\\/g, '/')}`
}

/**
 * The File tree context menu, modelled on Git Extensions'
 * RevisionFileTreeControl (a subset of its items, same order, visibility rules
 * and hotkeys). Returns a function opening the menu for an item, a keyboard
 * handler for the tree and the elements to render (menu and dialogs).
 */
export function useFileTreeMenu({ rev, paths, blame, setBlame, onSelectCommit, onFilterPath, onFindFile, onExpandSubtree, onCollapseAll }: {
  rev: string
  /** Every file path of the tree (for Find file). */
  paths: string[]
  /** Blame view on in the tree's content pane. */
  blame: boolean
  setBlame: (on: boolean) => void
  onSelectCommit?: (hash: string) => void
  onFilterPath?: (pathspec: string) => void
  onFindFile: (path: string) => void
  onExpandSubtree: (dir: string) => void
  onCollapseAll: () => void
}) {
  const { t } = useTranslation()
  const { root, run, notify, openRepo } = useRepo()
  const info = useAppInfo()
  const hosted = useHostedRemotes().current
  const windows = info?.platform.startsWith('windows') ?? false
  const [menu, setMenu] = useState<{ x: number; y: number; item: TreeItem | null; wt: WorktreePathInfo | null } | null>(null)
  const [dlg, setDlg] = useState<Dlg>(null)

  const stat = (item: TreeItem | null): Promise<WorktreePathInfo | null> =>
    item ? api.worktreePathInfo(item.path).catch(() => null) : Promise.resolve(null)

  const fail = (e: unknown) => notify(String(e), 'error')

  const copy = (what: string, text: string) =>
    navigator.clipboard?.writeText(text).then(() => notify(t('history.tree.copied', { what })), () => notify(t('history.copyFailed'), 'error'))

  const fullNative = (p: string) => {
    const sep = windows ? '\\' : '/'
    return root.replace(/[\\/]+$/, '') + sep + (windows ? p.replace(/\//g, '\\') : p)
  }

  // ---- actions (shared by the menu and the hotkeys) ----
  const act = {
    openSubmodule: (it: TreeItem) => { void openRepo(fullNative(it.path)) },
    reset: (it: TreeItem) => setDlg({ kind: 'reset', item: it }),
    openTemp: (it: TreeItem) => { api.openRevisionFile(rev, it.path).catch(fail) },
    saveAs: (it: TreeItem) => { api.saveRevisionFileAs(rev, it.path).then(f => f && notify(t('history.tree.savedTo', { path: f }))).catch(fail) },
    copyFullNative: (it: TreeItem) => copy(t('history.tree.fullPath'), fullNative(it.path)),
    openInBrowser: (it: TreeItem) => { if (hosted) void openInBrowser(hosted.remote, { kind: 'file', ref: rev, path: it.path, line: 0, base: '' }, notify) },
    showInFolder: (it: TreeItem) => { api.showInFolder(it.path).catch(fail) },
    filterInGrid: (it: TreeItem) => onFilterPath?.(it.kind === 'dir' ? it.path + '/' : it.path),
    history: (it: TreeItem) => setDlg({ kind: 'history', item: it }),
    blame: () => setBlame(!blame),
    archive: (it: TreeItem) => setDlg({ kind: 'archive', path: it.path }),
    find: () => setDlg({ kind: 'find' }),
  }

  const items = (item: TreeItem | null, wt: WorktreePathInfo | null): MenuItem[] => {
    const selected = !!item
    const isFile = item?.kind === 'file' && !item.submodule
    const isFolder = item?.kind === 'dir'
    const exists = !!wt?.exists
    const openSub = !!item?.submodule && exists
    const it = item!
    const show = (cond: boolean, m: MenuItem | MenuItem[]): MenuItem[] => cond ? (Array.isArray(m) ? m : [m]) : []

    const copyPaths: MenuItem = {
      label: t('history.tree.copyPaths'), icon: <CopyRegular />, onClick: () => {},
      children: [
        { label: t('history.tree.copyRelativePosix'), onClick: () => copy(t('history.tree.relativePath'), it.path) },
        ...show(windows, { label: t('history.tree.copyRelativeNative'), onClick: () => copy(t('history.tree.relativePath'), it.path.replace(/\//g, '\\')) }),
        { label: t('history.tree.copyFullNative'), bold: true, shortcut: 'Ctrl+C', onClick: () => copy(t('history.tree.fullPath'), fullNative(it.path)) },
        ...show(windows, [
          { label: t('history.tree.copyFullWsl'), onClick: () => copy(t('history.tree.wslPath'), driveToUnix(fullNative(it.path), '/mnt/')) },
          { label: t('history.tree.copyFullCygwin'), onClick: () => copy(t('history.tree.cygwinPath'), driveToUnix(fullNative(it.path), '/cygdrive/')) },
        ]),
      ],
    }

    return [
      ...show(openSub, { label: t('history.tree.openSubmodule'), icon: <BoxRegular />, bold: true, onClick: () => act.openSubmodule(it) }),
      ...show(selected, { label: t('history.tree.resetToRevision'), icon: <ArrowCounterclockwiseRegular />, danger: true, onClick: () => act.reset(it) }),
      SEP,
      ...show(isFile, [
        { label: t('history.tree.openTemp'), icon: <OpenRegular />, shortcut: 'Ctrl+F3', onClick: () => act.openTemp(it) },
        { label: t('history.tree.saveAs'), icon: <SaveRegular />, onClick: () => act.saveAs(it) },
        ...show(!!hosted, { label: t('history.tree.openInBrowser'), icon: <GlobeRegular />, onClick: () => act.openInBrowser(it) }),
        SEP,
      ]),
      ...show(selected, [
        copyPaths,
        { label: t('history.tree.showInFolder'), icon: <FolderOpenRegular />, disabled: !exists, onClick: () => act.showInFolder(it) },
        SEP,
      ]),
      { label: t('history.tree.filterInGrid'), icon: <FilterRegular />, shortcut: 'F', disabled: !selected || !onFilterPath, onClick: () => act.filterInGrid(it) },
      { label: t('history.tree.viewHistory'), icon: <HistoryRegular />, shortcut: 'H', bold: !openSub, disabled: !selected, onClick: () => act.history(it) },
      ...show(isFile, { label: t('history.tree.blame'), icon: <PersonBoardRegular />, shortcut: 'B', checked: blame, onClick: act.blame }),
      { label: t('history.tree.archive'), icon: <ArchiveRegular />, disabled: !selected, onClick: () => act.archive(it) },
      SEP,
      { label: t('history.tree.findFile'), icon: <SearchRegular />, shortcut: 'Ctrl+F', disabled: paths.length === 0, onClick: act.find },
      ...show(isFolder, [
        { label: t('history.tree.expand'), icon: <ArrowMaximizeVerticalRegular />, onClick: () => onExpandSubtree(it.path) },
        { label: t('history.tree.collapseAll'), icon: <ArrowMinimizeVerticalRegular />, onClick: onCollapseAll },
      ]),
    ]
  }

  const openMenu = (x: number, y: number, item: TreeItem | null) => {
    stat(item).then(wt => setMenu({ x, y, item, wt }))
  }

  /** Activation (double-click / Enter): file history for files, open for submodules. */
  const activate = (item: TreeItem) => {
    if (item.kind === 'file' && item.submodule) {
      stat(item).then(wt => wt?.exists ? act.openSubmodule(item) : notify(t('history.tree.submoduleNotCheckedOut', { path: item.path }), 'error'))
    } else if (item.kind === 'file') act.history(item)
  }

  /** Git Extensions' default File tree hotkeys (for the items kept). Returns true when handled. */
  const onKey = (e: React.KeyboardEvent, item: TreeItem | null): boolean => {
    const ctrl = e.ctrlKey || e.metaKey
    const k = e.key.length === 1 ? e.key.toLowerCase() : e.key
    if (ctrl && !e.shiftKey && !e.altKey && k === 'f') { act.find(); return true }
    if (!item) return false
    const isFile = item.kind === 'file' && !item.submodule
    const plain = !ctrl && !e.shiftKey && !e.altKey
    if (k === 'F3' && ctrl && !e.shiftKey && isFile) act.openTemp(item)
    else if (k === 'c' && ctrl && !e.shiftKey) act.copyFullNative(item)
    else if (k === 'f' && plain && onFilterPath) act.filterInGrid(item)
    else if (k === 'h' && plain) act.history(item)
    else if (k === 'b' && plain && isFile) act.blame()
    else if (k === 'Enter' && plain && item.kind === 'file') activate(item)
    else return false
    return true
  }

  const close = () => setDlg(null)
  let dialog: ReactNode = null
  switch (dlg?.kind) {
    case 'reset':
      dialog = <ConfirmDialog confirmKey="discardChanges" title={t('history.tree.resetTitle')} danger okLabel={t('history.tree.resetTitle')}
        text={t(dlg.item.kind === 'dir' ? 'history.tree.resetTextDir' : 'history.tree.resetTextFile', { rev: rev.slice(0, 7), path: dlg.item.path })}
        onOk={() => run(() => api.resetPathToRevision(rev, dlg.item.path).then(() => notify(t('history.tree.resetDone', { path: dlg.item.path, rev: rev.slice(0, 7) }))))} onClose={close} />
      break
    case 'archive': dialog = <ArchiveDialog rev={rev} path={dlg.path} onClose={close} />; break
    case 'find': dialog = <FindFileDialog paths={paths} onPick={onFindFile} onClose={close} />; break
    case 'history':
      dialog = <FileHistoryDialog path={dlg.item.path} isDir={dlg.item.kind === 'dir'} rev={rev} onSelectCommit={onSelectCommit} onClose={close} />
      break
  }

  const elements = <>
    {menu && <ContextMenu x={menu.x} y={menu.y} items={items(menu.item, menu.wt)} onClose={() => setMenu(null)} />}
    {dialog}
  </>

  return { openMenu, onKey, activate, elements, find: act.find }
}
