import { describe, expect, it } from 'vitest'
import { blobSides, difftoolOptions, isImagePath, type DiffSource } from '../src/features/history/diffSource'
import type { FileChange, FileState } from '../src/api/types'

const F = (path: string, state: FileState, oldPath = ''): FileChange => ({ path, oldPath, state, binary: false, added: 0, deleted: 0 })
const commit = (parent: number, parents = ['p1', 'p2']): DiffSource => ({ kind: 'commit', hash: 'h', parents, parent })

describe('blobSides', () => {
  it('maps a commit to its parent and itself', () => {
    expect(blobSides(commit(0), F('a.png', 'modified'))).toEqual({ old: { rev: 'p1', path: 'a.png' }, new: { rev: 'h', path: 'a.png' } })
    expect(blobSides(commit(2), F('a.png', 'modified')).old?.rev).toBe('p2')
    expect(blobSides(commit(-1), F('a.png', 'modified')).old?.rev).toBe('p1')
  })
  it('handles root commits, deletions and renames', () => {
    expect(blobSides(commit(0, []), F('a.png', 'added')).old).toBeNull()
    expect(blobSides(commit(0), F('a.png', 'deleted')).new).toBeNull()
    expect(blobSides(commit(0), F('new.png', 'renamed', 'old.png')).old).toEqual({ rev: 'p1', path: 'old.png' })
  })
  it('maps compare and worktree sources', () => {
    expect(blobSides({ kind: 'compare', base: 'b', target: '' }, F('a.png', 'modified')).new).toEqual({ rev: '', path: 'a.png' })
    expect(blobSides({ kind: 'compare', base: 'b', target: 't' }, F('a.png', 'modified')).old).toEqual({ rev: 'b', path: 'a.png' })
    const staged = blobSides({ kind: 'worktree', staged: true }, F('a.png', 'modified'))
    expect(staged.old?.rev).toBe('HEAD')
    expect(staged.new?.rev).toBe(':')
    const unstaged = blobSides({ kind: 'worktree', staged: false }, F('a.png', 'modified'))
    expect(unstaged.old?.rev).toBe(':')
    expect(unstaged.new?.rev).toBe('')
    const untracked = blobSides({ kind: 'worktree', staged: false }, F('a.png', 'untracked'))
    expect(untracked.old).toBeNull()
    expect(untracked.new).toEqual({ rev: '', path: 'a.png' })
  })
})

describe('difftoolOptions', () => {
  it('is unavailable for root commits', () => {
    expect(difftoolOptions(commit(0, []), F('a.png', 'added'), '')).toBeNull()
  })
  it('builds options per source', () => {
    expect(difftoolOptions(commit(2), F('a.png', 'modified'), '')).toEqual({ base: 'p2', target: 'h', cached: false, path: 'a.png', oldPath: '', tool: '' })
    expect(difftoolOptions({ kind: 'worktree', staged: true }, F('a.png', 'modified'), '')?.cached).toBe(true)
    expect(difftoolOptions(commit(0), null, 't')).toEqual({ base: 'p1', target: 'h', cached: false, path: '', oldPath: '', tool: 't' })
  })
})

describe('isImagePath', () => {
  it('matches image extensions case-insensitively', () => {
    expect(isImagePath('X.PNG')).toBe(true)
    expect(isImagePath('a.svg')).toBe(false)
  })
})
