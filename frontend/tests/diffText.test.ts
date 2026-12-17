import { describe, expect, it } from 'vitest'
import type { DiffHunk, DiffLine, FileDiff } from '../src/api/types'
import { crFlags, findInDiff, pairLines, rowForNewLine, rawHunkLines, sideBySide, visibleWhitespace, wordDiff } from '../src/components/diffText'

const L = (kind: DiffLine['kind'], text: string): DiffLine => ({ kind, oldLine: 0, newLine: 0, text })
const hunk = (lines: DiffLine[]): DiffHunk => ({ header: '@@ -1,4 +1,4 @@', oldStart: 1, oldLines: 4, newStart: 1, newLines: 4, lines })

describe('wordDiff', () => {
  it('marks changed words', () => {
    expect(wordDiff('hello world foo', 'hello brave world bar')).toEqual({
      old: [{ text: 'hello world ', changed: false }, { text: 'foo', changed: true }],
      new: [{ text: 'hello ', changed: false }, { text: 'brave ', changed: true }, { text: 'world ', changed: false }, { text: 'bar', changed: true }],
    })
  })
  it('handles equal, empty and unicode input', () => {
    expect(wordDiff('same', 'same')).toEqual({ old: [{ text: 'same', changed: false }], new: [{ text: 'same', changed: false }] })
    expect(wordDiff('', 'x')).toEqual({ old: [], new: [{ text: 'x', changed: true }] })
    expect(wordDiff('é1 a', 'é2 a').old[0]).toEqual({ text: 'é1', changed: true })
  })
  it('does not allocate for an empty side against a huge line', () => {
    const big = Array.from({ length: 100_000 }, (_, i) => `w${i}`).join(' ')
    const t = Date.now()
    expect(wordDiff('', big)).toEqual({ old: [], new: [{ text: big, changed: true }] })
    expect(wordDiff(big, '')).toEqual({ old: [{ text: big, changed: true }], new: [] })
    expect(Date.now() - t).toBeLessThan(200)
  })
  it('falls back to one changed segment for huge inputs', () => {
    const a = Array.from({ length: 600 }, (_, i) => `a${i}`).join(' ')
    const b = Array.from({ length: 600 }, (_, i) => `b${i}`).join(' ')
    expect(wordDiff(a, b)).toEqual({ old: [{ text: a, changed: true }], new: [{ text: b, changed: true }] })
  })
})

describe('pairLines / sideBySide', () => {
  const h = hunk([L('context', 'a'), L('delete', 'b'), L('delete', 'c'), L('add', 'B'), L('context', 'd'), L('add', 'e')])
  it('pairs the i-th delete with the i-th add', () => {
    expect(pairLines(h, 0)).toEqual(new Map([['0:1', '0:3'], ['0:3', '0:1']]))
  })
  it('builds rows', () => {
    const rows = sideBySide(h, 0).map(r => [r.left?.line.text ?? null, r.right?.line.text ?? null])
    expect(rows).toEqual([['a', 'a'], ['b', 'B'], ['c', null], ['d', 'd'], [null, 'e']])
    expect(sideBySide(h, 0)[1].left?.key).toBe('0:1')
    expect(sideBySide(h, 0)[1].right?.key).toBe('0:3')
  })
  it('skips noeol lines', () => {
    expect(sideBySide(hunk([L('delete', 'x'), L('noeol', 'No newline'), L('add', 'y')]), 0).length).toBe(1)
  })
})

describe('visibleWhitespace', () => {
  it('marks tabs and spaces', () => { expect(visibleWhitespace('a\tb  c')).toBe('a→\tb··c') })
})

describe('raw lines', () => {
  const diff: FileDiff = {
    path: 'x', oldPath: 'x', state: 'modified', binary: false,
    raw: 'diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n a\r\n-b\r\n+B\n',
    hunks: [hunk([L('context', 'a'), L('delete', 'b'), L('add', 'B')])],
  }
  it('extracts raw lines and CR flags', () => {
    expect(rawHunkLines(diff)).toEqual([[' a\r', '-b\r', '+B']])
    expect(crFlags(diff)).toEqual([[true, true, false]])
  })
})

describe('find and go to line', () => {
  const N = (kind: DiffLine['kind'], text: string, newLine: number): DiffLine => ({ kind, oldLine: 0, newLine, text })
  const d: FileDiff = {
    path: 'x', oldPath: 'x', state: 'modified', binary: false, raw: '',
    hunks: [
      hunk([N('context', 'Foo', 1), N('delete', 'bar', 0), N('add', 'Bar baz', 2)]),
      hunk([N('context', 'foo', 10), N('add', 'x', 11)]),
    ],
  }
  it('finds lines containing the query', () => {
    const ci = findInDiff(d, 'foo', false)
    expect(ci.map(h => h.key)).toEqual(['0:0', '1:0'])
    expect(ci.map(h => h.flat)).toEqual([0, 3])
    expect(findInDiff(d, 'foo', true).map(h => h.key)).toEqual(['1:0'])
    expect(findInDiff(d, '', false)).toEqual([])
  })
  it('finds the row for a new-file line number', () => {
    expect(rowForNewLine(d, 2)).toEqual({ key: '0:2', flat: 2 })
    expect(rowForNewLine(d, 5)).toEqual({ key: '1:0', flat: 3 })
    expect(rowForNewLine(d, 99)).toBeNull()
  })
})
