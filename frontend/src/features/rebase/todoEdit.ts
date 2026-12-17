import type { TodoAction, TodoItem } from '../../api/types'

/** Pure editing helpers for the interactive rebase todo list (no React, no api runtime import). */
export interface TodoRow extends TodoItem { key: string }

export const COMMIT_ACTIONS: readonly TodoAction[] = ['pick', 'reword', 'edit', 'squash', 'fixup', 'drop']

const KEY_ACTIONS: Record<string, TodoAction> = { p: 'pick', r: 'reword', e: 'edit', s: 'squash', f: 'fixup', d: 'drop' }

let added = 0

export function toRows(items: TodoItem[]): TodoRow[] {
  return items.map((it, i) => ({ ...it, key: `r${i}` }))
}

export function toItems(rows: TodoRow[]): TodoItem[] {
  return rows.map(({ key: _key, ...item }) => item)
}

/** Commit rows (hash !== '') among keys get `action`; fixup arg kept only for 'fixup' ('' otherwise). */
export function setAction(rows: TodoRow[], keys: ReadonlySet<string>, action: TodoAction, arg = ''): TodoRow[] {
  return rows.map(r => keys.has(r.key) && r.hash !== '' ? { ...r, action, arg: action === 'fixup' ? arg : '' } : r)
}

/** Moves the selected rows one step as a block, keeping their relative order; no-op at the edge. */
export function moveRows(rows: TodoRow[], keys: ReadonlySet<string>, delta: -1 | 1): TodoRow[] {
  const out = rows.slice()
  const n = out.length
  const step = (i: number) => {
    const j = i + delta
    if (j < 0 || j >= n || keys.has(out[j].key)) return
    ;[out[i], out[j]] = [out[j], out[i]]
  }
  if (delta < 0) {
    for (let i = 0; i < n; i++) if (keys.has(out[i].key)) step(i)
  } else {
    for (let i = n - 1; i >= 0; i--) if (keys.has(out[i].key)) step(i)
  }
  return out
}

/** Drag and drop: moves the row with key `from` so it ends at index `to` (index in the list after removal). */
export function moveTo(rows: TodoRow[], from: string, to: number): TodoRow[] {
  const i = rows.findIndex(r => r.key === from)
  if (i < 0) return rows
  const out = rows.slice()
  const [row] = out.splice(i, 1)
  out.splice(Math.max(0, Math.min(to, out.length)), 0, row)
  return out
}

export function insertRow(rows: TodoRow[], afterKey: string | null, row: Omit<TodoRow, 'key'>): TodoRow[] {
  const at = afterKey === null ? 0 : rows.findIndex(r => r.key === afterKey) + 1
  const out = rows.slice()
  out.splice(at, 0, { ...row, key: `x${++added}` })
  return out
}

/** Only exec / break rows are removed. */
export function removeRows(rows: TodoRow[], keys: ReadonlySet<string>): TodoRow[] {
  return rows.filter(r => !(keys.has(r.key) && (r.action === 'exec' || r.action === 'break')))
}

export function keyAction(key: string): TodoAction | null {
  return key.length === 1 ? KEY_ACTIONS[key.toLowerCase()] ?? null : null
}

/** Mirrors the backend's FormatTodo checks so the error shows before submitting (the backend stays the authority). */
export function validateRows(rows: TodoRow[]): string | null {
  if (rows.length === 0) return 'The todo list is empty'
  let seenCommit = false
  for (const r of rows) {
    if (r.action === 'exec') {
      if (r.arg.trim() === '') return 'Exec command is empty'
      if (/[\r\n]/.test(r.arg)) return 'Exec command must be a single line'
    } else if (r.hash !== '' || (r.action !== 'break' && r.action !== 'update-ref')) {
      if (!/^([0-9a-f]{40}|[0-9a-f]{64})$/i.test(r.hash)) return 'A commit line needs a full commit hash'
      if (!seenCommit && r.action !== 'drop') {
        if (r.action === 'squash' || r.action === 'fixup') return 'The first commit cannot be squashed or fixed up'
        seenCommit = true
      }
    }
  }
  return null
}

export function todoSummary(rows: TodoRow[]): { dropped: number; reworded: number; edited: number; squashed: number } {
  const s = { dropped: 0, reworded: 0, edited: 0, squashed: 0 }
  for (const r of rows) {
    if (r.action === 'drop') s.dropped++
    else if (r.action === 'reword') s.reworded++
    else if (r.action === 'edit') s.edited++
    else if (r.action === 'squash' || r.action === 'fixup') s.squashed++
  }
  return s
}
