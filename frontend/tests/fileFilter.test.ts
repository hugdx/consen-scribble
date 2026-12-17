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
