/**
 * Layout model of a virtualized diff: the rows of every hunk are cut into
 * blocks, and only the blocks near the viewport are in the DOM. Block heights
 * start as estimates and are replaced by measured ones (see useDiffWindow).
 */
export interface DiffBlock {
  hunk: number
  /** Display rows [from, to) of the hunk. The first block of a hunk also holds its header. */
  from: number
  to: number
}

export const BLOCK_ROWS = 50

/** Cuts hunks with the given display-row counts into blocks; an empty hunk keeps one block for its header. */
export function buildBlocks(rowCounts: number[], size = BLOCK_ROWS): DiffBlock[] {
  const out: DiffBlock[] = []
  rowCounts.forEach((n, hunk) => {
    let from = 0
    do { out.push({ hunk, from, to: Math.min(n, from + size) }); from += size } while (from < n)
  })
  return out
}

/** Top of every block, plus the total height as the last entry. */
export function blockOffsets(heights: ArrayLike<number>): Float64Array {
  const off = new Float64Array(heights.length + 1)
  for (let i = 0; i < heights.length; i++) off[i + 1] = off[i] + heights[i]
  return off
}

/** Index of the last block whose top is <= y (clamped to the list). */
export function blockAt(offsets: Float64Array, y: number): number {
  let lo = 0, hi = Math.max(0, offsets.length - 2)
  while (lo < hi) { const mid = (lo + hi + 1) >> 1; if (offsets[mid] <= y) lo = mid; else hi = mid - 1 }
  return lo
}

/** Blocks [first, last) that intersect [y, y + h) extended by `margin` px on both sides. */
export function blockRange(offsets: Float64Array, y: number, h: number, margin: number): [number, number] {
  if (offsets.length < 2) return [0, 0]
  return [blockAt(offsets, y - margin), blockAt(offsets, y + h + margin) + 1]
}

/** Index of the block showing a display row of a hunk, -1 when there is none. */
export function blockOfRow(blocks: DiffBlock[], hunk: number, row: number): number {
  return blocks.findIndex(b => b.hunk === hunk && row >= b.from && row < b.to)
}
