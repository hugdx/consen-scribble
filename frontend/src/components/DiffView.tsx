import { useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react'
import { ToggleButton, Tooltip } from '@fluentui/react-components'
import { TextWrapRegular } from '@fluentui/react-icons'
import type { DiffHunk, FileDiff } from '../api'
import { useHighlight, useHighlightLang } from './code/useHighlight'
import { useSelectAll } from './code/useSelectAll'
import { lineKey } from './lineSelection'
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
  const [wrap, setWrap] = useDiffWrap()
  return (
    <Tooltip content={wrap ? 'Wrap long lines: on' : 'Wrap long lines: off'} relationship="label">
      <ToggleButton size="small" appearance="subtle" icon={<TextWrapRegular />} checked={wrap}
                    onClick={() => setWrap(!wrap)} className="diff-wrap-toggle" />
    </Tooltip>
  )
}

const STEP = 1000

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
 * Long diffs are rendered STEP lines at a time: more are added when the end
 * comes into view, so a diff of a 20k-line file opens immediately.
 */
export function DiffView({ diff, renderHunkActions, selectedLines, onLineClick: onLineClickProp }: {
  diff: FileDiff | null
  renderHunkActions?: (hunk: DiffHunk, index: number) => React.ReactNode
  /** Keys (lineKey) of the selected add/delete lines. */
  selectedLines?: ReadonlySet<string>
  /** When set, the line-number and sign cells of add/delete rows are clickable. */
  onLineClick?: (key: string, e: React.MouseEvent) => void
}) {
  const [wrap] = useDiffWrap()
  // Combined diffs (several parents) have no line selection.
  const onLineClick = diff?.combined ? undefined : onLineClickProp
  const [limit, setLimit] = useState(STEP)
  const sentinel = useRef<HTMLDivElement>(null)
  useEffect(() => { setLimit(STEP) }, [diff?.path, diff?.raw])

  const sd = useMemo(() => diff ? sides(diff) : { oldL: [], newL: [], idx: [] }, [diff])
  const path = diff?.path ?? ''
  const newLang = useHighlightLang(path, sd.newL, 'diff')
  const oldLang = useHighlightLang(path, sd.oldL, 'diff')
  // Side lines up to the rendered limit (visible range for chunked highlighting).
  const upTo = useMemo(() => {
    let n = 0, o = 0, nw = 0
    outer: for (const h of sd.idx) for (const x of h) {
      if (n++ >= limit) break outer
      if (x.side === 'old') o = x.at + 1; else if (x.side === 'new') nw = x.at + 1
    }
    return { o, nw }
  }, [sd, limit])
  const newHtml = useHighlight(sd.newL, newLang, [0, upTo.nw])
  const oldHtml = useHighlight(sd.oldL, oldLang, [0, upTo.o])

  // Ctrl+A / Ctrl+C: every hunk (header and +/- lines), also the lines not rendered yet.
  const sel = useSelectAll(() => (diff?.hunks ?? []).map(h => [h.header, ...h.lines.map(l =>
    (l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : l.kind === 'noeol' ? '\\' : ' ') + l.text)].join('\n')).join('\n') + '\n', diff)

  const total = sd.idx.reduce((n, h) => n + h.length, 0)
  useEffect(() => {
    const el = sentinel.current
    if (!el || limit >= total) return
    const io = new IntersectionObserver(es => { if (es.some(e => e.isIntersecting)) setLimit(l => l + STEP) }, { rootMargin: '600px' })
    io.observe(el)
    return () => io.disconnect()
  }, [limit, total])

  if (!diff) return <div className="diff-empty">Select a file to see its changes</div>
  if (diff.binary) return <div className="diff-empty">Binary file {diff.path}</div>
  if (diff.hunks.length === 0) return <div className="diff-empty">No textual changes</div>
  let budget = limit
  return (
    <div className={`${wrap ? 'diff diff-wrap' : 'diff'}${sel.className}`} {...sel.props}>
      {diff.hunks.map((h, i) => {
        if (budget <= 0) return null
        const lines = h.lines.slice(0, budget)
        budget -= lines.length
        return (
          <div className="diff-hunk" key={i}>
            <div className="diff-hunk-header">
              <span>{h.header}</span>
              {renderHunkActions?.(h, i)}
            </div>
            <table className="diff-table"><tbody>
              {lines.map((l, j) => {
                const x = sd.idx[i][j]
                const key = lineKey(i, j)
                const pick = onLineClick && (l.kind === 'add' || l.kind === 'delete')
                  ? (e: React.MouseEvent) => onLineClick(key, e) : undefined
                const pickCls = pick ? ' diff-pick' : ''
                const html = x.side === 'new' ? newHtml(x.at) : x.side === 'old' ? oldHtml(x.at) : null
                return (
                  <tr key={j} className={`diff-line diff-${l.kind}${selectedLines?.has(key) ? ' diff-line-selected' : ''}`}>
                    <td className={`ln${pickCls}`} onClick={pick}>{l.oldLine || ''}</td>
                    <td className={`ln${pickCls}`} onClick={pick}>{l.newLine || ''}</td>
                    <td className={`sign${pickCls}`} onClick={pick}>{l.prefix ?? (l.kind === 'add' ? '+' : l.kind === 'delete' ? '-' : l.kind === 'noeol' ? '\\' : ' ')}</td>
                    {html !== null
                      ? <td className="code hljs" dangerouslySetInnerHTML={{ __html: html }} />
                      : <td className="code">{l.text}</td>}
                  </tr>
                )
              })}
            </tbody></table>
          </div>
        )
      })}
      {limit < total && <div ref={sentinel} className="diff-more">Loading more lines… ({limit.toLocaleString()} of {total.toLocaleString()})</div>}
    </div>
  )
}
