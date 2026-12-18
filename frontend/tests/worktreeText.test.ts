import { describe, expect, it } from 'vitest'
import {
  addWorktreeError, addWorktreeOptions, defaultWorktreePath, needsForceRemove, needsForceRemoveSubmodules, pruneText, worktreeLabel, worktreeMenuModel,
  type AddWorktreeForm,
} from '../src/features/worktrees/worktreeText'
import type { Worktree } from '../src/api/types'

const SUBMODULES_TEXT = 'fatal: working trees containing submodules cannot be moved or removed'
const LOCKED_TEXT = "fatal: cannot remove a locked working tree, lock reason: x\nuse 'remove -f -f' to override or unlock first"

const wt = (p: Partial<Worktree> = {}): Worktree => ({
  path: '/r/app-feat', head: 'abcdef0123456789', branch: 'feat', detached: false, bare: false,
  main: false, current: false, locked: false, lockReason: '', prunable: false, prunableReason: '', ...p,
})
const form = (p: Partial<AddWorktreeForm> = {}): AddWorktreeForm =>
  ({ mode: 'existing', branch: '', newBranch: '', startPoint: '', path: '', open: true, ...p })

describe('worktreeLabel', () => {
  it('shows the last segment with the branch, short hash or bare marker', () => {
    expect(worktreeLabel(wt())).toBe('app-feat [feat]')
    expect(worktreeLabel(wt({ branch: '', detached: true }))).toBe('app-feat (detached abcdef0)')
    expect(worktreeLabel(wt({ path: 'C:\\r\\bare.git', branch: '', bare: true }))).toBe('bare.git (bare)')
  })
})

describe('worktreeMenuModel', () => {
  const view = (w: Worktree) => worktreeMenuModel(w).map(i => [i.id, i.disabled] as const)
  it('main and current: no lock, open / move / remove disabled', () => {
    expect(view(wt({ main: true, current: true }))).toEqual([['open', true], ['copyPath', false], ['move', true], ['remove', true]])
  })
  it('linked: lock, move and remove enabled', () => {
    expect(view(wt())).toEqual([['open', false], ['copyPath', false], ['lock', false], ['move', false], ['remove', false]])
  })
  it('locked: unlock instead of lock, move and remove disabled', () => {
    expect(view(wt({ locked: true }))).toEqual([['open', false], ['copyPath', false], ['unlock', false], ['move', true], ['remove', true]])
  })
  it('prunable: open disabled, move and remove disabled', () => {
    expect(view(wt({ prunable: true }))).toEqual([['open', true], ['copyPath', false], ['lock', false], ['move', true], ['remove', true]])
  })
  it('bare: open disabled; labels', () => {
    expect(view(wt({ bare: true }))[0]).toEqual(['open', true])
    expect(worktreeMenuModel(wt()).map(i => i.label)).toEqual(['Open', 'Copy path', 'Lock…', 'Move…', 'Remove…'])
    expect(worktreeMenuModel(wt({ locked: true }))[2].label).toBe('Unlock')
  })
})

describe('addWorktreeOptions', () => {
  it('existing branch', () => {
    expect(addWorktreeOptions(form({ branch: ' dev ', path: ' /p ', newBranch: 'x', startPoint: 'y' })))
      .toEqual({ path: '/p', branch: 'dev', newBranch: false, startPoint: '', detach: false })
  })
  it('new branch', () => {
    expect(addWorktreeOptions(form({ mode: 'new', newBranch: ' feat ', startPoint: ' main ', path: '/p', branch: 'dev' })))
      .toEqual({ path: '/p', branch: 'feat', newBranch: true, startPoint: 'main', detach: false })
  })
  it('detached defaults to HEAD', () => {
    expect(addWorktreeOptions(form({ mode: 'detach', path: '/p', branch: 'dev' })))
      .toEqual({ path: '/p', branch: '', newBranch: false, startPoint: 'HEAD', detach: true })
    expect(addWorktreeOptions(form({ mode: 'detach', path: '/p', startPoint: ' v1 ' })).startPoint).toBe('v1')
  })
})

describe('addWorktreeError', () => {
  it('reports the first missing piece', () => {
    expect(addWorktreeError(form({ branch: 'dev' }))).toBe('Choose a folder for the worktree')
    expect(addWorktreeError(form({ path: '/p' }))).toBe('Choose a branch')
    expect(addWorktreeError(form({ mode: 'new', path: '/p', newBranch: '  ' }))).toBe('Enter a name for the new branch')
    expect(addWorktreeError(form({ path: '/p', branch: 'dev' }))).toBeNull()
    expect(addWorktreeError(form({ mode: 'new', path: '/p', newBranch: 'f' }))).toBeNull()
    expect(addWorktreeError(form({ mode: 'detach', path: '/p' }))).toBeNull()
  })
})

describe('defaultWorktreePath', () => {
  it('joins with the separator of the main path and sanitizes the name', () => {
    expect(defaultWorktreePath('/r/app', 'feat/x')).toBe('/r/app-feat-x')
    expect(defaultWorktreePath('C:\\r\\app', 'feat/x')).toBe('C:\\r\\app-feat-x')
    expect(defaultWorktreePath('/r/app', 'a b:c*d?e"f<g>h|i\\j')).toBe('/r/app-a-b-c-d-e-f-g-h-i-j')
  })
})

describe('needsForceRemove', () => {
  it('matches git\'s dirty-worktree refusal only', () => {
    expect(needsForceRemove("fatal: '/x' contains modified or untracked files, use --force to delete it")).toBe(true)
    expect(needsForceRemove('fatal: is a main working tree')).toBe(false)
    expect(needsForceRemove(SUBMODULES_TEXT)).toBe(false)
    expect(needsForceRemove(LOCKED_TEXT)).toBe(false)
  })
})

describe('needsForceRemoveSubmodules', () => {
  it('matches git\'s refusal of a worktree with submodules only', () => {
    expect(needsForceRemoveSubmodules(SUBMODULES_TEXT)).toBe(true)
    expect(needsForceRemoveSubmodules("fatal: '/x' contains modified or untracked files, use --force to delete it")).toBe(false)
    expect(needsForceRemoveSubmodules(LOCKED_TEXT)).toBe(false)
  })
})

describe('pruneText', () => {
  it('is empty without lines and lists them otherwise', () => {
    expect(pruneText([])).toBe('')
    expect(pruneText(['Removing worktrees/a: gitdir file points to non-existent location']))
      .toBe('These worktrees no longer exist on disk; their administrative files are removed:\nRemoving worktrees/a: gitdir file points to non-existent location')
  })
})
