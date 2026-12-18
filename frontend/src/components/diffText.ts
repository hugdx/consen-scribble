import type { DiffHunk, DiffLine, FileDiff } from '../api/types'
import { lineKey } from './lineSelection'

/** Raw lines (with any trailing '\r') of each hunk body, 1:1 with hunk.lines; header lines skipped. */
export function rawHunkLines(diff: FileDiff): string[][] {
  const raw = diff.raw.split('\n')
  let pos = 0
  return diff.hunks.map(h => {
    while (pos < raw.length && !raw[pos].startsWith('@@')) pos++
    const body: string[] = []
    for (let k = 0; k < h.lines.length; k++) body.push(raw[pos + 1 + k] ?? '')
    pos += 1 + h.lines.length
    return body
  })
}

/** For every hunk line: does its raw text end with '\r' (CRLF line ending)? */
export function crFlags(diff: FileDiff): boolean[][] {
  return rawHunkLines(diff).map(ls => ls.map(l => l.endsWith('\r')))
}

export interface Seg { text: string; changed: boolean }

const TOKEN = /[\p{L}\p{N}_]+|\s+|[^\p{L}\p{N}_\s]/gu
const MAX_CELLS = 250_000

function merge(tokens: string[], flags: boolean[]): Seg[] {
  const out: Seg[] = []
  tokens.forEach((t, i) => {
    const last = out[out.length - 1]
    if (last && last.changed === flags[i]) last.text += t
    else out.push({ text: t, changed: flags[i] })
  })
  return out
}

/** Token LCS (words, whitespace runs, single punctuation); adjacent same-flag tokens are merged.
 *  When the token product exceeds 250000 both sides are one changed segment. */
export function wordDiff(oldText: string, newText: string): { old: Seg[]; new: Seg[] } {
  const a = oldText.match(TOKEN) ?? [], b = newText.match(TOKEN) ?? []
  const n = a.length, m = b.length
  if (n === 0 || m === 0 || n * m > MAX_CELLS) {
    return { old: n ? [{ text: oldText, changed: true }] : [], new: m ? [{ text: newText, changed: true }] : [] }
  }
  // dp[i][j] = LCS length of a[i:] and b[j:].
  const dp: Uint32Array[] = Array.from({ length: n + 1 }, () => new Uint32Array(m + 1))
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) {
      dp[i][j] = a[i] === b[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1])
    }
  }
  const fa: boolean[] = new Array(n).fill(false), fb: boolean[] = new Array(m).fill(false)
  let i = 0, j = 0
  while (i < n || j < m) {
    if (i < n && j < m && a[i] === b[j] && dp[i][j] === dp[i + 1][j + 1] + 1) { i++; j++ }
    else if (j >= m || (i < n && dp[i + 1][j] >= dp[i][j + 1])) fa[i++] = true
    else fb[j++] = true
  }
  return { old: merge(a, fa), new: merge(b, fb) }
}

/** Delete/add runs of a hunk as line indexes (noeol lines do not break a run). */
function runs(hunk: DiffHunk): { del: number[]; add: number[] }[] {
  const out: { del: number[]; add: number[] }[] = []
  let cur: { del: number[]; add: number[] } | null = null
  hunk.lines.forEach((l: DiffLine, j) => {
    if (l.kind === 'delete') {
      if (!cur || cur.add.length) { cur = { del: [], add: [] }; out.push(cur) }
      cur.del.push(j)
    } else if (l.kind === 'add') {
      if (!cur) { cur = { del: [], add: [] }; out.push(cur) }
      cur.add.push(j)
    } else if (l.kind !== 'noeol') cur = null
  })
  return out
}

/** Pairs the i-th delete with the i-th add of each run. Key = lineKey of either line, value = its partner's. */
export function pairLines(hunk: DiffHunk, hunkIndex: number): Map<string, string> {
  const map = new Map<string, string>()
  for (const r of runs(hunk)) {
    for (let k = 0; k < Math.min(r.del.length, r.add.length); k++) {
      const d = lineKey(hunkIndex, r.del[k]), a = lineKey(hunkIndex, r.add[k])
      map.set(d, a); map.set(a, d)
    }
  }
  return map
}

export interface SbsCell { key: string; line: DiffLine }
export interface SbsRow { left: SbsCell | null; right: SbsCell | null }

/** Context on both sides; a delete run then an add run become paired rows (extras have the other side null); noeol skipped. */
export function sideBySide(hunk: DiffHunk, hunkIndex: number): SbsRow[] {
  const cell = (j: number): SbsCell => ({ key: lineKey(hunkIndex, j), line: hunk.lines[j] })
  const rows: SbsRow[] = []
  let del: number[] = [], add: number[] = []
  const flush = () => {
    for (let k = 0; k < Math.max(del.length, add.length); k++) {
      rows.push({ left: k < del.length ? cell(del[k]) : null, right: k < add.length ? cell(add[k]) : null })
    }
    del = []; add = []
  }
  hunk.lines.forEach((l, j) => {
    if (l.kind === 'delete') { if (add.length) flush(); del.push(j) }
    else if (l.kind === 'add') add.push(j)
    else if (l.kind === 'context') { flush(); rows.push({ left: cell(j), right: cell(j) }) }
  })
  flush()
  return rows
}

/** Tab -> arrow + tab, space -> middle dot (the tab itself stays so the layout is unchanged). */
export function visibleWhitespace(text: string): string {
  return text.replace(/\t/g, '→\t').replace(/ /g, '·')
}

export interface DiffHit { key: string; flat: number } // flat = index of the line in display order (all hunks)

/** Lines whose text contains query (case-insensitive unless caseSensitive), in display order; [] for an empty query. */
export function findInDiff(diff: FileDiff, query: string, caseSensitive: boolean): DiffHit[] {
  if (!query) return []
  const q = caseSensitive ? query : query.toLowerCase()
  const out: DiffHit[] = []
  let flat = 0
  diff.hunks.forEach((h, i) => h.lines.forEach((l, j) => {
    if ((caseSensitive ? l.text : l.text.toLowerCase()).includes(q)) out.push({ key: lineKey(i, j), flat })
    flat++
  }))
  return out
}

/** First line with newLine === n; else the first line whose newLine is greater; null if none. */
export function rowForNewLine(diff: FileDiff, n: number): DiffHit | null {
  let flat = 0
  let best: DiffHit | null = null, bestLine = Infinity
  for (let i = 0; i < diff.hunks.length; i++) {
    const lines = diff.hunks[i].lines
    for (let j = 0; j < lines.length; j++, flat++) {
      const nl = lines[j].newLine
      if (!nl) continue
      if (nl === n) return { key: lineKey(i, j), flat }
      if (nl > n && nl < bestLine) { best = { key: lineKey(i, j), flat }; bestLine = nl }
    }
  }
  return best
}
