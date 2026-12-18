import { describe, expect, it } from 'vitest'
import { DEFAULT_DIFF_PREFS, stepContext, toDiffOptions } from '../src/components/diffOptions'

describe('stepContext', () => {
  it('treats 0 (default) as 3', () => {
    expect(stepContext(0, 1)).toBe(4)
    expect(stepContext(0, -1)).toBe(2)
  })
  it('clamps to 1..9999', () => {
    expect(stepContext(1, -1)).toBe(1)
    expect(stepContext(9999, 1)).toBe(9999)
  })
  it('steps by one', () => { expect(stepContext(5, 1)).toBe(6) })
})

describe('toDiffOptions', () => {
  it('maps prefs and parent to DiffOptions, dropping display-only prefs', () => {
    expect(toDiffOptions({ ...DEFAULT_DIFF_PREFS, ignoreWhitespace: 'all', context: 7, wordDiff: true }, 2)).toEqual({
      ignoreWhitespace: 'all', context: 7, fullFile: false, treatAsText: false, algorithm: '', submoduleLog: false, parent: 2,
    })
  })
  it('passes submoduleLog (default false)', () => {
    expect(DEFAULT_DIFF_PREFS.submoduleLog).toBe(false)
    expect(toDiffOptions({ ...DEFAULT_DIFF_PREFS, submoduleLog: true }, 2)).toEqual({
      ignoreWhitespace: '', context: 0, fullFile: false, treatAsText: false, algorithm: '', submoduleLog: true, parent: 2,
    })
  })
})
