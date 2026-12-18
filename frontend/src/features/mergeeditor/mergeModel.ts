// Pure model of the 3-way merge editor: per-conflict choices, the result text
// and navigation. Chunk sides are byte exact (see backend git.MergeChunk), so
// nothing here normalises line endings or adds/drops a final newline, apart
// from the EOL that joins two sides or precedes a marker line.
import type { MergeChunk } from '../../api/types'

export type Choice = 'local' | 'remote' | 'base' | 'localRemote' | 'remoteLocal' | 'manual'
export interface Resolution { choice: Choice; text: string } // text is used only for 'manual'
export interface MergeState { chunks: MergeChunk[]; res: Record<number, Resolution> }

export function initMerge(chunks: MergeChunk[]): MergeState {
  return { chunks, res: {} }
}

export function conflictIndexes(s: MergeState): number[] {
  const out: number[] = []
  s.chunks.forEach((c, i) => { if (c.conflict) out.push(i) })
  return out
}

export function unresolvedCount(s: MergeState): number {
  return conflictIndexes(s).filter(i => !s.res[i]).length
}

function countEol(text: string): { crlf: number; lf: number } {
  let crlf = 0, lf = 0
  for (let i = text.indexOf('\n'); i >= 0; i = text.indexOf('\n', i + 1)) {
    if (i > 0 && text[i - 1] === '\r') crlf++
    else lf++
  }
  return { crlf, lf }
}

// Majority of line ends over every chunk and side; '\n' on a tie or none.
export function detectEol(chunks: MergeChunk[]): '\n' | '\r\n' {
  let crlf = 0, lf = 0
  for (const c of chunks) {
    for (const t of [c.text, c.local, c.base, c.remote]) {
      const n = countEol(t)
      crlf += n.crlf
      lf += n.lf
    }
  }
  return crlf > lf ? '\r\n' : '\n'
}

export function joinBoth(a: string, b: string, eol: string): string {
  return a !== '' && b !== '' && !a.endsWith('\n') ? a + eol + b : a + b
}

export function chunkResult(c: MergeChunk, r: Resolution | undefined, eol: string): string | null {
  if (!c.conflict) return c.text
  if (!r) return null
  switch (r.choice) {
    case 'local': return c.local
    case 'remote': return c.remote
    case 'base': return c.base
    case 'localRemote': return joinBoth(c.local, c.remote, eol)
    case 'remoteLocal': return joinBoth(c.remote, c.local, eol)
    case 'manual': return r.text
  }
}

const isConflict = (s: MergeState, i: number) => Number.isInteger(i) && i >= 0 && i < s.chunks.length && s.chunks[i].conflict

function withRes(s: MergeState, index: number, r: Resolution): MergeState {
  return { ...s, res: { ...s.res, [index]: r } }
}

export function choose(s: MergeState, index: number, choice: Exclude<Choice, 'manual'>): MergeState {
  return isConflict(s, index) ? withRes(s, index, { choice, text: '' }) : s
}

export function editChunk(s: MergeState, index: number, text: string): MergeState {
  return isConflict(s, index) ? withRes(s, index, { choice: 'manual', text }) : s
}

export function resetChunk(s: MergeState, index: number): MergeState {
  if (!isConflict(s, index) || !s.res[index]) return s
  const { [index]: _gone, ...rest } = s.res
  return { ...s, res: rest }
}

export function chooseAllUnresolved(s: MergeState, choice: 'local' | 'remote'): MergeState {
  const res = { ...s.res }
  for (const i of conflictIndexes(s)) if (!res[i]) res[i] = { choice, text: '' }
  return { ...s, res }
}

// An unresolved conflict is written as standard diff3 markers (7 characters),
// so a partly resolved file is still recognised as conflicted by git.
function markers(c: MergeChunk, eol: string): string {
  const side = (t: string) => (t === '' || t.endsWith('\n') ? t : t + eol)
  return `<<<<<<< local${eol}${side(c.local)}||||||| base${eol}${side(c.base)}=======${eol}${side(c.remote)}>>>>>>> remote${eol}`
}

export function resultText(s: MergeState): string {
  const eol = detectEol(s.chunks)
  return s.chunks.map((c, i) => chunkResult(c, s.res[i], eol) ?? markers(c, eol)).join('')
}

// Next conflict from `from` (exclusive, `from` itself is tried last), wrapping.
export function nextConflict(s: MergeState, from: number, dir: 1 | -1, unresolvedOnly: boolean): number | null {
  const n = s.chunks.length
  for (let step = 1; step <= n; step++) {
    const i = (((from + dir * step) % n) + n) % n
    if (s.chunks[i].conflict && (!unresolvedOnly || !s.res[i])) return i
  }
  return null
}

export function isDirty(s: MergeState): boolean {
  return Object.keys(s.res).length > 0
}

// Splits text into lines (without line ends) and hides the middle when at
// least 2 lines would be hidden. `position` says which neighbours are conflicts.
export function collapseText(text: string, ctx: number, position: 'before' | 'after' | 'between' | 'all'): { head: string[]; hidden: number; tail: string[] } {
  const lines = text === '' ? [] : text.split(/\r?\n/)
  if (lines.length > 0 && lines[lines.length - 1] === '') lines.pop()
  const keepHead = position === 'before' ? 0 : ctx
  const keepTail = position === 'after' ? 0 : ctx
  const hidden = lines.length - keepHead - keepTail
  if (hidden < 2) return { head: lines, hidden: 0, tail: [] }
  return { head: lines.slice(0, keepHead), hidden, tail: lines.slice(lines.length - keepTail) }
}
