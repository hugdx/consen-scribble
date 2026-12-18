import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { CONFIRMATIONS, CONFIRM_SITES, dontAskLabel, hasTrackedChanges, needsConfirm } from '../src/state/confirmations'
import { normalizeSettings } from '../src/state/settingsModel'
import type { FileChange, FileState } from '../src/api/types'

const fc = (state: string, path = 'a'): FileChange => ({ path, oldPath: '', state: state as FileState, binary: false, added: 0, deleted: 0 })
const keysWith = (lock: string) => CONFIRMATIONS.filter(c => c.lock === lock).map(c => c.key).sort()

describe('catalogue', () => {
  it('has 30 unique keys with the locks of Ruling 8', () => {
    expect(CONFIRMATIONS).toHaveLength(30)
    expect(new Set(CONFIRMATIONS.map(c => c.key)).size).toBe(30)
    expect(keysWith('always')).toEqual(['cleanWorkingTree', 'deleteIndexLock', 'discardChanges', 'killGitProcesses'])
    expect(keysWith('dirty')).toEqual(['abortOperation', 'createEmptyBranch', 'resetHard'])
    expect(CONFIRMATIONS.map(c => c.key)).not.toContain('gitFlowFinish')
    expect(CONFIRMATIONS.find(c => c.key === 'closeRunningTerminal')).toMatchObject({ group: 'Console', lock: 'never' })
    expect(keysWith('never')).toContain('closeRunningTerminal')
    expect(CONFIRMATIONS.find(c => c.key === 'discardMergeEdits')).toMatchObject({ group: 'Working directory', lock: 'never' })
    expect(keysWith('never')).toContain('discardMergeEdits')
    expect(CONFIRMATIONS.map(c => c.key)).toEqual(expect.arrayContaining(['undoCommit', 'checkoutCommit']))
  })
})

describe('needsConfirm', () => {
  it('turning a confirmation off stops asking', () => {
    expect(needsConfirm('dropStash', {})).toBe(true)
    expect(needsConfirm('dropStash', { dropStash: false })).toBe(false)
    expect(needsConfirm('forcePush', { dropStash: false })).toBe(true)
  })
  it('locked keys always ask', () => {
    expect(needsConfirm('discardChanges', { discardChanges: false })).toBe(true)
    expect(needsConfirm('cleanWorkingTree', { cleanWorkingTree: false })).toBe(true)
    expect(needsConfirm('deleteIndexLock', { deleteIndexLock: false })).toBe(true)
    expect(needsConfirm('killGitProcesses', { killGitProcesses: false })).toBe(true)
  })
  it('dirty keys ask while there are uncommitted changes', () => {
    expect(needsConfirm('resetHard', { resetHard: false }, false)).toBe(false)
    expect(needsConfirm('resetHard', { resetHard: false })).toBe(false)
    expect(needsConfirm('resetHard', { resetHard: false }, true)).toBe(true)
    expect(needsConfirm('createEmptyBranch', { createEmptyBranch: false }, true)).toBe(true)
    expect(needsConfirm('abortOperation', { abortOperation: false }, true)).toBe(true)
    expect(needsConfirm('abortOperation', { abortOperation: false }, false)).toBe(false)
    expect(needsConfirm('resetHard', {}, false)).toBe(true)
  })
})

describe('hasTrackedChanges', () => {
  const empty = { staged: [], unstaged: [], conflicts: [] }
  it('counts tracked changes only', () => {
    expect(hasTrackedChanges(null)).toBe(false)
    expect(hasTrackedChanges(empty)).toBe(false)
    expect(hasTrackedChanges({ ...empty, unstaged: [fc('untracked'), fc('ignored', 'b')] })).toBe(false)
    expect(hasTrackedChanges({ ...empty, unstaged: [fc('modified')] })).toBe(true)
    expect(hasTrackedChanges({ ...empty, staged: [fc('added')] })).toBe(true)
    expect(hasTrackedChanges({ ...empty, conflicts: [fc('unmerged')] })).toBe(true)
  })
})

describe('dontAskLabel', () => {
  it('matches the lock', () => {
    expect(dontAskLabel('discardChanges')).toBeNull()
    expect(dontAskLabel('resetHard')).toBe("Don't ask again when there are no uncommitted changes")
    expect(dontAskLabel('abortOperation')).toBe("Don't ask again when there are no uncommitted changes")
    expect(dontAskLabel('dropStash')).toBe("Don't ask again")
  })
})

describe('confirmations setting', () => {
  it('drops unknown keys and non-boolean values', () => {
    const s = normalizeSettings({ confirmations: { dropStash: false, bogus: false, forcePush: 'no', resetHard: true } })
    expect(s.confirmations).toEqual({ dropStash: false, resetHard: true })
  })
})

describe('sites', () => {
  it('every listed site names its key and the key exists', () => {
    const keys = new Set(CONFIRMATIONS.map(c => c.key as string))
    for (const [file, key] of CONFIRM_SITES) {
      expect(keys.has(key)).toBe(true)
      const src = readFileSync(new URL(`../src/${file}`, import.meta.url), 'utf8')
      expect(src.includes(`'${key}'`) || src.includes(`"${key}"`), `${file} names ${key}`).toBe(true)
    }
  })
})

describe('catalogue covers every danger site', () => {
  it('every catalogue key has at least one wired site', () => {
    const wired = new Set(CONFIRM_SITES.map(([, key]) => key as string))
    const dead = CONFIRMATIONS.map(c => c.key as string).filter(k => !wired.has(k))
    expect(dead).toEqual([])
  })
})
