import { useRef, useState } from 'react'

/** A pane size in px, persisted in localStorage under `key`. */
export function useSplitSize(key: string, initial: number): [number, (n: number) => void, number] {
  const [size, setSize] = useState(() => {
    const v = Number(localStorage.getItem(key))
    return Number.isFinite(v) && v > 0 ? v : initial
  })
  return [size, n => { setSize(n); localStorage.setItem(key, String(Math.round(n))) }, initial]
}

/**
 * Draggable divider between two panes of a flex container. It resizes the pane
 * next to it: the one before it, or with `after` the one after it.
 * `dir="col"` is a vertical bar that changes a width; `dir="row"` a horizontal
 * bar that changes a height. Double-click restores `initial`.
 */
export function Splitter({ dir, size, onChange, initial, min = 120, minRest = 160, after = false }: {
  dir: 'col' | 'row'
  size: number
  onChange: (n: number) => void
  initial?: number
  /** Smallest size of the resized pane. */
  min?: number
  /** Space always left for the other pane(s) of the container. */
  minRest?: number
  after?: boolean
}) {
  const drag = useRef<{ start: number; size: number; max: number } | null>(null)
  const [active, setActive] = useState(false)
  const pos = (e: React.PointerEvent) => (dir === 'col' ? e.clientX : e.clientY)

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    e.preventDefault()
    const parent = e.currentTarget.parentElement!.getBoundingClientRect()
    const total = dir === 'col' ? parent.width : parent.height
    drag.current = { start: pos(e), size, max: Math.max(min, total - minRest) }
    e.currentTarget.setPointerCapture(e.pointerId)
    setActive(true)
  }
  const onPointerMove = (e: React.PointerEvent) => {
    const d = drag.current
    if (!d) return
    const delta = (pos(e) - d.start) * (after ? -1 : 1)
    onChange(Math.min(d.max, Math.max(min, d.size + delta)))
  }
  const end = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!drag.current) return
    drag.current = null
    setActive(false)
    e.currentTarget.releasePointerCapture(e.pointerId)
  }

  return (
    <div className={`splitter splitter-${dir}${active ? ' active' : ''}`} role="separator"
         aria-orientation={dir === 'col' ? 'vertical' : 'horizontal'} aria-valuenow={Math.round(size)}
         onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={end} onPointerCancel={end}
         onDoubleClick={() => initial !== undefined && onChange(initial)} />
  )
}
