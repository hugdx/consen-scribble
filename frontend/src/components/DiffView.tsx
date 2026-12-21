import { Fragment, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Input, ToggleButton, Tooltip } from '@fluentui/react-components'
import { ArrowDownRegular, ArrowUpRegular, DismissRegular, TextWrapRegular } from '@fluentui/react-icons'
import type { DiffHunk, DiffLine, FileDiff } from '../api'
import { useHighlight, useHighlightLang } from './code/useHighlight'
import { useSelectAll } from './code/useSelectAll'
import { lineKey } from './lineSelection'
import { useDiffPrefs } from './useDiffPrefs'
import { useDiffWindow } from './useDiffWindow'
import { blockOfRow, buildBlocks, type DiffBlock } from './diffBlocks'
import { lineWidth } from './code/lineLayout'
import { useSettings } from '../state/settings'
import { crFlags, findInDiff, pairLines, rowForNewLine, sideBySide, visibleWhitespace, wordDiff, type SbsRow, type Seg } from './diffText'
import './code/code.css'

// "Wrap long lines" preference, shared by every DiffView and persisted.
const WRAP_KEY = 'diff.wrap'
const wrapListeners = new Set<() => void>()
let wrapOn = localStorage.getItem(WRAP_KEY) === '1'
function setDiffWrap(v: boolean) {
  wrapOn = v
  localStorage.setItem(WRAP_KEY, v ? '1' : '0')
  wrapListeners.forEach(l => l())
}
export function useDiffWrap(): [boolean, (v: boolean) => void] {
  const v = useSyncExternalStore(l => { wrapListeners.add(l); return () => { wrapListeners.delete(l) } }, () => wrapOn)
  return [v, setDiffWrap]
}

/** Toggle for wrapping long lines in every code view and diff (no horizontal scrollbar). */
export function DiffWrapToggle() {
  const { t } = useTranslation()
  const [wrap, setWrap] = useDiffWrap()
  return (
    <Tooltip content={wrap ? t('diffView.wrapOn') : t('diffView.wrapOff')} relationship="label">
      <ToggleButton size="small" appearance="subtle" icon={<TextWrapRegular />} checked={wrap}
                    onClick={() => setWrap(!wrap)} className="diff-wrap-toggle" />
    </Tooltip>
  )
}

/** Assumed height of a hunk header until it is measured (min-height + padding). */
const HEADER_H = 32

const signOf = (l: DiffLine) => l.prefix ?? (l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : l.kind === 'noeol' ? '\\' : ' ')

/** Plain text, with whitespace markers (tab arrow, middle dot) in a muted span when `np` is set. */
function plainText(text: string, np: boolean): React.ReactNode {
  if (!np) return text
  return text.split(/([\t ])/).map((p, k) => p === '\t' || p === ' '
    ? <Fragment key={k}><span className="np-ws">{visibleWhitespace(p).replace('\t', '')}</span>{p === '\t' ? '\t' : null}</Fragment>
    : p)
}

/** Old- and new-side texts of a diff (for highlighting) and where every diff line sits in them. */
function sides(diff: FileDiff) {
  const oldL: string[] = [], newL: string[] = []
  const idx: { side: 'old' | 'new' | ''; at: number }[][] = []
  for (const h of diff.hunks) {
    idx.push(h.lines.map(l => {
      if (l.kind === 'add') { newL.push(l.text); return { side: 'new' as const, at: newL.length - 1 } }
      if (l.kind === 'delete') { oldL.push(l.text); return { side: 'old' as const, at: oldL.length - 1 } }
      if (l.kind === 'context') { oldL.push(l.text); newL.push(l.text); return { side: 'new' as const, at: newL.length - 1 } }
      return { side: '' as const, at: -1 }
    }))
  }
  return { oldL, newL, idx }
}

/**
 * Renders a FileDiff as a unified diff with line numbers.
 * renderHunkActions lets callers (e.g. the worktree view) add per-hunk buttons
 * such as "Stage hunk".
 *
 * Only the blocks of lines near the viewport are in the DOM (useDiffWindow), so
 * a diff of a 20k-line file opens immediately and stays small in memory.
 * The root element must be the scroll container: give it a bounded height.
 */
export function DiffView({ diff, renderHunkActions, selectedLines, onLineClick: onLineClickProp }: {
  diff: FileDiff | null
  renderHunkActions?: (hunk: DiffHunk, index: number) => React.ReactNode
  /** Keys (lineKey) of the selected add/delete lines. */
  selectedLines?: ReadonlySet<string>
  /** When set, the line-number and sign cells of add/delete rows are clickable. */
  onLineClick?: (key: string, e: React.MouseEvent) => void
}) {
  const { t } = useTranslation()
  const [wrap] = useDiffWrap()
  const [prefs] = useDiffPrefs()
  const { diffRulerColumn, codeFontSize, tabSize } = useSettings()
  // Combined diffs (several parents) have no side-by-side, word diff or line selection.
  const combined = !!diff?.combined
  const sbs = prefs.sideBySide && !combined
  const words = prefs.wordDiff && !combined
  const onLineClick = combined ? undefined : onLineClickProp
  const root = useRef<HTMLDivElement>(null)
  const body = useRef<HTMLDivElement>(null)
  // Find bar / go to line. `current` is the highlighted row; `pendingScroll` + `scrollTick` make the next render scroll to a row.
  const [findOpen, setFindOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [matchCase, setMatchCase] = useState(false)
  const [hitIdx, setHitIdx] = useState(0)
  const [gotoOpen, setGotoOpen] = useState(false)
  const [gotoBad, setGotoBad] = useState(false)
  const [current, setCurrent] = useState<string | null>(null)
  // One-shot scroll: the pending row key is kept in a ref until its block is rendered.
  const pendingScroll = useRef<string | null>(null)
  const [scrollTick, setScrollTick] = useState(0)
  const findInput = useRef<HTMLInputElement>(null)
  const gotoInput = useRef<HTMLInputElement>(null)
  const hits = useMemo(() => diff && findOpen ? findInDiff(diff, query, matchCase) : [], [diff, findOpen, query, matchCase])
  const hitKeys = useMemo(() => new Set(hits.map(h => h.key)), [hits])
  // Another file: forget the current match. The same file with new content (e.g. after staging) keeps it.
  useEffect(() => { setCurrent(null); pendingScroll.current = null; setHitIdx(0) }, [diff?.path])
  useEffect(() => { setHitIdx(i => Math.min(i, Math.max(0, hits.length - 1))) }, [hits])

  const goTo = (hit: { key: string; flat: number }) => {
    setCurrent(hit.key)
    pendingScroll.current = hit.key
    setScrollTick(n => n + 1)
  }
  const goHit = (i: number) => {
    if (hits.length === 0) return
    const k = (i + hits.length) % hits.length
    setHitIdx(k)
    goTo(hits[k])
  }
  // Typing a query or toggling match case jumps to the first match.
  useEffect(() => {
    if (findOpen && hits.length > 0) { setHitIdx(0); goTo(hits[0]) } else if (findOpen) setCurrent(null)
  }, [query, matchCase, findOpen, diff?.path]) // eslint-disable-line react-hooks/exhaustive-deps
  const closeFind = () => { setFindOpen(false); setCurrent(null); root.current?.focus() }
  const submitGoto = (v: string) => {
    const hit = diff && v.trim() !== '' ? rowForNewLine(diff, Number(v)) : null
    setGotoBad(!hit)
    if (hit) goTo(hit)
  }

  const rows = useMemo<SbsRow[][]>(() => sbs && diff ? diff.hunks.map((h, i) => sideBySide(h, i)) : [], [sbs, diff])
  const pairs = useMemo(() => words && diff ? diff.hunks.map((h, i) => pairLines(h, i)) : [], [words, diff])
  const crs = useMemo(() => prefs.showNonPrinting && diff ? crFlags(diff) : [], [prefs.showNonPrinting, diff])
  const segCache = useMemo(() => new Map<string, Seg[]>(), [diff, words])

  const sd = useMemo(() => diff ? sides(diff) : { oldL: [], newL: [], idx: [] }, [diff])
  const path = diff?.path ?? ''
  const newLang = useHighlightLang(path, sd.newL, 'diff')
  const oldLang = useHighlightLang(path, sd.oldL, 'diff')
  // Display rows per hunk, cut into blocks; only those near the viewport are rendered.
  const blocks = useMemo(() => buildBlocks(!diff || diff.binary ? [] : sbs ? rows.map(h => h.length) : diff.hunks.map(h => h.lines.length)), [diff, sbs, rows])
  /** Longest old- and new-side line and line number, in characters: they fix the column widths of every block. */
  const size = useMemo(() => {
    let o = 0, n = 0, num = 0
    for (const h of diff?.hunks ?? []) for (const l of h.lines) {
      const w = lineWidth(l.text, tabSize) + 1 // + 1: the CR mark
      if (l.kind !== 'add') o = Math.max(o, w)
      if (l.kind !== 'delete') n = Math.max(n, w)
      num = Math.max(num, l.oldLine, l.newLine)
    }
    return { old: o, new: n, digits: String(num).length }
  }, [diff, tabSize])
  const estimate = useCallback((b: DiffBlock) => {
    const rowH = codeFontSize * 1.45, header = b.from === 0 ? HEADER_H : 0
    if (!wrap || !diff) return header + (b.to - b.from) * rowH
    // Rough number of wrapped rows; the real height is measured once the block is rendered.
    const width = (root.current?.clientWidth || 800) / (codeFontSize * 0.6) - 2 * size.digits - 8
    const cols = Math.max(10, sbs ? width / 2 : width)
    const tall = (l?: DiffLine) => l ? Math.max(1, Math.ceil(lineWidth(l.text, tabSize) / cols)) : 1
    let n = 0
    for (let k = b.from; k < b.to; k++) {
      n += sbs ? Math.max(tall(rows[b.hunk][k].left?.line), tall(rows[b.hunk][k].right?.line)) : tall(diff.hunks[b.hunk].lines[k])
    }
    return header + n * rowH
  }, [diff, rows, sbs, wrap, codeFontSize, tabSize, size])
  const win = useDiffWindow({ root, body, blocks, estimate, mounted: blocks.length > 0 })

  // Find / go to line: bring the block of the target row into the DOM, then centre the row.
  useEffect(() => {
    const key = pendingScroll.current
    if (!key) return
    const [i, j] = key.split(':').map(Number)
    const row = sbs ? (rows[i] ?? []).findIndex(r => r.left?.key === key || r.right?.key === key) : j
    const b = blockOfRow(blocks, i, row)
    if (b < 0) { pendingScroll.current = null; return }
    win.scrollToBlock(b, (row - blocks[b].from) / (blocks[b].to - blocks[b].from))
  }, [scrollTick]) // eslint-disable-line react-hooks/exhaustive-deps
  useLayoutEffect(() => {
    const el = pendingScroll.current && root.current?.querySelector(`[data-k="${pendingScroll.current}"]`)
    if (!el) return
    pendingScroll.current = null
    el.scrollIntoView({ block: 'center' })
  })

  // Side lines [first, last) of the rendered blocks (visible range for chunked highlighting).
  const shown = useMemo(() => {
    const o: [number, number] = [Infinity, 0], n: [number, number] = [Infinity, 0]
    const add = (i: number, j: number) => {
      const x = sd.idx[i][j], r = x.side === 'old' ? o : x.side === 'new' ? n : null
      if (r) { r[0] = Math.min(r[0], x.at); r[1] = Math.max(r[1], x.at + 1) }
    }
    for (const b of blocks.slice(win.first, win.last)) for (let k = b.from; k < b.to; k++) {
      if (!sbs) { add(b.hunk, k); continue }
      const r = rows[b.hunk][k]
      for (const c of [r.left, r.right]) if (c) add(b.hunk, Number(c.key.split(':')[1]))
    }
    const fix = (r: [number, number]): [number, number] => r[1] ? r : [0, 0]
    return { o: fix(o), n: fix(n) }
  }, [blocks, win.first, win.last, sbs, rows, sd])
  const newHtml = useHighlight(sd.newL, newLang, shown.n)
  const oldHtml = useHighlight(sd.oldL, oldLang, shown.o)

  // Ctrl+A / Ctrl+C: every hunk (header and +/- lines), also the lines not rendered yet.
  const sel = useSelectAll(() => (diff?.hunks ?? []).map(h => [h.header, ...h.lines.map(l =>
    (l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : l.kind === 'noeol' ? '\\' : ' ') + l.text)].join('\n')).join('\n') + '\n', diff)

  if (!diff) return <div className="diff-empty">{t('diffView.selectFile')}</div>
  if (diff.binary) return <div className="diff-empty">{t('diffView.binaryFile', { path: diff.path })}</div>
  if (diff.hunks.length === 0) return <div className="diff-empty">{t('diffView.noChanges')}</div>
  /** Word-diff segments of a paired line (cached per diff). */
  const segsOf = (i: number, j: number): Seg[] | null => {
    const key = lineKey(i, j), partner = pairs[i]?.get(key)
    if (!partner) return null
    let segs = segCache.get(key)
    if (!segs) {
      const l = diff.hunks[i].lines[j], pj = Number(partner.split(':')[1]), p = diff.hunks[i].lines[pj]
      const r = l.kind === 'delete' ? wordDiff(l.text, p.text) : wordDiff(p.text, l.text)
      const mine = l.kind === 'delete' ? r.old : r.new, theirs = l.kind === 'delete' ? r.new : r.old
      segCache.set(key, segs = mine)
      segCache.set(partner, theirs)
    }
    return segs
  }

  const codeCell = (i: number, j: number, l: DiffLine, dataK?: string, extra = '') => {
    const np = prefs.showNonPrinting
    const cr = np && crs[i]?.[j] ? <span className="np-ws">␍</span> : null
    const segs = segsOf(i, j)
    if (segs) {
      const cls = l.kind === 'delete' ? 'wd-del' : 'wd-add'
      return <td className={`code${np ? ' np' : ''}${extra}`} data-k={dataK}>
        {segs.map((sg, k) => sg.changed ? <span key={k} className={cls}>{plainText(sg.text, np)}</span> : <span key={k}>{plainText(sg.text, np)}</span>)}{cr}
      </td>
    }
    if (np) return <td className={`code np${extra}`} data-k={dataK}>{plainText(l.text, true)}{cr}</td>
    const x = sd.idx[i][j]
    const html = x.side === 'new' ? newHtml(x.at) : x.side === 'old' ? oldHtml(x.at) : null
    return html !== null
      ? <td className={`code hljs${extra}`} data-k={dataK} dangerouslySetInnerHTML={{ __html: html }} />
      : <td className={`code${extra}`} data-k={dataK}>{l.text}</td>
  }

  const findCls = (key: string) => `${hitKeys.has(key) ? ' diff-line-match' : ''}${key === current ? ' diff-line-current' : ''}`

  const pickOf = (key: string, l: DiffLine) => onLineClick && (l.kind === 'add' || l.kind === 'delete')
    ? (e: React.MouseEvent) => onLineClick(key, e) : undefined

  const unifiedRow = (i: number, j: number, l: DiffLine) => {
    const key = lineKey(i, j), pick = pickOf(key, l), pickCls = pick ? ' diff-pick' : ''
    return (
      <tr key={j} data-k={key} className={`diff-line diff-${l.kind}${selectedLines?.has(key) ? ' diff-line-selected' : ''}${findCls(key)}`}>
        <td className={`ln${pickCls}`} onClick={pick}>{l.oldLine || ''}</td>
        <td className={`ln${pickCls}`} onClick={pick}>{l.newLine || ''}</td>
        <td className={`sign${pickCls}`} onClick={pick}>{signOf(l)}</td>
        {codeCell(i, j, l)}
      </tr>
    )
  }

  /** One half (ln | sign | code) of a side-by-side row; `null` is the empty side of an unpaired line. */
  const sbsHalf = (i: number, side: 'old' | 'new', c: SbsRow['left']) => {
    if (!c) return [<td key="ln" className="ln diff-blank" />, <td key="sign" className="sign diff-blank" />, <td key="code" className="code diff-blank" />]
    const l = c.line, pick = pickOf(c.key, l), pickCls = pick ? ' diff-pick' : ''
    const cls = `diff-${l.kind}${selectedLines?.has(c.key) ? ' diff-sel' : ''}${findCls(c.key)}`
    const j = Number(c.key.split(':')[1])
    return [
      <td key="ln" className={`ln ${cls}${pickCls}`} onClick={pick}>{(side === 'old' ? l.oldLine : l.newLine) || ''}</td>,
      <td key="sign" className={`sign ${cls}${pickCls}`} onClick={pick}>{signOf(l)}</td>,
      <Fragment key="code">{codeCell(i, j, l, c.key, ` ${cls}`)}</Fragment>,
    ]
  }

  /** Zero-height row that gives the columns of every block the same width. */
  const sizer = (
    <tr className="diff-sizer" aria-hidden>
      {(sbs ? [[size.old], [size.new]] : [[Math.max(size.old, size.new)]]).map(([chars], k) => (
        <Fragment key={k}>
          <td className="ln"><div style={{ width: `${size.digits}ch` }} /></td>
          {!sbs && <td className="ln"><div style={{ width: `${size.digits}ch` }} /></td>}
          <td className="sign"><div style={{ width: `${combined ? (diff.hunks[0].lines[0]?.prefix?.length ?? 1) : 1}ch` }} /></td>
          <td className="code"><div style={wrap ? undefined : { width: `${chars}ch` }} /></td>
        </Fragment>
      ))}
    </tr>
  )

  return (
    <div className={`${wrap ? 'diff diff-wrap' : 'diff'}${diffRulerColumn > 0 ? ' diff-ruler' : ''}${sbs ? ' diff-sbs' : ''}${sel.className}`}
         style={diffRulerColumn > 0 ? { '--diff-ruler': `${diffRulerColumn}ch` } as React.CSSProperties : undefined} {...sel.props} ref={root}
         onKeyDown={e => {
           const mod = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey, k = e.key.toLowerCase()
           if (mod && k === 'f') { e.preventDefault(); e.stopPropagation(); sel.clear(); setGotoOpen(false); setFindOpen(true); findInput.current?.focus(); findInput.current?.select() }
           else if (mod && k === 'g') { e.preventDefault(); e.stopPropagation(); sel.clear(); setFindOpen(false); setGotoBad(false); setGotoOpen(true); gotoInput.current?.focus(); gotoInput.current?.select() }
           else if (e.key === 'F3' && findOpen && !e.ctrlKey && !e.altKey && !e.metaKey) { e.preventDefault(); e.stopPropagation(); goHit(hitIdx + (e.shiftKey ? -1 : 1)) }
           else if (!(e.target as HTMLElement).closest('.diff-find')) sel.props.onKeyDown(e)
         }}>
      {findOpen && (
        <div className="diff-find" onMouseDown={e => e.stopPropagation()}>
          <Input size="small" autoFocus ref={findInput} placeholder={t('diffView.findPlaceholder')} value={query} onChange={(_, d) => setQuery(d.value)}
                 onKeyDown={e => {
                   if (e.key === 'Enter' || (e.key === 'F3' && !e.ctrlKey && !e.altKey && !e.metaKey)) { e.preventDefault(); e.stopPropagation(); goHit(hitIdx + (e.shiftKey ? -1 : 1)) }
                   else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeFind() }
                 }} />
          <ToggleButton size="small" appearance="subtle" checked={matchCase} onClick={() => setMatchCase(v => !v)} aria-label={t('diffView.matchCase')}>Aa{/* i18n-ignore */}</ToggleButton>
          <span className="diff-find-count">{hits.length ? (current && hitKeys.has(current) ? t('diffView.hitOf', { index: hitIdx + 1, total: hits.length }) : t('diffView.found', { count: hits.length })) : query ? t('diffView.noResults') : ''}</span>
          <Button size="small" appearance="subtle" icon={<ArrowUpRegular />} aria-label={t('diffView.previousMatch')} onClick={() => goHit(hitIdx - 1)} />
          <Button size="small" appearance="subtle" icon={<ArrowDownRegular />} aria-label={t('diffView.nextMatch')} onClick={() => goHit(hitIdx + 1)} />
          <Button size="small" appearance="subtle" icon={<DismissRegular />} aria-label={t('diffView.closeFind')} onClick={closeFind} />
        </div>
      )}
      {gotoOpen && (
        <div className="diff-find" onMouseDown={e => e.stopPropagation()}>
          <Input size="small" autoFocus ref={gotoInput} type="number" placeholder={t('diffView.gotoLine')} aria-invalid={gotoBad}
                 onChange={() => setGotoBad(false)}
                 onBlur={() => setGotoBad(false)}
                 onKeyDown={e => {
                   if (e.key === 'Enter') { e.preventDefault(); e.stopPropagation(); submitGoto(e.currentTarget.value) }
                   else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); setGotoOpen(false); root.current?.focus() }
                 }} />
        </div>
      )}
      <div ref={body} style={{ paddingTop: win.before, paddingBottom: win.after }}>
        {blocks.slice(win.first, win.last).map(({ hunk: i, from, to }, n) => {
          const h = diff.hunks[i]
          return (
            <div className="diff-hunk" key={`${i}:${from}`} data-block={win.first + n}>
              {from === 0 && (
                <div className="diff-hunk-header">
                  <span>{h.header}</span>
                  {renderHunkActions?.(h, i)}
                </div>
              )}
              <table className="diff-table"><tbody>
                {sizer}
                {sbs
                  ? rows[i].slice(from, to).map((r, k) => (
                      <tr key={from + k} className="diff-line">
                        {sbsHalf(i, 'old', r.left)}
                        {sbsHalf(i, 'new', r.right)}
                      </tr>
                    ))
                  : h.lines.slice(from, to).map((l, k) => unifiedRow(i, from + k, l))}
              </tbody></table>
            </div>
          )
        })}
      </div>
    </div>
  )
}
