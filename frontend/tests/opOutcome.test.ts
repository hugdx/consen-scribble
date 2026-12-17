import { describe, expect, it } from 'vitest'
import { opOutcome } from '../src/features/branches/opOutcome'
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
  it('failed', () =>
    expect(opOutcome(res({ output: 'x' }), 'Rebase')).toEqual({ kind: 'failed', text: 'Rebase failed:\nx' }))
})
