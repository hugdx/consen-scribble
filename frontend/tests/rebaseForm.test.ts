import { describe, expect, it } from 'vitest'
import { DEFAULT_REBASE_FORM, rebaseFormError, rebaseOptions, rewriteBase } from '../src/features/rebase/rebaseForm'

const ok = { updateRefs: true, fixupAmend: true }

describe('rebaseOptions', () => {
  it('uses the trimmed target as upstream', () => {
    expect(rebaseOptions({ ...DEFAULT_REBASE_FORM, target: ' main ', autostash: true })).toEqual({
      upstream: 'main', onto: '', root: false, autosquash: false, autostash: true,
      ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
    })
  })
  it('uses from / onto for a specific range and ignores the target', () => {
    const o = rebaseOptions({ ...DEFAULT_REBASE_FORM, target: 'main', range: true, from: ' a1 ', onto: ' b2 ' })
    expect(o.upstream).toBe('a1')
    expect(o.onto).toBe('b2')
  })
  it('carries the flags', () => {
    const o = rebaseOptions({ ...DEFAULT_REBASE_FORM, target: 'm', autosquash: true, ignoreDate: true, committerDateIsAuthorDate: true, updateRefs: true })
    expect(o).toMatchObject({ autosquash: true, ignoreDate: true, committerDateIsAuthorDate: true, updateRefs: true })
  })
})

describe('rebaseFormError', () => {
  it('requires a target', () => {
    expect(rebaseFormError(DEFAULT_REBASE_FORM, ok)).toBe('Choose a branch or commit to rebase on')
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, target: '  ' }, ok)).toBe('Choose a branch or commit to rebase on')
  })
  it('requires from and onto for a range', () => {
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, range: true, from: '', onto: 'x' }, ok)).toBe('Enter the first commit of the range (exclusive)')
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, range: true, from: 'a', onto: ' ' }, ok)).toBe('Enter the commit to rebase onto')
  })
  it('gates update refs on the git version', () => {
    const f = { ...DEFAULT_REBASE_FORM, target: 'main', updateRefs: true }
    expect(rebaseFormError(f, { updateRefs: false, fixupAmend: true })).toBe('Update refs needs git 2.38 or newer')
    expect(rebaseFormError(f, ok)).toBeNull()
  })
  it('rejects values git would read as options', () => {
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, target: '-x' }, ok)).toBe('A revision cannot start with "-"')
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, range: true, from: 'a', onto: '--x' }, ok)).toBe('A revision cannot start with "-"')
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, range: true, from: 'a', onto: 'b...c' }, ok)).toBeNull()
  })
  it('accepts a valid form', () => {
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, target: 'main' }, ok)).toBeNull()
    expect(rebaseFormError({ ...DEFAULT_REBASE_FORM, range: true, from: 'a', onto: 'b' }, ok)).toBeNull()
  })
})

describe('rewriteBase', () => {
  it('rebases onto the parent of the commit', () => {
    const o = rewriteBase({ hash: 'abc', parents: ['p'] })
    expect(o).toEqual({
      upstream: 'abc^', onto: '', root: false, autosquash: false, autostash: false,
      ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
    })
  })
  it('uses --root for a root commit', () => {
    const o = rewriteBase({ hash: 'abc', parents: [] })
    expect(o).toEqual({
      upstream: '', onto: '', root: true, autosquash: false, autostash: false,
      ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
    })
  })
})
