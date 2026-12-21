import { describe, expect, it } from 'vitest'
import { blockAt, blockOffsets, blockOfRow, blockRange, buildBlocks } from '../src/components/diffBlocks'

describe('buildBlocks', () => {
  it('cuts hunks into blocks that never span two hunks', () => {
    expect(buildBlocks([120, 3], 50)).toEqual([
      { hunk: 0, from: 0, to: 50 }, { hunk: 0, from: 50, to: 100 }, { hunk: 0, from: 100, to: 120 },
      { hunk: 1, from: 0, to: 3 },
    ])
  })
  it('makes no empty block at an exact multiple, and keeps the header of an empty hunk', () => {
    expect(buildBlocks([100, 0], 50)).toEqual([
      { hunk: 0, from: 0, to: 50 }, { hunk: 0, from: 50, to: 100 }, { hunk: 1, from: 0, to: 0 },
    ])
    expect(buildBlocks([])).toEqual([])
  })
})

describe('block positions', () => {
  const off = blockOffsets([100, 50, 200])
  it('sums heights', () => { expect([...off]).toEqual([0, 100, 150, 350]) })
  it('finds the block at a position, clamped at both ends', () => {
    expect([-10, 0, 99, 100, 149, 150, 999].map(y => blockAt(off, y))).toEqual([0, 0, 0, 1, 1, 2, 2])
  })
  it('covers the viewport plus the margin', () => {
    expect(blockRange(off, 110, 20, 0)).toEqual([1, 2])
    expect(blockRange(off, 110, 20, 20)).toEqual([0, 3])
    expect(blockRange(blockOffsets([]), 0, 500, 100)).toEqual([0, 0])
  })
  it('renders a small part of a 20k-line diff at any position', () => {
    const blocks = buildBlocks([20000]), o = blockOffsets(blocks.map(() => 950))
    for (const y of [0, 190000, 379000]) {
      const [a, b] = blockRange(o, y, 800, 600)
      expect(b - a).toBeLessThanOrEqual(4)
    }
  })
  it('finds the block of a row', () => {
    const blocks = buildBlocks([120, 3], 50)
    expect(blockOfRow(blocks, 0, 99)).toBe(1)
    expect(blockOfRow(blocks, 1, 2)).toBe(3)
    expect(blockOfRow(blocks, 1, 3)).toBe(-1)
  })
})
