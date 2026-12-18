import { describe, expect, it } from 'vitest'
import type { FileChange } from '../src/api/types'
import { filterChanges } from '../src/features/worktree/fileFilter'

const F = (path: string, state: FileChange['state']): FileChange =>
  ({ path, oldPath: '', state, binary: false, added: 0, deleted: 0 })
const list = [F('src/App.tsx', 'modified'), F('README.md', 'untracked'), F('x.log', 'ignored')]
const paths = (l: FileChange[]) => l.map(f => f.path)

describe('filterChanges', () => {
  it('matches the query case-insensitively', () => {
    expect(paths(filterChanges(list, { query: 'app', showUntracked: true }))).toEqual(['src/App.tsx'])
  })
  it('treats a blank query as match-all', () => {
    expect(filterChanges(list, { query: '  ', showUntracked: true })).toHaveLength(3)
  })
  it('hides untracked but never ignored files', () => {
    expect(paths(filterChanges(list, { query: '', showUntracked: false }))).toEqual(['src/App.tsx', 'x.log'])
  })
})

import { canDestroy, canStashFiles, isIgnoredFolder } from '../src/features/worktree/fileFilter'
import { treeRows } from '../src/components/fileGroups'

describe('ignored folder gating', () => {
  const dir = F('node_modules/', 'ignored'), file = F('x.log', 'ignored'), mod = F('a.ts', 'modified')
  it('detects ignored folder entries', () => {
    expect(isIgnoredFolder(dir)).toBe(true)
    expect(isIgnoredFolder(file)).toBe(false)
  })
  it('blocks destructive actions only when a folder entry is targeted', () => {
    expect(canDestroy([mod, dir])).toBe(false)
    expect(canDestroy([mod, file])).toBe(true)
  })
  it('blocks stash for any ignored file', () => {
    expect(canStashFiles([file])).toBe(false)
    expect(canStashFiles([mod])).toBe(true)
  })
  it('tree view shows a folder entry as a leaf', () => {
    const rows = treeRows([dir, F('src/a.ts', 'modified')], f => f.path, new Set())
    expect(rows.map(r => `${r.kind}:${r.label}`)).toEqual(['dir:src', 'file:a.ts', 'file:node_modules/'])
  })
})
