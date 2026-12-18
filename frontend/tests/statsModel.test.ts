import { describe, expect, it } from 'vitest'
import type { ImpactAuthor, ImpactData } from '../src/api/types'
import { bucketLabel, compactNumber, foldTop, niceTicks, stackSeries } from '../src/features/stats/statsModel'

const author = (n: number, points: ImpactAuthor['points'] = []): ImpactAuthor =>
  ({ name: `A${n}`, email: `a${n}@x`, commits: n, added: 0, deleted: 0, points })
const data = (n: number, points: ImpactAuthor['points'] = []): ImpactData =>
  ({ buckets: [100, 200, 300], authors: Array.from({ length: n }, (_, i) => author(i + 1, i === 0 ? points : [])), commits: 0, truncated: false })

describe('foldTop', () => {
  const sum = (xs: number[]) => xs.reduce((a, b) => a + b, 0)
  it('merges everything past max-1 into one item', () => {
    const out = foldTop([10, 9, 8, 7, 6, 5, 4, 3, 2, 1], 8, rest => sum(rest))
    expect(out).toHaveLength(8)
    expect(out.slice(0, 7)).toEqual([10, 9, 8, 7, 6, 5, 4])
    expect(out[7]).toBe(6) // 3 + 2 + 1
  })
  it('passes the merged tail to merge', () => {
    let seen: number[] = []
    foldTop([5, 4, 3, 2, 1, 0], 4, rest => { seen = rest; return 0 })
    expect(seen).toEqual([2, 1, 0])
  })
  it('leaves a list that fits unchanged', () => {
    const l = [3, 2, 1, 0, 0]
    expect(foldTop(l, 8, rest => sum(rest))).toEqual(l)
    expect(foldTop([1, 2], 2, rest => sum(rest))).toEqual([1, 2])
  })
})

describe('stackSeries', () => {
  it('folds 9 authors into 7 + Other with one value per bucket', () => {
    const s = stackSeries(data(9), 'commits')
    expect(s).toHaveLength(8)
    expect(s.map(x => x.slot)).toEqual([1, 2, 3, 4, 5, 6, 7, 0])
    expect(s[7].key).toBe('other')
    expect(s[7].label).toBe('Other')
    for (const x of s) expect(x.values).toHaveLength(3)
  })
  it('keeps 8 authors as they are', () => {
    const s = stackSeries(data(8), 'commits')
    expect(s.map(x => x.slot)).toEqual([1, 2, 3, 4, 5, 6, 7, 8])
  })
  it('treats a bucket missing from the points as 0 and sums lines as added + deleted', () => {
    const points = [{ bucket: 1, commits: 2, added: 5, deleted: 3 }]
    const d = data(1, points)
    expect(stackSeries(d, 'commits')[0].values).toEqual([0, 2, 0])
    expect(stackSeries(d, 'lines')[0].values).toEqual([0, 8, 0])
  })
  it('sums the folded authors into Other', () => {
    const d = data(9)
    d.authors[7].points = [{ bucket: 0, commits: 1, added: 1, deleted: 1 }]
    d.authors[8].points = [{ bucket: 0, commits: 2, added: 4, deleted: 0 }]
    expect(stackSeries(d, 'commits')[7].values).toEqual([3, 0, 0])
    expect(stackSeries(d, 'lines')[7].values).toEqual([6, 0, 0])
  })
  it('keeps an author on the same slot when the metric changes', () => {
    const d = data(9)
    const a = stackSeries(d, 'commits'), b = stackSeries(d, 'lines')
    expect(a.map(x => [x.key, x.slot])).toEqual(b.map(x => [x.key, x.slot]))
  })
  it('reads the backend contract: point.bucket is an index into buckets', () => {
    const d: ImpactData = {
      buckets: [1767571200, 1768176000, 1768780800], commits: 3, truncated: false,
      authors: [{ name: 'Ann', email: 'a@x', commits: 3, added: 6, deleted: 0, points: [
        { bucket: 0, commits: 1, added: 2, deleted: 0 }, { bucket: 2, commits: 2, added: 4, deleted: 0 },
      ] }],
    }
    expect(stackSeries(d, 'commits')[0].values).toEqual([1, 0, 2])
    expect(stackSeries(d, 'lines')[0].values).toEqual([2, 0, 4])
  })
  it('ignores an out-of-range or fractional index', () => {
    const d = data(1, [{ bucket: 3, commits: 1, added: 0, deleted: 0 }, { bucket: -1, commits: 1, added: 0, deleted: 0 }, { bucket: 0.5, commits: 1, added: 0, deleted: 0 }])
    expect(stackSeries(d, 'commits')[0].values).toEqual([0, 0, 0])
  })
  it('an empty impact has no series', () => {
    expect(stackSeries({ buckets: [], authors: [], commits: 0, truncated: false }, 'commits')).toEqual([])
  })
})

describe('niceTicks', () => {
  it('rounds the step up within 1, 2, 2.5, 5 x 10^k', () => {
    expect(niceTicks(97)).toEqual([0, 25, 50, 75, 100])
    expect(niceTicks(7)).toEqual([0, 2, 4, 6, 8])
    expect(niceTicks(1000)).toEqual([0, 250, 500, 750, 1000])
    expect(niceTicks(0.3)).toEqual([0, 0.1, 0.2, 0.3])
  })
  it('handles zero and negatives', () => {
    expect(niceTicks(0)).toEqual([0])
    expect(niceTicks(-5)).toEqual([0])
  })
  it('honours count', () => {
    expect(niceTicks(100, 5)).toEqual([0, 20, 40, 60, 80, 100])
  })
  it('keeps whole numbers for counts', () => {
    expect(niceTicks(1, 4, true)).toEqual([0, 1])
    expect(niceTicks(10, 4, true)).toEqual([0, 5, 10])
  })
  it('does not leak float noise', () => {
    for (const t of niceTicks(0.7)) expect(String(t).length).toBeLessThan(6)
  })
})

describe('bucketLabel', () => {
  it('labels in UTC', () => {
    const u = Date.UTC(2026, 0, 5) / 1000
    expect(bucketLabel(u, 'week')).toBe('2026-01-05')
    expect(bucketLabel(u, 'month')).toBe('2026-01')
    expect(bucketLabel(Date.UTC(2026, 11, 31, 23, 59) / 1000, 'month')).toBe('2026-12')
  })
})

describe('compactNumber', () => {
  it('is full under 10,000 and compact from there', () => {
    expect(compactNumber(0)).toBe('0')
    expect(compactNumber(9999)).toBe('9,999')
    expect(compactNumber(10000)).toBe('10K')
    expect(compactNumber(12500)).toBe('12.5K')
    expect(compactNumber(2000000)).toBe('2M')
  })
})
