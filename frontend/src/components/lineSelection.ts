import type { FileDiff } from '../api/types'

/** Key of one diff line: hunk index and line index within the hunk. */
export function lineKey(hunk: number, line: number): string {
  return `${hunk}:${line}`
}

/** Keys of all add/delete lines, in display order. */
export function selectableKeys(diff: FileDiff): string[] {
  const keys: string[] = []
  diff.hunks.forEach((h, hi) => h.lines.forEach((l, li) => {
    if (l.kind === 'add' || l.kind === 'delete') keys.push(lineKey(hi, li))
  }))
  return keys
}

/** Selection after a click on `key`: plain = only it, ctrl = toggle, shift = range from `anchor`. */
export function nextLineSelection(
  diff: FileDiff, prev: ReadonlySet<string>, anchor: string | null,
  key: string, mods: { shift: boolean; ctrl: boolean },
): Set<string> {
  const keys = selectableKeys(diff)
  const to = keys.indexOf(key)
  if (to < 0) return new Set(prev)
  if (mods.shift) {
    const from = anchor === null ? -1 : keys.indexOf(anchor)
    const a = from < 0 ? to : from
    return new Set(keys.slice(Math.min(a, to), Math.max(a, to) + 1))
  }
  if (mods.ctrl) {
    const next = new Set(prev)
    if (!next.delete(key)) next.add(key)
    return next
  }
  return new Set([key])
}
