import { describe, expect, it } from 'vitest'
import { mergeOutcome, opOutcome, progressAfter } from '../src/features/branches/opOutcome'
import type { OpResult } from '../src/api/types'

const res = (r: Partial<OpResult>): OpResult => ({ success: false, conflicts: [], output: '', inProgress: false, ...r })

describe('opOutcome', () => {
  it('ok when finished', () =>
    expect(opOutcome(res({ success: true }), 'Rebase')).toEqual({ kind: 'ok', text: 'Rebase completed' }))
  it('success but still in progress is stopped, not ok', () =>
    expect(opOutcome(res({ success: true, inProgress: true }), 'Rebase').kind).toBe('stopped'))
  it('conflicts', () =>
    expect(opOutcome(res({ inProgress: true, conflicts: ['a', 'b'] }), 'Rebase'))
      .toEqual({ kind: 'conflicts', text: 'Rebase stopped with conflicts in 2 file(s)' }))
  it('stopped with output', () => {
    const o = opOutcome(res({ inProgress: true, output: 'exec failed' }), 'Rebase')
    expect(o.kind).toBe('stopped')
    expect(o.text.endsWith('\nexec failed')).toBe(true)
  })
  it('stopped without output has no trailing text', () =>
    expect(opOutcome(res({ success: true, inProgress: true }), 'Rebase').text)
      .toBe('Rebase stopped; continue or abort from the banner'))
  it('finished but re-applying autostashed changes conflicted is not "completed"', () => {
    const o = opOutcome(res({ success: true, conflicts: ['a.txt'] }), 'Rebase')
    expect(o.kind).toBe('conflicts')
    expect(o.text).toBe('Rebase completed, but re-applying your local changes conflicted: resolve the files; your changes are also kept in the stash')
  })
  it('a pull whose autostash re-apply conflicted is reported as conflicts, not completed', () => {
    const o = opOutcome(res({ success: true, inProgress: false, conflicts: ['f'] }), 'Pull')
    expect(o.kind).toBe('conflicts')
    expect(o.text).toBe('Pull completed, but re-applying your local changes conflicted: resolve the files; your changes are also kept in the stash')
  })
  it('failed', () =>
    expect(opOutcome(res({ output: 'x' }), 'Rebase')).toEqual({ kind: 'failed', text: 'Rebase failed:\nx' }))
})

describe('mergeOutcome', () => {
  it('no-commit merge leaves MERGE_HEAD but is reported as not committed yet', () =>
    expect(mergeOutcome(res({ success: true, inProgress: true }), 'dev', true))
      .toEqual({ kind: 'ok', text: 'Merged dev (not committed yet: commit in the Commit tab)' }))
  it('squash merge (no operation left) gets the same single message', () =>
    expect(mergeOutcome(res({ success: true }), 'dev', true).text).toContain('not committed yet'))
  it('plain merge uses the shared wording', () =>
    expect(mergeOutcome(res({ success: true }), 'dev', false)).toEqual({ kind: 'ok', text: 'Merge dev completed' }))
  it('conflicts are not masked by the uncommitted flag', () =>
    expect(mergeOutcome(res({ inProgress: true, conflicts: ['a'] }), 'dev', true).kind).toBe('conflicts'))
})

describe('progressAfter', () => {
  it('auto-closes on success or no outcome', () => {
    expect(progressAfter(undefined)).toBe('autoClose')
    expect(progressAfter('ok')).toBe('autoClose')
  })
  it('closes at once when conflicts open the resolver', () => {
    expect(progressAfter('conflicts')).toBe('close')
  })
  it('stays open when stopped or failed', () => {
    expect(progressAfter('stopped')).toBe('stay')
    expect(progressAfter('failed')).toBe('stay')
  })
})
