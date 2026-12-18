import type { DiffHunk, FileDiff } from '../../api'
import { lineKey } from '../../components/lineSelection'

/** Header (everything before the first hunk) + one hunk, as a standalone patch. */
export function buildHunkPatch(diff: FileDiff, hunk: DiffHunk): string {
  // Slice the hunk straight out of diff.raw (keeps '\r' and exact bytes, so
  // CRLF files apply cleanly). Hunk bodies never contain lines starting with
  // "@@" because every body line is prefixed with ' ', '+', '-' or '\\'.
  const index = diff.hunks.indexOf(hunk)
  const lines = diff.raw.split('\n')
  const starts: number[] = []
  lines.forEach((l, i) => { if (l.startsWith('@@')) starts.push(i) })
  if (index < 0 || index >= starts.length) throw new Error('hunk not found in patch')
  const header = lines.slice(0, starts[0])
  let end = index + 1 < starts.length ? starts[index + 1] : lines.length
  while (end > starts[index] + 1 && lines[end - 1] === '') end-- // drop trailing '' from the final newline
  const body = lines.slice(starts[index], end)
  return [...header, ...body].join('\n') + '\n'
}

const NOEOL_SPLIT = 'Cannot stage part of a change at the end of a file without a final newline; stage the whole hunk instead'

/** Rest of a "--- "/"+++ " line with its a/ or b/ prefix swapped (tab and quotes kept). */
function swapSide(rest: string, from: 'a' | 'b', to: 'a' | 'b'): string {
  if (rest.startsWith(`${from}/`)) return `${to}/${rest.slice(2)}`
  if (rest.startsWith(`"${from}/`)) return `"${to}/${rest.slice(3)}`
  return rest
}

/** Patch of the selected lines only. reverse=false: to apply forward (stage from the unstaged diff);
 *  reverse=true: to apply with -R (unstage from the staged diff, or reset from the unstaged diff).
 *  Returns null when no add/delete line is selected. Throws Error on an unsupported "\ No newline" split. */
export function buildLinePatch(diff: FileDiff, selected: ReadonlySet<string>, reverse: boolean): string | null {
  const raw = diff.raw.split('\n')
  const starts: number[] = []
  raw.forEach((l, i) => { if (l.startsWith('@@')) starts.push(i) })
  if (starts.length === 0 || starts.length !== diff.hunks.length) throw new Error('hunks do not match patch')
  let header = raw.slice(0, starts[0])

  const out: string[] = []
  let shift = 0
  let selAdds = 0
  let selDels = 0
  let totalAdds = 0
  let totalDels = 0
  diff.hunks.forEach((h, hi) => h.lines.forEach((l, li) => {
    if (l.kind === 'add') { totalAdds++; if (selected.has(lineKey(hi, li))) selAdds++ }
    if (l.kind === 'delete') { totalDels++; if (selected.has(lineKey(hi, li))) selDels++ }
  }))
  if (selAdds + selDels === 0) return null

  diff.hunks.forEach((h, hi) => {
    if (!h.lines.some((l, li) => (l.kind === 'add' || l.kind === 'delete') && selected.has(lineKey(hi, li)))) return
    const body: string[] = []
    let oc = 0
    let nc = 0
    // Fate of the previous non-noeol line: dropped, emitted as context, or emitted as a '+' / '-' line.
    type Fate = 'drop' | 'ctx' | 'add' | 'del'
    let prevFate = 'ctx' as Fate
    // A kept marker ends one side of the file; nothing may follow on that side.
    let oldEnded = false
    let newEnded = false
    const emit = (line: string, kind: 'ctx' | 'add' | 'del') => {
      if ((kind === 'ctx' && (oldEnded || newEnded)) || (kind === 'del' && oldEnded) || (kind === 'add' && newEnded)) {
        throw new Error(NOEOL_SPLIT)
      }
      body.push(line)
    }
    h.lines.forEach((l, li) => {
      const line = raw[starts[hi] + 1 + li]
      if (l.kind === 'noeol') {
        if (prevFate === 'drop') return
        if (prevFate !== 'add') oldEnded = true
        if (prevFate !== 'del') newEnded = true
        body.push(line)
        return
      }
      if (l.kind === 'context') {
        emit(line, 'ctx'); oc++; nc++; prevFate = 'ctx'
        return
      }
      const isSel = selected.has(lineKey(hi, li))
      const isAdd = l.kind === 'add'
      if (isSel) {
        emit(line, isAdd ? 'add' : 'del'); prevFate = isAdd ? 'add' : 'del'
        if (isAdd) nc++; else oc++
      } else if (isAdd === reverse) { // unselected line that stays in the file as context
        emit(' ' + line.slice(1), 'ctx'); oc++; nc++; prevFate = 'ctx'
      } else {
        prevFate = 'drop'
      }
    })
    const startOf = (n: number, count: number, orig: number) => (count === 0 ? orig : Math.max(n, 1))
    let os: number
    let ns: number
    if (reverse) {
      ns = startOf(h.newStart, nc, h.newStart)
      os = startOf(h.newStart + shift, oc, h.oldStart)
      shift += oc - nc
    } else {
      os = startOf(h.oldStart, oc, h.oldStart)
      ns = startOf(h.oldStart + shift, nc, h.newStart)
      shift += nc - oc
    }
    out.push(`@@ -${os},${oc} +${ns},${nc} @@`, ...body)
  })

  const hasLine = (p: string) => header.some(l => l.startsWith(p))
  if (reverse && hasLine('new file mode') && selAdds < totalAdds) {
    const plus = header.find(l => l.startsWith('+++ '))
    header = header.filter(l => !l.startsWith('new file mode') && !l.startsWith('index '))
      .map(l => (l === '--- /dev/null' && plus ? '--- ' + swapSide(plus.slice(4), 'b', 'a') : l))
  } else if (!reverse && hasLine('deleted file mode') && selDels < totalDels) {
    const minus = header.find(l => l.startsWith('--- '))
    header = header.filter(l => !l.startsWith('deleted file mode') && !l.startsWith('index '))
      .map(l => (l === '+++ /dev/null' && minus ? '+++ ' + swapSide(minus.slice(4), 'a', 'b') : l))
  }
  return [...header, ...out].join('\n') + '\n'
}
