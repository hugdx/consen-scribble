import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Dropdown, Input, Option, Spinner, ToggleButton } from '@fluentui/react-components'
import {
  ChevronDownRegular, ChevronRightRegular, DocumentRegular, FilterRegular, FolderFilled, FolderOpenFilled, BoxRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type FileContent, type GrepResult, type TreeEntry } from '../../api'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { BlameView } from './BlameView'
import { CodeView } from '../../components/code/CodeView'
import { useCommand } from '../../state/hotkeys'
import { useFileTreeMenu } from './useFileTreeMenu'

const ROW_H = 20
const INDENT = 16
const OVERSCAN = 10
const MAX_DIR_LISTING = 20000

interface DirNode { name: string; path: string; dirs: Map<string, DirNode>; files: TreeEntry[] }
type Row =
  | { kind: 'dir'; depth: number; label: string; path: string; open: boolean }
  | { kind: 'file'; depth: number; label: string; path: string; submodule: boolean }
type Sel = { kind: 'dir' | 'file'; path: string; submodule?: boolean } | null

const byName = (a: string, b: string) => {
  const x = a.toLowerCase(), y = b.toLowerCase()
  return x < y ? -1 : x > y ? 1 : a < b ? -1 : a > b ? 1 : 0
}
const baseName = (p: string) => p.slice(p.lastIndexOf('/') + 1)

function buildTree(entries: TreeEntry[]): DirNode {
  const root: DirNode = { name: '', path: '', dirs: new Map(), files: [] }
  for (const e of entries) {
    const parts = e.path.split('/')
    let d = root
    for (let i = 0; i < parts.length - 1; i++) {
      let next = d.dirs.get(parts[i])
      if (!next) {
        next = { name: parts[i], path: d.path ? `${d.path}/${parts[i]}` : parts[i], dirs: new Map(), files: [] }
        d.dirs.set(parts[i], next)
      }
      d = next
    }
    d.files.push(e)
  }
  return root
}

/** Visible rows; chains of directories with a single sub-directory and no files are shown as one row ("scripts/dev"). */
function flatten(root: DirNode, isOpen: (path: string) => boolean): Row[] {
  const rows: Row[] = []
  const walk = (d: DirNode, depth: number) => {
    for (const name of [...d.dirs.keys()].sort(byName)) {
      let sub = d.dirs.get(name)!
      let label = sub.name
      while (sub.files.length === 0 && sub.dirs.size === 1) {
        sub = sub.dirs.values().next().value!
        label += '/' + sub.name
      }
      const open = isOpen(sub.path)
      rows.push({ kind: 'dir', depth, label, path: sub.path, open })
      if (open) walk(sub, depth + 1)
    }
    for (const f of [...d.files].sort((a, b) => byName(baseName(a.path), baseName(b.path))))
      rows.push({ kind: 'file', depth, label: baseName(f.path), path: f.path, submodule: f.submodule })
  }
  walk(root, 0)
  return rows
}

function compileFilter(text: string): { test: (s: string) => boolean; bad: boolean } | null {
  if (!text) return null
  try {
    const re = new RegExp(text, 'i')
    return { test: s => re.test(s), bad: false }
  } catch {
    const t = text.toLowerCase()
    return { test: s => s.toLowerCase().includes(t), bad: true }
  }
}

/** Line-numbered text view: two <pre>s side by side so huge files stay cheap to render. */
export function fmtSize(n: number) {
  return n < 1024 ? `${n} B` : n < 1 << 20 ? `${(n / 1024).toFixed(1)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`
}

/**
 * "File tree" tab: the full tree of the commit, filterable by regular
 * expression; a selected file shows its content at that commit, a selected
 * directory lists the files under it.
 */
export function FileTreePanel({ hash, active, onSelectHash, onFilterPath }: {
  hash: string; active: boolean
  /** Select a commit in the history (blame / file history). */
  onSelectHash?: (hash: string) => void
  /** "Filter file in grid": restrict the history to a path. */
  onFilterPath?: (pathspec: string) => void
}) {
  const { t } = useTranslation()
  const [entries, setEntries] = useState<TreeEntry[] | null>(null)
  const [loadedHash, setLoadedHash] = useState('')
  const [err, setErr] = useState('')
  const [filter, setFilter] = useState('')
  const [mode, setMode] = useState<'name' | 'content'>('name')
  const [grepRegex, setGrepRegex] = useState(false)
  const [grep, setGrep] = useState<GrepResult | null>(null)
  const [grepErr, setGrepErr] = useState('')
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set())
  const [sel, setSel] = useState<Sel>(null)
  const [content, setContent] = useState<FileContent | null>(null)
  const [contentErr, setContentErr] = useState('')
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(300)
  const scroller = useRef<HTMLDivElement>(null)
  const [leftW, setLeftW, leftInit] = useSplitSize('layout.fileTreeWidth', 320)
  const [blame, setBlame] = useState(false)
  const [revealSel, setRevealSel] = useState(false) // scroll the selection into view once rows update

  // Load lazily: only while the tab is visible, once per commit.
  useEffect(() => {
    if (!active || loadedHash === hash) return
    let live = true
    setErr('')
    api.getTree(hash).then(e => { if (live) { setEntries(e ?? []); setLoadedHash(hash) } })
      .catch(e => { if (live) { setErr(errorMessage(e)); setEntries([]); setLoadedHash(hash) } })
    return () => { live = false }
  }, [hash, active, loadedHash])

  const stale = loadedHash !== hash
  const fileSet = useMemo(() => new Set((entries ?? []).map(e => e.path)), [entries])

  const nameRe = useMemo(() => (mode === 'name' ? compileFilter(filter) : null), [filter, mode])

  // Content search (git grep), debounced; the tree then shows only files with hits.
  const grepText = mode === 'content' ? filter : ''
  useEffect(() => {
    setGrepErr('')
    setGrep(null) // never show old hits under a new query / regex / commit
    if (!active || !grepText) return
    let live = true
    const timer = setTimeout(() => {
      api.grepFiles(hash, grepText, { regex: grepRegex, ignoreCase: true })
        .then(g => { if (live) setGrep(g) })
        .catch(e => { if (live) { setGrep(null); setGrepErr(errorMessage(e)) } })
    }, 400)
    return () => { live = false; clearTimeout(timer) }
  }, [hash, active, grepText, grepRegex])
  const hitCounts = useMemo(() => {
    if (!grepText || !grep) return null
    const m = new Map<string, number>()
    for (const h of grep.hits) m.set(h.path, (m.get(h.path) ?? 0) + 1)
    return m
  }, [grep, grepText])
  const searching = !!nameRe || !!hitCounts // every folder is expanded and the tree is reduced to the matches
  const testPath = (path: string) => nameRe ? nameRe.test(path) : hitCounts ? hitCounts.has(path) : true
  const re = nameRe // regex-name state used for the invalid-pattern hint

  const shown = useMemo(() => {
    if (nameRe) return (entries ?? []).filter(e => nameRe.test(e.path))
    if (hitCounts) return (entries ?? []).filter(e => hitCounts.has(e.path))
    return entries ?? []
  }, [entries, nameRe, hitCounts])
  const tree = useMemo(() => buildTree(shown), [shown])
  // While filtering every directory is expanded so all matches are visible.
  const rows = useMemo(() => flatten(tree, p => searching ? true : expanded.has(p)), [tree, searching, expanded])

  // Drop a selection that does not exist in this commit.
  const selValid = sel && (sel.kind === 'file' ? fileSet.has(sel.path) : (entries ?? []).some(e => e.path.startsWith(sel.path + '/')))
  const effSel = stale ? null : selValid ? sel : null

  useEffect(() => {
    setContent(null); setContentErr('')
    if (!active || stale || !effSel || effSel.kind !== 'file' || effSel.submodule) return
    let live = true
    api.getFileContent(hash, effSel.path).then(c => live && setContent(c)).catch(e => live && setContentErr(errorMessage(e)))
    return () => { live = false }
  }, [hash, active, stale, effSel?.kind, effSel?.path])

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [])

  const toggle = (path: string, open?: boolean) => setExpanded(prev => {
    const next = new Set(prev)
    if (open ?? !next.has(path)) next.add(path); else next.delete(path)
    return next
  })

  const selIndex = effSel ? rows.findIndex(r => r.path === effSel.path && r.kind === effSel.kind) : -1
  const selectRow = (r: Row) => {
    setSel(r.kind === 'dir' ? { kind: 'dir', path: r.path } : { kind: 'file', path: r.path, submodule: r.submodule })
    const el = scroller.current, i = rows.indexOf(r)
    if (!el || i < 0) return
    if (i * ROW_H < el.scrollTop) el.scrollTop = i * ROW_H
    else if ((i + 1) * ROW_H > el.scrollTop + el.clientHeight) el.scrollTop = (i + 1) * ROW_H - el.clientHeight
  }

  // Find file: show the file (clear a filter that hides it, open its folders), select it.
  const revealFile = (path: string) => {
    if (searching && !testPath(path)) setFilter('')
    setExpanded(prev => {
      const next = new Set(prev)
      for (let i = path.indexOf('/'); i >= 0; i = path.indexOf('/', i + 1)) next.add(path.slice(0, i))
      return next
    })
    const e = entries?.find(x => x.path === path)
    setSel({ kind: 'file', path, submodule: e?.submodule })
    setRevealSel(true)
    scroller.current?.focus()
  }
  useEffect(() => {
    if (!revealSel) return
    setRevealSel(false)
    const el = scroller.current
    if (!el || selIndex < 0) return
    const top = selIndex * ROW_H
    if (top < el.scrollTop || top + ROW_H > el.scrollTop + el.clientHeight) el.scrollTop = Math.max(0, top - el.clientHeight / 2)
  }, [revealSel, selIndex])

  const expandSubtree = (dir: string) => setExpanded(prev => {
    const next = new Set(prev)
    next.add(dir)
    const prefix = dir + '/'
    for (const e of entries ?? []) {
      if (!e.path.startsWith(prefix)) continue
      for (let i = e.path.indexOf('/', prefix.length); i >= 0; i = e.path.indexOf('/', i + 1)) next.add(e.path.slice(0, i))
    }
    return next
  })

  const allPaths = useMemo(() => (entries ?? []).map(e => e.path), [entries])
  const ftMenu = useFileTreeMenu({
    rev: hash, paths: allPaths, blame, setBlame, onSelectCommit: onSelectHash, onFilterPath,
    onFindFile: revealFile, onExpandSubtree: expandSubtree, onCollapseAll: () => setExpanded(new Set()),
  })

  useCommand('fileTreeFind', active ? ftMenu.find : null)
  useCommand('fileTreeFocus', active ? () => scroller.current?.focus() : null)

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (ftMenu.onKey(e, effSel)) { e.preventDefault(); e.stopPropagation(); return }
    if (rows.length === 0) return
    const cur = selIndex >= 0 ? rows[selIndex] : null
    switch (e.key) {
      case 'ArrowDown': selectRow(rows[Math.min(rows.length - 1, selIndex + 1)]); break
      case 'ArrowUp': selectRow(rows[Math.max(0, selIndex - 1)]); break
      case 'ArrowRight': if (cur?.kind === 'dir' && !searching) toggle(cur.path, true); break
      case 'ArrowLeft':
        if (cur?.kind === 'dir' && cur.open && !searching) toggle(cur.path, false)
        else if (cur) { // jump to parent directory row
          for (let i = selIndex - 1; i >= 0; i--) if (rows[i].kind === 'dir' && rows[i].depth < cur.depth) { selectRow(rows[i]); break }
        }
        break
      case 'Enter': if (cur?.kind === 'dir' && !searching) toggle(cur.path); break
      default: return
    }
    e.preventDefault()
  }

  const first = Math.max(0, Math.floor(scrollTop / ROW_H) - OVERSCAN)
  const last = Math.min(rows.length, Math.ceil((scrollTop + viewH) / ROW_H) + OVERSCAN)

  const dirListing = useMemo(() => {
    if (!effSel || effSel.kind !== 'dir' || !entries) return ''
    const prefix = effSel.path + '/'
    const files = entries.filter(e => e.path.startsWith(prefix)).map(e => e.path.slice(prefix.length)).sort(byName)
    const shownFiles = files.length > MAX_DIR_LISTING ? [...files.slice(0, MAX_DIR_LISTING), t('history.fileTree.moreFiles', { count: files.length - MAX_DIR_LISTING })] : files
    return `(${files.length}) ${prefix}\n\n${shownFiles.join('\n')}\n`
  }, [effSel?.kind, effSel?.path, entries, t])

  let view: React.ReactNode
  if (!effSel) view = <div className="diff-empty">{t('history.fileTree.selectFile')}</div>
  else if (effSel.kind === 'dir') view = <CodeView text={dirListing} />
  else if (effSel.submodule) view = <div className="diff-empty">{t('history.fileTree.submodule', { path: effSel.path })}</div>
  else if (contentErr) view = <div className="diff-empty">{contentErr}</div>
  else if (!content) view = <div className="diff-empty"><Spinner size="tiny" label={t('common.loading')} /></div>
  else if (content.tooLarge) view = <div className="diff-empty">{t('history.fileHistory.tooLarge', { path: content.path, size: fmtSize(content.size) })}</div>
  else if (content.binary) view = <div className="diff-empty">{t('history.fileHistory.binary', { path: content.path, size: fmtSize(content.size) })}</div>
  else view = <CodeView text={content.text} path={content.path} />
  if (blame && effSel?.kind === 'file' && !effSel.submodule) view = <BlameView rev={hash} path={effSel.path} onSelectCommit={onSelectHash} />

  return (
    <div className="ft">
      <div className="ft-left" style={{ width: leftW }}>
        <div className="ft-filter-bar">
          <Dropdown size="small" className="ft-mode" aria-label={t('history.fileTree.searchIn')} value={mode === 'name' ? t('history.fileTree.modeName') : t('history.fileTree.modeContent')} selectedOptions={[mode]}
                    onOptionSelect={(_, d) => d.optionValue && setMode(d.optionValue as 'name' | 'content')}>
            <Option value="name">{t('history.fileTree.modeName')}</Option>
            <Option value="content">{t('history.fileTree.modeContent')}</Option>
          </Dropdown>
          <Input className="ft-filter" size="small" contentBefore={<FilterRegular />}
                 placeholder={mode === 'content' ? t('history.fileTree.searchContentPlaceholder') : t('history.fileTree.filterPlaceholder')}
                 appearance="filled-darker" aria-invalid={re?.bad || (mode === 'content' && !!grepErr) || undefined}
                 title={mode === 'content' ? t('history.fileTree.contentHint')
                   : re?.bad ? t('history.fileTree.invalidRegex') : t('history.fileTree.regexHint')}
                 value={filter} onChange={(_, d) => { setFilter(d.value); if (scroller.current) scroller.current.scrollTop = 0 }} />
          {mode === 'content' && (
            <ToggleButton size="small" checked={grepRegex} title={t('history.filter.regex')} onClick={() => setGrepRegex(v => !v)}>.*</ToggleButton>
          )}
        </div>
        {mode === 'content' && (grepErr || (grepText && grep)) && (
          <div className={`ft-caption${grepErr ? ' error' : ''}`}>
            {grepErr || t(grep!.truncated ? 'history.fileTree.matchesTruncated' : 'history.fileTree.matches', { matches: grep!.hits.length, files: hitCounts!.size })}
          </div>
        )}
        <div className="ft-scroll" ref={scroller} tabIndex={0} onKeyDown={onKeyDown}
             onScroll={e => setScrollTop(e.currentTarget.scrollTop)}
             onContextMenu={e => { e.preventDefault(); if (!stale) ftMenu.openMenu(e.clientX, e.clientY, effSel) }}>
          {err && <div className="history-details-empty">{err}</div>}
          {!err && entries && !stale && rows.length === 0 && <div className="history-details-empty">{filter ? (mode === 'content' && !hitCounts && !grepErr ? t('history.fileTree.searching') : t('history.findFile.none')) : t('history.fileTree.empty')}</div>}
          {(stale && !err) && <div className="history-details-empty"><Spinner size="tiny" label={t('common.loading')} /></div>}
          {!stale && (
            <div style={{ height: rows.length * ROW_H, position: 'relative' }}>
              {rows.slice(first, last).map((r, k) => {
                const i = first + k
                const selected = effSel?.kind === r.kind && effSel.path === r.path
                return (
                  <div key={`${r.kind}:${r.path}`} className={`ft-row${selected ? ' selected' : ''}`}
                       style={{ top: i * ROW_H, height: ROW_H, paddingLeft: 4 + r.depth * INDENT }}
                       title={r.path}
                       onMouseDown={e => { if (e.button === 0 || e.button === 2) selectRow(r) }}
                       onContextMenu={e => {
                         e.preventDefault(); e.stopPropagation()
                         ftMenu.openMenu(e.clientX, e.clientY, r.kind === 'dir' ? { kind: 'dir', path: r.path } : { kind: 'file', path: r.path, submodule: r.submodule })
                       }}
                       onDoubleClick={() => r.kind === 'dir' ? (!searching && toggle(r.path)) : ftMenu.activate({ kind: 'file', path: r.path, submodule: r.submodule })}>
                    <span className="ft-twisty" onMouseDown={e => { if (r.kind === 'dir' && !searching) { e.stopPropagation(); toggle(r.path) } }}>
                      {r.kind === 'dir' ? (r.open ? <ChevronDownRegular /> : <ChevronRightRegular />) : null}
                    </span>
                    {r.kind === 'dir'
                      ? (r.open ? <FolderOpenFilled className="ft-icon ft-folder" /> : <FolderFilled className="ft-icon ft-folder" />)
                      : r.submodule ? <BoxRegular className="ft-icon ft-sub" /> : <DocumentRegular className="ft-icon ft-file" />}
                    <span className="ft-label">{r.label}</span>
                    {r.kind === 'file' && hitCounts && <span className="ft-hits muted"> ({hitCounts.get(r.path) ?? 0})</span>}
                  </div>
                )
              })}
            </div>
          )}
        </div>
      </div>
      <Splitter dir="col" size={leftW} onChange={setLeftW} initial={leftInit} min={180} minRest={240} />
      <div className="ft-view">{view}</div>
      {ftMenu.elements}
    </div>
  )
}
