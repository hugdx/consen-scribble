import { describe, expect, it } from 'vitest'
import type { ObsoleteBranch } from '../src/api/types'
import { DEFAULT_PROTECTED, obsoleteConfirmLines, obsoleteKey, largeFilePathLabel, obsoleteSummary, parseMegabytes, splitObsolete } from '../src/features/tools/toolsText'

const b = (name: string, remote: boolean): ObsoleteBranch => ({ name, remote, hash: 'h', date: 0, author: '', subject: '' })

describe('parseMegabytes', () => {
  it('converts megabytes to bytes', () => {
    expect(parseMegabytes('1')).toBe(1048576)
    expect(parseMegabytes('1.5')).toBe(1572864)
    expect(parseMegabytes(' 2 ')).toBe(2097152)
  })
  it('rejects everything that is not a positive number', () => {
    for (const s of ['', '0', '-1', 'x', 'Infinity', '1e30', '0.0000001']) expect(parseMegabytes(s), s).toBeNull()
  })
})

describe('obsoleteSummary', () => {
  it('counts local and remote', () => {
    expect(obsoleteSummary([b('a', false), b('b', false), b('origin/c', true)])).toBe('2 local and 1 remote branch(es)')
  })
})

describe('splitObsolete', () => {
  it('splits by the remote flag, not by a slash', () => {
    const list = [b('old', false), b('origin/x', true), b('feat/ố', false)]
    expect(splitObsolete(list.map(obsoleteKey), list)).toEqual({ local: ['old', 'feat/ố'], remote: ['origin/x'] })
  })
  it('keeps a local branch and a remote branch with the same name apart', () => {
    const list = [b('origin/x', false), b('origin/x', true)]
    expect(splitObsolete([obsoleteKey(list[0])], list)).toEqual({ local: ['origin/x'], remote: [] })
    expect(splitObsolete([obsoleteKey(list[1])], list)).toEqual({ local: [], remote: ['origin/x'] })
  })
  it('ignores keys that are not in the list', () => {
    expect(splitObsolete(['false:gone'], [b('old', false)])).toEqual({ local: [], remote: [] })
  })
})

describe('largeFilePathLabel', () => {
  it('labels a blob without a path', () => {
    expect(largeFilePathLabel('')).toBe('no path (pointed to by a tag, or unreachable)')
    expect(largeFilePathLabel('dir ố/big.bin')).toBe('dir ố/big.bin')
  })
})

describe('DEFAULT_PROTECTED', () => {
  it('matches the planned default', () => {
    expect(DEFAULT_PROTECTED).toBe('^(main|master|develop|dev|trunk)$')
  })
})

describe('obsoleteConfirmLines', () => {
  it('marks each line local or remote, locals first', () => {
    expect(obsoleteConfirmLines({ local: ['old', 'x/y'], remote: ['origin/old'] })).toEqual(['local: old', 'local: x/y', 'remote: origin/old'])
    expect(obsoleteConfirmLines({ local: [], remote: [] })).toEqual([])
  })
})
