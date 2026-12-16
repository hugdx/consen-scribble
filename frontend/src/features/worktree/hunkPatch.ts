import type { DiffHunk, FileDiff } from '../../api'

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
