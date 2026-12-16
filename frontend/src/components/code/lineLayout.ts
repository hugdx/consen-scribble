import { useEffect, useLayoutEffect, useMemo, useState, type RefObject } from 'react'

/** Display width of a line in characters (tabs counted as tabSize). */
export function lineWidth(l: string, tab: number): number {
  let w = l.length
  for (let i = l.indexOf('\t'); i >= 0; i = l.indexOf('\t', i + 1)) w += tab - 1
  return w
}

const charWidths = new Map<string, number>()

/** Width of one monospace character in the scroller's font. */
function measureChar(el: HTMLElement): number {
  const font = getComputedStyle(el).font
  const hit = charWidths.get(font)
  if (hit) return hit
  const probe = document.createElement('span')
  probe.style.cssText = 'position:absolute;visibility:hidden;white-space:pre;font:inherit'
  probe.textContent = 'M'.repeat(200)
  el.appendChild(probe)
  const w = probe.getBoundingClientRect().width / 200 || 8
  probe.remove()
  charWidths.set(font, w)
  return w
}

export interface LineLayout {
  /** Height of all lines, in px. */
  total: number
  top: (i: number) => number
  height: (i: number) => number
  /** Lines intersecting [y, y + h), with `overscan` extra lines on both sides. */
  range: (y: number, h: number, overscan: number) => [number, number]
  /** Longest line in characters (for the horizontal scroll width when not wrapping). */
  maxWidth: number
}

/**
 * Positions of the lines of a virtualized code view. Without wrapping every
 * line is one row. With wrapping a line takes ceil(width / columns) rows:
 * the text breaks at any character (word-break: break-all) in a monospace
 * font, so the count is exact enough to place lines without measuring them,
 * and only the lines on screen are rendered even with tens of thousands.
 *
 * The text column's left edge is measured from the first rendered
 * `.code-text` element (gutters differ between views).
 */
export function useLineLayout(lines: string[], { wrap, rowH, tabSize, scroller }: {
  wrap: boolean; rowH: number; tabSize: number; scroller: RefObject<HTMLElement | null>
}): LineLayout {
  const [box, setBox] = useState({ width: 0, textLeft: 0, charW: 8 })

  const measure = () => {
    const el = scroller.current
    if (!el) return
    const text = el.querySelector<HTMLElement>('.code-text')
    const row = text?.parentElement
    const textLeft = text && row ? text.getBoundingClientRect().left - row.getBoundingClientRect().left : 0
    const next = { width: el.clientWidth, textLeft, charW: measureChar(el) }
    setBox(b => (b.width === next.width && Math.abs(b.textLeft - next.textLeft) < 0.5 && b.charW === next.charW ? b : next))
  }
  useEffect(() => {
    const el = scroller.current
    if (!el || !wrap) return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [wrap, lines]) // eslint-disable-line react-hooks/exhaustive-deps -- the scroller may mount with the text
  // The gutter width changes with the number of lines: re-measure after rendering.
  useLayoutEffect(() => { if (wrap) measure() })

  const widths = useMemo(() => lines.map(l => lineWidth(l, tabSize)), [lines, tabSize])
  const maxWidth = useMemo(() => widths.reduce((m, w) => Math.max(m, w), 0), [widths])

  const offsets = useMemo(() => {
    if (!wrap || box.width === 0) return null
    // 16px: the text's horizontal padding.
    const cols = Math.max(10, Math.floor((box.width - box.textLeft - 16) / box.charW))
    const off = new Float64Array(widths.length + 1)
    for (let i = 0; i < widths.length; i++) off[i + 1] = off[i] + Math.max(1, Math.ceil(widths[i] / cols)) * rowH
    return off
  }, [wrap, box, widths, rowH])

  return useMemo<LineLayout>(() => {
    const n = lines.length
    if (!offsets) {
      return {
        total: n * rowH, maxWidth,
        top: i => i * rowH, height: () => rowH,
        range: (y, h, o) => [Math.max(0, Math.floor(y / rowH) - o), Math.min(n, Math.ceil((y + h) / rowH) + o)],
      }
    }
    const at = (y: number) => { // last line whose top <= y
      let lo = 0, hi = n - 1
      while (lo < hi) { const mid = (lo + hi + 1) >> 1; if (offsets[mid] <= y) lo = mid; else hi = mid - 1 }
      return lo
    }
    return {
      total: offsets[n], maxWidth,
      top: i => offsets[i], height: i => offsets[i + 1] - offsets[i],
      range: (y, h, o) => [Math.max(0, at(y) - o), Math.min(n, at(y + h) + 1 + o)],
    }
  }, [offsets, lines.length, rowH, maxWidth])
}
