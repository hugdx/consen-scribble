import type { ImpactData } from '../../api/types'

/** A chart shows at most this many series (top 7 + Other). */
export const MAX_SERIES = 8

export interface Series {
  key: string
  label: string
  /** Colour slot 1..8 (`--series-<slot>`); 0 = Other (`--series-other`). */
  slot: number
  values: number[]
}

/** Whole number with thousands separators, always en-US so the UI and the charts agree. */
export const full = (n: number): string => n.toLocaleString('en-US')

/** Keeps the first max-1 items and merges the rest into one when the list is longer than max. The list must already be ordered. */
export function foldTop<T>(list: T[], max: number, merge: (rest: T[]) => T): T[] {
  if (list.length <= max) return list
  return [...list.slice(0, max - 1), merge(list.slice(max - 1))]
}

/**
 * One series per author for the stacked area: the first 7 of `d.authors` (the backend order) plus `Other`.
 * The slot is the author's position in `d.authors`, so a colour never changes with the metric or a filter.
 */
export function stackSeries(d: ImpactData, metric: 'commits' | 'lines'): Series[] {
  const pick = (p: { commits: number; added: number; deleted: number }) => (metric === 'commits' ? p.commits : p.added + p.deleted)
  const valuesOf = (authors: ImpactData['authors']): number[] => {
    const out = d.buckets.map(() => 0)
    for (const a of authors) for (const p of a.points) {
      const i = p.bucket // index into d.buckets, not a timestamp
      if (Number.isInteger(i) && i >= 0 && i < out.length) out[i] += pick(p)
    }
    return out
  }
  const entries: Series[] = d.authors.map((a, i) => ({
    key: `${a.name} <${a.email}>`, label: a.name, slot: i + 1, values: valuesOf([a]),
  }))
  if (entries.length <= MAX_SERIES) return entries
  const head = entries.slice(0, MAX_SERIES - 1)
  const other: Series = { key: 'other', label: 'Other', slot: 0, values: valuesOf(d.authors.slice(MAX_SERIES - 1)) }
  return [...head, other]
}

const round = (n: number) => Math.round(n * 1e9) / 1e9

/**
 * Axis ticks from 0 up to the first multiple of the step that covers max. The step is rounded up
 * within {1, 2, 2.5, 5} x 10^k. `integer` keeps counts whole (step >= 1, no 2.5).
 */
export function niceTicks(max: number, count = 4, integer = false): number[] {
  if (!(max > 0) || !Number.isFinite(max)) return [0]
  const raw = max / count
  const mag = Math.pow(10, Math.floor(Math.log10(raw)))
  let step = mag * 10
  for (const m of [1, 2, 2.5, 5]) {
    const s = round(m * mag)
    if (integer && (s < 1 || !Number.isInteger(s))) continue
    if (s >= raw) { step = s; break }
  }
  if (integer && step < 1) step = 1
  const n = Math.ceil(round(max / step))
  return Array.from({ length: n + 1 }, (_, i) => round(i * step))
}

const two = (n: number) => String(n).padStart(2, '0')

/** UTC label of a bucket start: `YYYY-MM-DD` for weeks, `YYYY-MM` for months. */
export function bucketLabel(unix: number, bucket: 'week' | 'month'): string {
  const d = new Date(unix * 1000)
  const ym = `${d.getUTCFullYear()}-${two(d.getUTCMonth() + 1)}`
  return bucket === 'month' ? ym : `${ym}-${two(d.getUTCDate())}`
}

/** Full under 10,000 (9,999), compact from there (10K, 12.5K, 2M). */
export function compactNumber(n: number): string {
  const abs = Math.abs(n)
  if (abs < 10000) return full(n)
  const [div, suffix] = abs >= 1e9 ? [1e9, 'B'] : abs >= 1e6 ? [1e6, 'M'] : [1e3, 'K']
  return `${parseFloat((n / div).toFixed(1))}${suffix}`
}
