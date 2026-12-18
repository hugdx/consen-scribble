import { describe, expect, it } from 'vitest'
import {
  autoUpdatePaths, autoUpdateTargets, headMoved, DEFAULT_UPDATE_FORM, nestingLevel, scopedValue, addSubmoduleError, addSubmoduleOptions, attentionCount, baseName, defaultSubmodulePath,
  removeSubmoduleText, statusLabel, submoduleErrorHint, submoduleSummary, updateOptions,
} from '../src/features/submodules/submoduleText'
import type { Submodule } from '../src/api/types'

const sub = (p: Partial<Submodule> = {}): Submodule => ({
  name: 'lib', path: 'lib', fullPath: '/r/lib', parent: '', url: 'u', branch: '', hash: 'a'.repeat(40), status: 'clean', dirty: false, ...p,
})

describe('statusLabel', () => {
  it('names every status', () => {
    expect(statusLabel({ status: 'uninitialized', dirty: false })).toBe('not initialized')
    expect(statusLabel({ status: 'clean', dirty: false })).toBe('up to date')
    expect(statusLabel({ status: 'modified', dirty: true })).toBe('local changes')
    expect(statusLabel({ status: 'outofdate', dirty: false })).toBe('out of date')
    expect(statusLabel({ status: 'outofdate', dirty: true })).toBe('out of date, local changes')
    expect(statusLabel({ status: 'conflict', dirty: false })).toBe('merge conflict')
  })
})

describe('submoduleSummary and attentionCount', () => {
  it('summarises', () => {
    expect(submoduleSummary([])).toBe('')
    expect(submoduleSummary([sub(), sub()])).toBe('2 submodule(s), all up to date')
    const mixed = [sub({ status: 'conflict' }), sub({ status: 'outofdate' }), sub({ status: 'uninitialized' }), sub()]
    expect(submoduleSummary(mixed)).toBe('4 submodule(s): 1 with conflicts, 1 out of date, 1 not initialized')
    expect(attentionCount(mixed)).toBe(3)
    expect(submoduleSummary([sub({ status: 'modified', dirty: true })])).toBe('1 submodule(s): 1 with local changes')
  })
})

describe('defaultSubmodulePath', () => {
  it('takes the last segment without .git', () => {
    expect(defaultSubmodulePath('https://h/org/lib.git/')).toBe('lib')
    expect(defaultSubmodulePath('git@host:org/lib.git')).toBe('lib')
    expect(defaultSubmodulePath('C:\\src\\lib')).toBe('lib')
    expect(defaultSubmodulePath('')).toBe('')
  })
})

describe('add form', () => {
  it('validates and trims', () => {
    expect(addSubmoduleError({ url: ' ', path: 'a', branch: '' })).toBe('Enter the repository URL')
    expect(addSubmoduleError({ url: 'u', path: ' ', branch: '' })).toBe('Enter the path')
    expect(addSubmoduleError({ url: 'u', path: '-x', branch: '' })).toBe('The path can\'t start with "-"')
    expect(addSubmoduleError({ url: 'u', path: 'a', branch: '' })).toBeNull()
    expect(addSubmoduleOptions({ url: ' u ', path: ' p ', branch: ' b ' })).toEqual({ url: 'u', path: 'p', branch: 'b' })
  })
})

describe('updateOptions', () => {
  it('maps the form', () => {
    expect(DEFAULT_UPDATE_FORM).toEqual({ recursive: true, init: true, remote: false, force: false })
    expect(updateOptions({ ...DEFAULT_UPDATE_FORM, force: true }, ['a']))
      .toEqual({ recursive: true, init: true, remote: false, force: true, paths: ['a'] })
  })
})

describe('removeSubmoduleText', () => {
  const base = 'Remove submodule lib? Its folder and its repository copy (including commits that were not pushed) are deleted. The removal is staged: commit to finish.'
  it('adds the local-changes line when dirty', () => {
    expect(removeSubmoduleText(sub())).toBe(base)
    expect(removeSubmoduleText(sub({ dirty: true }))).toBe(base + '\nIt has local changes, which are lost.')
  })
})

describe('submoduleErrorHint', () => {
  it('appends the tip only for the file transport error', () => {
    expect(submoduleErrorHint('boom')).toBe('boom')
    expect(submoduleErrorHint("fatal: transport 'file' not allowed")).toBe(
      "fatal: transport 'file' not allowed\nTip: git refuses local-path submodule URLs unless protocol.file.allow is set to always (the default changed in the October 2022 security releases).")
  })
})

describe('baseName', () => {
  it('takes the last segment', () => {
    expect(baseName('/a/b/c')).toBe('c')
    expect(baseName('C:\\a\\b')).toBe('b')
    expect(baseName('x')).toBe('x')
    expect(baseName('/a/b/')).toBe('b')
  })
})

describe('nestingLevel', () => {
  it('counts the enclosing submodules', () => {
    const a = sub({ path: 'a' })
    const b = sub({ path: 'a/b', parent: 'a' })
    const c = sub({ path: 'a/b/c', parent: 'a/b' })
    const list = [a, b, c]
    expect([a, b, c].map(s => nestingLevel(s, list))).toEqual([0, 1, 2])
    expect(nestingLevel(sub({ parent: 'gone' }), [])).toBe(1)
  })
})

describe('scopedValue', () => {
  it('hides data that belongs to another repository', () => {
    expect(scopedValue({ root: '/a', value: [1] }, '/a', [])).toEqual([1])
    expect(scopedValue({ root: '/a', value: [1] }, '/b', [])).toEqual([])
    expect(scopedValue(null, '/a', 'none')).toBe('none')
  })
})

describe('autoUpdatePaths', () => {
  it('maps out-of-date submodules to their direct submodule, unique and in list order', () => {
    const list = [
      sub({ path: 'a', parent: '', status: 'clean' }), sub({ path: 'a/n', parent: 'a', status: 'outofdate' }),
      sub({ path: 'b', parent: '', status: 'outofdate' }), sub({ path: 'c', parent: '', status: 'uninitialized' }),
    ]
    expect(autoUpdatePaths(list)).toEqual(['a', 'b'])
  })
  it('lists a direct ancestor once for several nested entries', () => {
    const list = [
      sub({ path: 'a', parent: '', status: 'clean' }), sub({ path: 'a/n', parent: 'a', status: 'outofdate' }),
      sub({ path: 'a/n/m', parent: 'a/n', status: 'outofdate' }), sub({ path: 'a/o', parent: 'a', status: 'outofdate' }),
    ]
    expect(autoUpdatePaths(list)).toEqual(['a'])
  })
  it('is empty when nothing is out of date', () => {
    expect(autoUpdatePaths([sub(), sub({ path: 'x', status: 'modified' }), sub({ path: 'y', status: 'uninitialized' })])).toEqual([])
    expect(autoUpdatePaths([])).toEqual([])
  })
})

describe('headMoved', () => {
  it('is true only when both hashes are known and differ', () => {
    expect(headMoved('a', 'b')).toBe(true)
    expect(headMoved('a', 'a')).toBe(false)
    expect(headMoved('', 'b')).toBe(false)
    expect(headMoved('a', '')).toBe(false)
    expect(headMoved(undefined, 'b')).toBe(false)
  })
})

describe('autoUpdateTargets', () => {
  const list = [
    sub({ path: 'a', parent: '', status: 'outofdate' }), sub({ path: 'b', parent: '', status: 'outofdate' }),
    sub({ path: 'c', parent: '', status: 'clean' }), sub({ path: 'b/n', parent: 'b', status: 'outofdate' }),
  ]
  it('keeps only out-of-date submodules whose gitlink changed', () => {
    expect(autoUpdateTargets(list, ['b', 'c'])).toEqual(['b'])
  })
  it('leaves submodules the user moved on purpose alone', () => {
    expect(autoUpdateTargets(list, [])).toEqual([])
  })
})
