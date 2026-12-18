import { describe, expect, it } from 'vitest'
import { mainlineMax, newestFirst, oldestFirst, rangeHashes } from '../src/features/history/selection'
import type { GraphRow } from '../src/api/types'

const row = (hash: string): GraphRow => ({
  commit: {
    hash, shortHash: hash, parents: [], authorName: '', authorEmail: '', authorDate: 0,
    committer: '', commitDate: 0, subject: '', body: '', refs: [],
  },
  lane: 0, color: 0, edges: [], lanes: 1,
})
// Grid order: newest first.
const rows = ['A', 'B', 'C', 'D'].map(row)

describe('rangeHashes', () => {
  it('anchor above target', () => expect(rangeHashes(rows, 'B', 'D')).toEqual(['B', 'C', 'D']))
  it('anchor below target keeps grid order', () => expect(rangeHashes(rows, 'D', 'B')).toEqual(['B', 'C', 'D']))
  it('unloaded anchor gives the target only', () => expect(rangeHashes(rows, 'X', 'C')).toEqual(['C']))
  it('same row', () => expect(rangeHashes(rows, 'C', 'C')).toEqual(['C']))
})

describe('oldestFirst / newestFirst', () => {
  it('oldest first, regardless of selection order', () => expect(oldestFirst(rows, ['B', 'D', 'A'])).toEqual(['D', 'B', 'A']))
  it('newest first drops unknown hashes', () => expect(newestFirst(rows, ['D', 'A', 'X'])).toEqual(['A', 'D']))
  it('does not mutate the input', () => {
    const h = ['B', 'D']
    oldestFirst(rows, h)
    expect(h).toEqual(['B', 'D'])
  })
})

describe('mainlineMax', () => {
  const c = (n: number) => ({ parents: Array.from({ length: n }, (_, i) => `p${i}`) })
  it('no merge: no mainline', () => expect(mainlineMax([c(1), c(0), c(1)])).toBe(0))
  it('merges only: the smallest parent count', () => expect(mainlineMax([c(3), c(2)])).toBe(2))
  it('one merge only', () => expect(mainlineMax([c(2)])).toBe(2))
  it('mixed merge and non-merge: parent 1 only', () => expect(mainlineMax([c(2), c(1)])).toBe(1))
  it('octopus with a 2-parent merge gives 2', () => expect(mainlineMax([c(4), c(2), c(3)])).toBe(2))
  it('empty', () => expect(mainlineMax([])).toBe(0))
})
