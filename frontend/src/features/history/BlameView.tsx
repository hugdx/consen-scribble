import { useEffect, useMemo, useRef, useState } from 'react'
import { Spinner } from '@fluentui/react-components'
import { api, errorMessage, type Blame } from '../../api'
import { CodeLine } from '../../components/code/CodeView'
import { useLineLayout } from '../../components/code/lineLayout'
import { DiffWrapToggle, useDiffWrap } from '../../components/DiffView'
import { useSettings } from '../../state/settings'
import { useSelectAll } from '../../components/code/useSelectAll'
import { useHighlight, useHighlightLang } from '../../components/code/useHighlight'

const ROW_H = 18
const OVERSCAN = 20

/**
 * `git blame` of one file at a revision: the commit (hash, author, date,
 * summary) on the first line of every run of lines from the same commit, the
 * line number and the text. Clicking the commit selects it in the history.
 */
export function BlameView({ rev, path, onSelectCommit }: { rev: string; path: string; onSelectCommit?: (hash: string) => void }) {
  const [blame, setBlame] = useState<Blame | null>(null)
  const [err, setErr] = useState('')
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(400)
  const scroller = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setBlame(null); setErr('')
    let live = true
    api.getBlame(rev, path).then(b => live && setBlame(b)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [rev, path])

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [blame])

  // Index of the run (block of consecutive lines from one commit) of every line.
  const { runStart, runIndex, maxLen } = useMemo(() => {
    const lines = blame?.lines ?? []
    const runStart: boolean[] = [], runIndex: number[] = []
    let run = -1, maxLen = 0
    lines.forEach((l, i) => {
      const start = i === 0 || lines[i - 1].hash !== l.hash
      if (start) run++
      runStart.push(start); runIndex.push(run)
      maxLen = Math.max(maxLen, l.text.length + (l.text.split('\t').length - 1) * 3)
    })
    return { runStart, runIndex, maxLen }
  }, [blame])

  const texts = useMemo(() => (blame?.lines ?? []).map(l => l.text), [blame])
  const lang = useHighlightLang(path, texts)
  const { tabSize } = useSettings()
  const [wrap] = useDiffWrap()
  const layout = useLineLayout(texts, { wrap, rowH: ROW_H, tabSize, scroller })
  const [first, last] = layout.range(scrollTop, viewH, OVERSCAN)
  const html = useHighlight(texts, lang, [first, last])
  const sel = useSelectAll(() => texts.join('\n') + '\n', texts)

  if (err) return <div className="diff-empty">{err}</div>
  if (!blame) return <div className="diff-empty"><Spinner size="tiny" label="Loading blame…" /></div>
  if (blame.tooLarge) return <div className="diff-empty">{path} is too large to blame</div>
  if (blame.binary) return <div className="diff-empty">Binary file {path}</div>

  const lines = blame.lines
  const digits = String(lines.length).length

  return (
    <div className="code-host">
    <div className="code-bar">
      <span className="code-bar-title" title={path}>Blame: {path}</span>
      <DiffWrapToggle />
    </div>
    <div className={`blame${wrap ? ' wrap' : ''}${sel.className}`} {...sel.props} ref={scroller} onScroll={e => setScrollTop(e.currentTarget.scrollTop)}>
      <div style={{ height: layout.total, position: 'relative', minWidth: wrap ? undefined : `calc(${maxLen + digits + 4}ch + var(--blame-gutter))` }}>
        {lines.slice(first, last).map((l, k) => {
          const i = first + k
          const c = blame.commits[l.hash]
          const title = c ? `${c.hash.slice(0, 10)}  ${c.author} <${c.authorEmail}>\n${new Date(c.authorTime * 1000).toLocaleString()}\n\n${c.summary}${c.filename && c.filename !== path ? `\n\n(${c.filename})` : ''}` : ''
          return (
            <div key={i} className={`blame-row${runIndex[i] % 2 ? ' odd' : ''}${runStart[i] ? ' start' : ''}`} style={{ top: layout.top(i), height: layout.height(i) }}>
              <span className="blame-commit" title={title} onClick={() => onSelectCommit?.(l.hash)}>
                {runStart[i] && c && <>
                  <span className="blame-hash">{c.hash.slice(0, 7)}</span>
                  <span className="blame-author">{c.author}</span>
                  <span className="blame-date">{new Date(c.authorTime * 1000).toLocaleDateString()}</span>
                  <span className="blame-summary">{c.summary}</span>
                </>}
              </span>
              <span className="blame-ln" style={{ width: `${digits + 1}ch` }}>{i + 1}</span>
              <CodeLine html={html(i)} text={l.text} />
            </div>
          )
        })}
      </div>
    </div>
    </div>
  )
}
