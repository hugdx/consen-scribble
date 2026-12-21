import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react'
import { blockOffsets, blockRange, type DiffBlock } from './diffBlocks'

/** Rendered beyond the viewport on both sides, in px. */
const MARGIN = 600

/**
 * Which blocks of a diff are in the DOM. `root` is the scroll container and
 * `body` its child holding the blocks; every rendered block carries
 * `data-block={index}`.
 *
 * Rendered blocks are measured. When one above the viewport turns out taller
 * or shorter than assumed, the scroll position moves with it, so the text on
 * screen stays put (the browser's own scroll anchoring is off for `.diff`:
 * WebKit has none).
 */
export function useDiffWindow({ root, body, blocks, estimate, mounted }: {
  root: RefObject<HTMLElement | null>; body: RefObject<HTMLElement | null>
  blocks: DiffBlock[]
  /** Height assumed for a block until it is measured; a new function drops all measured heights. */
  estimate: (b: DiffBlock) => number
  /** Whether root and body are in the DOM (a diff without lines renders neither). */
  mounted: boolean
}) {
  const heights = useMemo(() => Float64Array.from(blocks, estimate), [blocks, estimate])
  const [version, setVersion] = useState(0) // bumped when measured heights changed
  // eslint-disable-next-line react-hooks/exhaustive-deps -- heights is updated in place
  const offsets = useMemo(() => blockOffsets(heights), [heights, version])
  const live = useRef(offsets)
  live.current = offsets
  const [view, setView] = useState({ y: 0, h: 800 })

  /** Scroll position relative to the first block (the find bar sits above it). */
  const readY = useCallback(() => {
    const r = root.current, b = body.current
    return r && b ? r.getBoundingClientRect().top - b.getBoundingClientRect().top : 0
  }, [root, body])

  const sync = useCallback(() => {
    const el = root.current
    if (!el) return
    const y = readY(), h = el.clientHeight
    setView(v => (v.y === y && v.h === h ? v : { y, h }))
  }, [root, readY])

  useEffect(() => {
    const el = root.current
    if (!mounted || !el) return
    el.addEventListener('scroll', sync, { passive: true })
    // A new width re-wraps the lines: measure again even when the height is the same.
    const ro = new ResizeObserver(() => { sync(); setVersion(n => n + 1) })
    ro.observe(el)
    return () => { el.removeEventListener('scroll', sync); ro.disconnect() }
  }, [mounted, root, sync])

  let [first, last] = blockRange(offsets, view.y, view.h, MARGIN)
  // A text selection keeps its blocks, so that dragging it past the rendered part still copies everything.
  const sel = mounted ? window.getSelection() : null
  if (sel && !sel.isCollapsed) {
    for (const node of [sel.anchorNode, sel.focusNode]) {
      const el = node instanceof Element ? node : node?.parentElement
      const block = el?.closest<HTMLElement>('[data-block]')
      if (!block || !body.current?.contains(block)) continue
      const i = Number(block.dataset.block)
      if (i < blocks.length) { first = Math.min(first, i); last = Math.max(last, i + 1) }
    }
  }

  useLayoutEffect(() => {
    const el = root.current, b = body.current
    if (!el || !b) return
    const y = readY()
    let shift = 0, changed = false
    b.querySelectorAll<HTMLElement>(':scope > [data-block]').forEach(node => {
      const i = Number(node.dataset.block), h = node.getBoundingClientRect().height
      if (h === 0 || Math.abs(h - heights[i]) < 0.5) return // 0: the view is hidden
      if (live.current[i + 1] <= y) shift += h - heights[i]
      heights[i] = h
      changed = true
    })
    if (!changed) return
    if (Math.abs(shift) >= 0.5) el.scrollTop += shift
    setVersion(n => n + 1)
  })
  // The content may have become shorter than the old scroll position.
  useLayoutEffect(sync, [offsets, mounted, sync])

  /** Scrolls roughly to a fraction of a block, so that it gets rendered. */
  const scrollToBlock = (i: number, fraction: number) => {
    const el = root.current
    if (!el || i < 0) return
    const o = live.current
    el.scrollTop += o[i] + (o[i + 1] - o[i]) * fraction - el.clientHeight / 2 - readY()
    sync()
  }

  return { first, last, before: offsets[first] ?? 0, after: offsets[blocks.length] - (offsets[last] ?? 0), scrollToBlock }
}
