import { useEffect, useMemo, useRef, useState } from 'react'
import { useSettings } from '../../state/settings'
import { codeRowHeight } from '../../state/themePalette'
import { useHighlight, useHighlightLang } from './useHighlight'
import { useLineLayout } from './lineLayout'
import { useSelectAll } from './useSelectAll'
import { DiffWrapToggle, useDiffWrap } from '../DiffView'
import './code.css'

export const CODE_ROW_H = 20
const OVERSCAN = 30

/** Lines of a text, without the empty line after a final newline. */
export function splitLines(text: string): string[] {
  const body = text.endsWith('\n') ? text.slice(0, -1) : text
  return body.split('\n')
}

/** One line of code: highlighted HTML (escaped by highlight.js) or plain text. */
export function CodeLine({ html, text }: { html: string | null; text: string }) {
  return html !== null
    ? <span className="code-text hljs" dangerouslySetInnerHTML={{ __html: html || ' ' }} />
    : <span className="code-text">{text || ' '}</span>
}

/**
 * Read-only file content with line numbers. Only the lines on screen are in
 * the DOM, so files of any length scroll smoothly; syntax highlighting and
 * line wrapping follow the Settings (language from `path`).
 */
export function CodeView({ text, path = '' }: { text: string; path?: string }) {
  const { tabSize, codeFontSize } = useSettings()
  const rowH = codeRowHeight(codeFontSize, CODE_ROW_H)
  const [wrap] = useDiffWrap()
  const lines = useMemo(() => splitLines(text), [text])
  const lang = useHighlightLang(path, lines)
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(400)
  const scroller = useRef<HTMLDivElement>(null)
  const layout = useLineLayout(lines, { wrap, rowH, tabSize, scroller })

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [])
  // A new text starts at the top.
  useEffect(() => { if (scroller.current) { scroller.current.scrollTop = 0; setScrollTop(0) } }, [text])

  const digits = String(lines.length).length
  const [first, last] = layout.range(scrollTop, viewH, OVERSCAN)
  const html = useHighlight(lines, lang, [first, last])
  const sel = useSelectAll(() => text, text)

  return (
    <div className="code-host">
      {/* Above the scroll area, not over it: overlay scrollbars (GTK) grow under the pointer near the edge. */}
      <div className="code-bar">
        <span className="code-bar-title" title={path}>{path}</span>
        <DiffWrapToggle />
      </div>
      <div className={`code-view${wrap ? ' wrap' : ''}${sel.className}`} {...sel.props} style={{ lineHeight: `${rowH}px` }} ref={scroller} onScroll={e => setScrollTop(e.currentTarget.scrollTop)}>
        <div className="code-sizer" style={{ height: layout.total, minWidth: wrap ? undefined : `calc(${layout.maxWidth + digits + 3}ch + 24px)` }}>
          {lines.slice(first, last).map((l, k) => {
            const i = first + k
            return (
              <div key={i} className="code-row" style={{ top: layout.top(i), height: layout.height(i) }}>
                <span className="code-ln" style={{ width: `calc(${digits}ch + 14px)` }}>{i + 1}</span>
                <CodeLine html={html(i)} text={l} />
              </div>
            )
          })}
        </div>
      </div>
    </div>
  )
}
