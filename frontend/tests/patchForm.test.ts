import { describe, expect, it } from 'vitest'
import {
  DEFAULT_APPLY_FORM, applyErrorHint, applyFormError, applyOptions, dropCoverLetters, fileName, mergeFiles,
} from '../src/features/patch/patchForm'

const HINT = '\nTip: patches saved with Windows line endings (CRLF) apply with git am, or with "Ignore whitespace" (added lines then keep CRLF endings).'
const FAIL = 'error: patch failed: f.txt:1\nerror: f.txt: patch does not apply'

describe('applyOptions', () => {
  it('sign-off only with am', () => {
    expect(applyOptions({ ...DEFAULT_APPLY_FORM, files: ['a'], am: false, signOff: true }).signOff).toBe(false)
    expect(applyOptions({ ...DEFAULT_APPLY_FORM, files: ['a'], am: true, signOff: true }).signOff).toBe(true)
  })
  it('does not send the file list', () => {
    expect(applyOptions(DEFAULT_APPLY_FORM)).toEqual({ am: true, signOff: false, threeWay: false, ignoreWhitespace: false })
  })
})

describe('applyFormError', () => {
  const f = { ...DEFAULT_APPLY_FORM, files: ['/a.patch'] }
  it('needs a file', () => expect(applyFormError(DEFAULT_APPLY_FORM, 'normal')).toBe('Add at least one patch file'))
  it('am refuses an operation in progress', () => expect(applyFormError(f, 'merging')).toBe('Finish or abort the operation in progress first'))
  it('apply mode is fine during an operation', () => expect(applyFormError({ ...f, am: false }, 'merging')).toBeNull())
  it('ok', () => expect(applyFormError(f, 'normal')).toBeNull())
})

describe('mergeFiles', () => {
  it('appends, drops duplicates, keeps order', () => {
    expect(mergeFiles(['/a/1.patch'], ['/a/2.patch', '/a/1.patch'])).toEqual(['/a/1.patch', '/a/2.patch'])
    expect(mergeFiles([], ['/b', '/b'])).toEqual(['/b'])
  })
})

describe('applyErrorHint', () => {
  it('adds the CRLF tip for apply mode', () => expect(applyErrorHint(FAIL, { ...DEFAULT_APPLY_FORM, am: false })).toBe(FAIL + HINT))
  it('corrupt patch too', () => expect(applyErrorHint('error: corrupt patch at line 4', { ...DEFAULT_APPLY_FORM, am: false })).toBe('error: corrupt patch at line 4' + HINT))
  it('not with ignore whitespace', () => expect(applyErrorHint(FAIL, { ...DEFAULT_APPLY_FORM, am: false, ignoreWhitespace: true })).toBe(FAIL))
  it('not with am', () => expect(applyErrorHint(FAIL, DEFAULT_APPLY_FORM)).toBe(FAIL))
  it('not for other errors', () => expect(applyErrorHint('fatal: x', { ...DEFAULT_APPLY_FORM, am: false })).toBe('fatal: x'))
})

describe('fileName', () => {
  it('last segment of either separator', () => {
    expect(fileName('C:\\x\\-y ố.patch')).toBe('-y ố.patch')
    expect(fileName('/a/b/0001-x.patch')).toBe('0001-x.patch')
    expect(fileName('plain')).toBe('plain')
  })
})

describe('dropCoverLetters', () => {
  it('drops 0000-cover-letter.patch only', () => {
    const r = dropCoverLetters(['/o/0000-cover-letter.patch', '/o/0001-a.patch', 'C:\\o\\0000-Cover-Letter.PATCH', '/o/0002-cover-letter.patch'])
    expect(r).toEqual({ files: ['/o/0001-a.patch', '/o/0002-cover-letter.patch'], dropped: 2 })
  })
  it('nothing to drop', () => expect(dropCoverLetters(['/o/1.patch'])).toEqual({ files: ['/o/1.patch'], dropped: 0 }))
})
