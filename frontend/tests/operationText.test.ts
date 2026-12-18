import { describe, expect, it } from 'vitest'
import { FIXUP_KEPT_NOTE, abortNote, abortText, isFixupSubject, operationDetail, operationTitle } from '../src/features/branches/operationText'
import type { OperationInfo } from '../src/api/types'

const op = (o: Partial<OperationInfo>): OperationInfo => ({
  kind: 'rebasing', step: 0, total: 0, headName: '', onto: '', action: '', hash: '', subject: '', arg: '', stopped: '', remaining: 0, ...o,
})

describe('operationTitle', () => {
  it('rebase with progress', () => expect(operationTitle(op({ headName: 'main', step: 2, total: 5 }))).toBe('Rebasing main (2/5)'))
  it('rebase detached', () => expect(operationTitle(op({ headName: '', total: 0 }))).toBe('Rebasing detached HEAD'))
  it('cherry-pick commits left', () => expect(operationTitle(op({ kind: 'cherry-picking', remaining: 3 }))).toBe('Cherry-pick in progress (3 commits left)'))
  it('revert single', () => expect(operationTitle(op({ kind: 'reverting', remaining: 1 }))).toBe('Revert in progress'))
  it('merge', () => expect(operationTitle(op({ kind: 'merging' }))).toBe('Merge in progress'))
})

describe('operationDetail', () => {
  const h = { hash: '0123456789abcdef', subject: 'fix' }
  it('conflict', () => expect(operationDetail(op({ stopped: 'conflict', ...h }), 2)).toBe('2 conflicted file(s) while applying 01234567 fix'))
  it('conflicts without hash', () => expect(operationDetail(op({}), 1)).toBe('1 conflicted file(s)'))
  it('edit', () => expect(operationDetail(op({ stopped: 'edit', ...h }), 0)).toBe('Stopped to edit 01234567 fix. Change and stage files, then Continue.'))
  it('exec', () => expect(operationDetail(op({ stopped: 'exec', arg: 'make test' }), 0)).toBe('Command failed: make test. Fix the problem, then Continue.'))
  it('break', () => expect(operationDetail(op({ stopped: 'break' }), 0)).toBe('Paused at a break. Continue when ready.'))
  it('ready', () => expect(operationDetail(op({ stopped: '' }), 0)).toBe('No conflicts — ready to continue'))
})

describe('abort note', () => {
  it('detects fixup subject', () => {
    expect(isFixupSubject('fixup! add x')).toBe(true)
    expect(isFixupSubject('add x')).toBe(false)
  })
  it('note only for rebase abort with fixup at HEAD', () => {
    const note = abortNote('rebasing', 'fixup! a')
    expect(note).toBe(FIXUP_KEPT_NOTE)
    expect(note).toContain('Reset current branch to here')
    expect(note).not.toContain('Reset soft')
    expect(abortNote('rebasing', 'a')).toBe('')
    expect(abortNote('merging', 'fixup! a')).toBe('')
  })
})

describe('applying (git am)', () => {
  it('title with progress', () => expect(operationTitle(op({ kind: 'applying', step: 1, total: 3 }))).toBe('Applying patches (1/3)'))
  it('title without progress', () => expect(operationTitle(op({ kind: 'applying' }))).toBe('Applying patches'))
  it('patch did not apply', () => expect(operationDetail(op({ kind: 'applying', stopped: 'patch', subject: 'c2' }), 0))
    .toBe('Patch "c2" did not apply. Fix the files and stage them, then Continue, or Skip this patch.'))
  it('conflicts', () => expect(operationDetail(op({ kind: 'applying', stopped: 'conflict', subject: 'c2' }), 2)).toBe('2 conflicted file(s) while applying c2'))
  it('empty subject', () => expect(operationDetail(op({ kind: 'applying', stopped: 'patch', subject: '' }), 0))
    .toBe('This patch did not apply. Fix the files and stage them, then Continue, or Skip this patch.'))
  it('empty subject with conflicts', () => expect(operationDetail(op({ kind: 'applying', stopped: 'conflict', subject: '' }), 1))
    .toBe('1 conflicted file(s) while applying this patch'))
  it('abort text', () => {
    expect(abortText('applying')).toBe('Aborting restores the branch as it was before applying the patches; changes made by the patches are discarded.')
    expect(abortText('merging')).toBe('Aborting discards the work done so far by this operation.')
  })
})
