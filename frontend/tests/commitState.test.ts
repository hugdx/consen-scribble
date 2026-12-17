import { describe, expect, it } from 'vitest'
import type { FileChange } from '../src/api/types'
import { canCommitState, shouldRefillAfterUndo, stageAllPlan } from '../src/features/worktree/commitState'

const F = (path: string, state: FileChange['state']): FileChange =>
  ({ path, oldPath: '', state, binary: false, added: 0, deleted: 0 })

describe('stageAllPlan', () => {
  const all = [F('a', 'modified'), F('b', 'untracked')]
  it('uses the fast path when nothing non-ignored is hidden, even with ignored visible', () => {
    const p = stageAllPlan([...all, F('node_modules/', 'ignored')], all)
    expect(p.fast).toBe(true)
    expect(p.paths).toEqual(['a', 'b'])
  })
  it('stages only visible non-ignored paths when something is hidden', () => {
    const p = stageAllPlan([all[0], F('.env', 'ignored')], all)
    expect(p).toEqual({ fast: false, paths: ['a'] })
  })
})

describe('canCommitState', () => {
  const base = { busy: false, message: 'msg', template: '', stagedCount: 1, amend: false }
  it('allows a normal commit', () => expect(canCommitState(base)).toBe(true))
  it('depends on the unfiltered staged count', () => {
    expect(canCommitState({ ...base, stagedCount: 0 })).toBe(false)
    expect(canCommitState({ ...base, stagedCount: 0, amend: true })).toBe(true)
  })
  it('rejects an untouched template', () => {
    expect(canCommitState({ ...base, message: 'tpl\n', template: 'tpl' })).toBe(false)
    expect(canCommitState({ ...base, message: 'tpl more', template: 'tpl' })).toBe(true)
  })
  it('rejects busy and empty', () => {
    expect(canCommitState({ ...base, busy: true })).toBe(false)
    expect(canCommitState({ ...base, message: '  ' })).toBe(false)
  })
})

describe('shouldRefillAfterUndo', () => {
  it('refills when empty or template', () => {
    expect(shouldRefillAfterUndo('', 'tpl')).toBe(true)
    expect(shouldRefillAfterUndo('tpl', 'tpl')).toBe(true)
    expect(shouldRefillAfterUndo('typed', 'tpl')).toBe(false)
  })
})
