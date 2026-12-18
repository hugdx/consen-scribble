import { describe, expect, it } from 'vitest'
import { configChanges, configFields, inheritedValue, lastValues, normalizeConfigKey, valueCounts } from '../src/features/settings/gitConfigForm'
import type { ConfigEntry } from '../src/api/types'

const none: Record<'global' | 'local' | 'system', ConfigEntry[]> = { global: [], local: [], system: [] }

describe('configFields', () => {
  it('lists the fields in order', () => {
    expect(configFields({}).map(f => f.key)).toEqual([
      'user.name', 'user.email', 'core.editor', 'merge.tool', 'diff.tool', 'commit.template', 'core.autocrlf',
      'i18n.commitEncoding', 'i18n.logOutputEncoding', 'credential.helper',
    ])
  })
  it('puts the tool rows right after the tool name', () => {
    const keys = configFields({ 'merge.tool': 'meld', 'diff.tool': 'kdiff3' }).map(f => f.key)
    expect(keys).toEqual([
      'user.name', 'user.email', 'core.editor', 'merge.tool', 'mergetool.meld.path', 'mergetool.meld.cmd',
      'diff.tool', 'difftool.kdiff3.path', 'difftool.kdiff3.cmd', 'commit.template', 'core.autocrlf',
      'i18n.commitEncoding', 'i18n.logOutputEncoding', 'credential.helper',
    ])
  })
  it('ignores a blank tool name', () => {
    expect(configFields({ 'merge.tool': '  ' }).map(f => f.key)).toEqual(configFields({}).map(f => f.key))
  })
})

describe('lastValues / valueCounts', () => {
  const list = [{ key: 'a', value: '1' }, { key: 'a', value: '2' }, { key: 'b', value: '' }]
  it('keeps the last value per key', () => expect(lastValues(list)).toEqual({ a: '2', b: '' }))
  it('counts values per key', () => expect(valueCounts(list)).toEqual({ a: 2, b: 1 }))
})

describe('inheritedValue', () => {
  const lists = { local: [], global: [{ key: 'user.name', value: 'G' }], system: [{ key: 'user.name', value: 'S' }] }
  it('local inherits from global', () => expect(inheritedValue('user.name', 'local', lists)).toEqual({ value: 'G', scope: 'global' }))
  it('global inherits from system', () => expect(inheritedValue('user.name', 'global', lists)).toEqual({ value: 'S', scope: 'system' }))
  it('system inherits nothing', () => expect(inheritedValue('user.name', 'system', lists)).toBeNull())
  it('local falls through to system', () =>
    expect(inheritedValue('user.name', 'local', { ...lists, global: [] })).toEqual({ value: 'S', scope: 'system' }))
  it('nothing set anywhere', () => expect(inheritedValue('user.name', 'local', none)).toBeNull())
})

describe('configChanges', () => {
  it('unset and set, keys sorted', () =>
    expect(configChanges({ a: '1', b: '2' }, { a: '1', b: '', c: 'x' })).toEqual([
      { op: 'unset', key: 'b' }, { op: 'set', key: 'c', value: 'x' },
    ]))
  it('unchanged gives nothing', () => expect(configChanges({ a: '1' }, { a: '1' })).toEqual([]))
  it('a missing key is empty', () => expect(configChanges({ a: '1' }, {})).toEqual([{ op: 'unset', key: 'a' }]))
  it('a real empty value that is left alone is not touched', () => expect(configChanges({ a: '' }, { a: '' })).toEqual([]))
})

describe('normalizeConfigKey (git lowercases section and variable name)', () => {
  it('lowercases the section and the last part, keeps the subsection', () => {
    expect(normalizeConfigKey('i18n.commitEncoding')).toBe('i18n.commitencoding')
    expect(normalizeConfigKey('User.Name')).toBe('user.name')
    expect(normalizeConfigKey('mergetool.Meld.Path')).toBe('mergetool.Meld.path')
    expect(normalizeConfigKey('a.b.C.d')).toBe('a.b.C.d')
  })
  it('a camelCase field finds the value git listed in lower case', () => {
    const v = lastValues([{ key: 'i18n.commitencoding', value: 'latin1' }])
    expect(v[normalizeConfigKey('i18n.commitEncoding')]).toBe('latin1')
  })
  it('inheritedValue finds it too', () => {
    const lists = { local: [], global: [{ key: 'i18n.logoutputencoding', value: 'utf-16' }], system: [] }
    expect(inheritedValue('i18n.logOutputEncoding', 'local', lists)).toEqual({ value: 'utf-16', scope: 'global' })
  })
  it('configChanges on normalised keys unsets a camelCase field', () =>
    expect(configChanges({ [normalizeConfigKey('i18n.commitEncoding')]: 'latin1' }, { 'i18n.commitencoding': '' }))
      .toEqual([{ op: 'unset', key: 'i18n.commitencoding' }]))
})
