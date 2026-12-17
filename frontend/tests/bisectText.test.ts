import { describe, expect, it } from 'vitest'
import {
  bisectMenuModel, bisectStartError, bisectStartOptions, bisectTitle, firstLine, isInsideRepo, splitArgs, verdictLabel,
} from '../src/features/bisect/bisectText'
import type { BisectInfo } from '../src/api/types'

const info = (p: Partial<BisectInfo> = {}): BisectInfo => ({
  active: true, termBad: 'bad', termGood: 'good', firstParent: false, start: 'main',
  bad: 'x', good: ['y'], skipped: [], current: 'c', remaining: 3, steps: 2, firstBad: '', candidates: [], log: '', ...p,
})
const form = { bad: 'HEAD', good: 'a', firstParent: false, customTerms: false, termBad: 'new', termGood: 'old' }

describe('bisectTitle', () => {
  it('first bad commit', () => {
    expect(bisectTitle(info({ firstBad: '0123456789abcdef', termBad: 'broken' }))).toBe('Bisect: first broken commit is 0123456789')
  })
  it('only skipped commits left', () => {
    expect(bisectTitle(info({ candidates: ['a', 'b'] }))).toBe('Bisect: only skipped commits left (2 candidates)')
  })
  it('waiting for both marks', () => {
    expect(bisectTitle(info({ bad: '', good: [] }))).toBe('Bisecting: mark a bad and a good commit')
  })
  it('waiting for bad', () => {
    expect(bisectTitle(info({ bad: '' }))).toBe('Bisecting: mark a bad commit')
  })
  it('waiting for good, with custom terms', () => {
    expect(bisectTitle(info({ good: [], termGood: 'fine' }))).toBe('Bisecting: mark a fine commit')
  })
  it('unknown remaining count is not shown as a negative number', () => {
    expect(bisectTitle(info({ remaining: -1, steps: -1 }))).toBe('Bisecting: mark the current commit')
  })
  it('remaining revisions', () => {
    expect(bisectTitle(info())).toBe('Bisecting: about 3 revision(s) left to test (roughly 2 step(s))')
  })
})

describe('verdictLabel', () => {
  const t = { termBad: 'broken', termGood: 'fine' }
  it('uses the session terms', () => {
    expect(verdictLabel(t, 'good')).toBe('Mark as fine')
    expect(verdictLabel(t, 'bad')).toBe('Mark as broken')
    expect(verdictLabel(t, 'skip')).toBe('Skip')
  })
})

describe('bisectMenuModel', () => {
  it('start is disabled during another operation', () => {
    expect(bisectMenuModel(false, null, 'merging')).toEqual([{ id: 'start', label: 'Start bisect…', disabled: true }])
    expect(bisectMenuModel(false, null, 'normal')[0].disabled).toBe(false)
  })
  it('bisecting without marks cannot run', () => {
    const m = bisectMenuModel(true, info({ bad: '', good: [] }), 'normal')
    expect(m.map(i => i.id)).toEqual(['good', 'bad', 'skip', 'run', 'reset'])
    expect(m.find(i => i.id === 'run')!.disabled).toBe(true)
    expect(m.find(i => i.id === 'reset')).toEqual({ id: 'reset', label: 'Stop bisect (reset)…', disabled: false })
  })
  it('run is enabled with both marks; labels use the terms', () => {
    const m = bisectMenuModel(true, info({ termBad: 'broken', termGood: 'fine' }), 'normal')
    expect(m.find(i => i.id === 'run')!.disabled).toBe(false)
    expect(m.map(i => i.label).slice(0, 3)).toEqual(['Mark as fine', 'Mark as broken', 'Skip'])
  })
  it('run is disabled once the first bad commit is found', () => {
    expect(bisectMenuModel(true, info({ firstBad: 'abc' }), 'normal').find(i => i.id === 'run')!.disabled).toBe(true)
  })
  it('defaults when the info is not loaded yet', () => {
    expect(bisectMenuModel(true, null, 'normal').map(i => i.label).slice(0, 2)).toEqual(['Mark as good', 'Mark as bad'])
  })
})

describe('bisectStartOptions', () => {
  it('splits good on whitespace and drops terms unless custom', () => {
    expect(bisectStartOptions({ bad: 'HEAD', good: ' a  b ', firstParent: true, customTerms: false, termBad: 'x', termGood: 'y' }))
      .toEqual({ bad: 'HEAD', good: ['a', 'b'], firstParent: true, termBad: '', termGood: '' })
  })
  it('keeps trimmed terms when custom', () => {
    expect(bisectStartOptions({ ...form, customTerms: true, termBad: ' new ', termGood: 'old' }))
      .toMatchObject({ termBad: 'new', termGood: 'old' })
  })
})

describe('bisectStartError', () => {
  it('good needs bad', () => {
    expect(bisectStartError({ ...form, bad: ' ', good: 'a' })).toBe('Enter the bad commit first')
  })
  it('custom terms must differ and be non-empty', () => {
    expect(bisectStartError({ ...form, customTerms: true, termBad: 'x', termGood: 'x' })).toBe('Enter two different terms')
    expect(bisectStartError({ ...form, customTerms: true, termBad: '', termGood: 'x' })).toBe('Enter two different terms')
  })
  it('valid forms', () => {
    expect(bisectStartError(form)).toBeNull()
    expect(bisectStartError({ ...form, bad: '', good: '' })).toBeNull()
    expect(bisectStartError({ ...form, customTerms: true })).toBeNull()
  })
})

describe('splitArgs / firstLine', () => {
  it('splits on whitespace', () => {
    expect(splitArgs('  -q  ok ')).toEqual(['-q', 'ok'])
    expect(splitArgs('')).toEqual([])
  })
  it('first non-empty line', () => {
    expect(firstLine('\nfirst\nsecond')).toBe('first')
    expect(firstLine('')).toBe('')
  })
})

describe('isInsideRepo', () => {
  it('compares whole path segments', () => {
    expect(isInsideRepo('/r/repo/t.sh', '/r/repo')).toBe(true)
    expect(isInsideRepo('/r/repo2/t.sh', '/r/repo')).toBe(false)
    expect(isInsideRepo('/R/repo/t.sh', '/r/repo')).toBe(false)
  })
  it('a relative path is joined with the repository, so it is inside', () => {
    expect(isInsideRepo('t.sh', '/r/repo')).toBe(true)
    expect(isInsideRepo('./x/t.sh', 'C:\\r')).toBe(true)
    expect(isInsideRepo('', '/r/repo')).toBe(false)
  })
  it('absolute paths: POSIX, UNC-style and drive letters are not relative', () => {
    expect(isInsideRepo('/other/t.sh', '/r/repo')).toBe(false)
    expect(isInsideRepo('\\\\srv\\x.sh', 'C:/r')).toBe(false)
    expect(isInsideRepo('D:/x.sh', 'C:/r')).toBe(false)
  })
  it('Windows paths: separators and case', () => {
    expect(isInsideRepo('c:\\R\\x.sh', 'C:/r')).toBe(true)
    expect(isInsideRepo('C:\\other\\x.sh', 'C:/r/')).toBe(false)
  })
})
