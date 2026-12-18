import { describe, expect, it } from 'vitest'
import {
  DEFAULT_SETTINGS, REPO_KEYS, effectiveSettings, legacySettings, normalizeRepoValues, normalizeSettings,
  pendingRepoWrite, splitPatch, writeTarget,
} from '../src/state/settingsModel'

describe('normalizeSettings', () => {
  it('turns an empty object into the defaults', () => {
    expect(normalizeSettings({})).toEqual(DEFAULT_SETTINGS)
    expect(normalizeSettings(null)).toEqual(DEFAULT_SETTINGS)
    expect(DEFAULT_SETTINGS).toMatchObject({ theme: 'dark', codeFontFamily: '', codeFontSize: 12, relativeDates: true, graphColors: {}, confirmations: {}, hotkeys: {}, checkSetupAtStartup: true })
  })
  it('clamps, rejects and drops', () => {
    const s = normalizeSettings({ tabSize: 99, theme: 'blue', highlight: 'yes', backgroundFetchMinutes: 7, codeFontSize: 3.6, extra: 1 })
    expect(s.tabSize).toBe(16)
    expect(s.theme).toBe('dark')
    expect(s.highlight).toBe(true)
    expect(s.backgroundFetchMinutes).toBe(0)
    expect(s.codeFontSize).toBe(9)
    expect('extra' in s).toBe(false)
  })
  it('keeps only boolean confirmations', () => {
    expect(normalizeSettings({ confirmations: { dropStash: false, x: 'no' } }).confirmations).toEqual({ dropStash: false })
  })
  it('validates hotkeys, fonts, enums and graph colours', () => {
    const s = normalizeSettings({
      hotkeys: { a: 'Ctrl+K', b: 3 }, codeFontFamily: 'a{b}', blameDetectMoves: 2, graphOrder: 'topo',
      graphColors: { dark: { lane0: '#aabbcc', lane1: 'red' }, light: 'x', bogus: {} },
    })
    expect(s.hotkeys).toEqual({ a: 'Ctrl+K' })
    expect(s.codeFontFamily).toBe('')
    expect(normalizeSettings({ codeFontFamily: 'Fira Code, monospace' }).codeFontFamily).toBe('Fira Code, monospace')
    expect(s.blameDetectMoves).toBe(2)
    expect(s.graphOrder).toBe('topo')
    expect(s.graphColors).toEqual({ dark: { lane0: '#aabbcc' } })
  })
})

describe('language setting', () => {
  it('defaults to system and rejects unknown values', () => {
    expect(DEFAULT_SETTINGS.language).toBe('system')
    expect(normalizeSettings({}).language).toBe('system')
    expect(normalizeSettings({ language: 'xx' }).language).toBe('system')
    expect(normalizeSettings({ language: 3 }).language).toBe('system')
  })
  it('keeps en, vi and system', () => {
    for (const l of ['en', 'vi', 'system']) expect(normalizeSettings({ language: l }).language).toBe(l)
  })
  it('is global only', () => {
    expect(REPO_KEYS).not.toContain('language')
    expect(normalizeRepoValues({ language: 'vi' })).toEqual({})
    expect(writeTarget('language', { tabSize: 2 })).toBe('global')
  })
})

describe('mergeEditor setting', () => {
  it('defaults to builtin and rejects unknown values', () => {
    expect(DEFAULT_SETTINGS.mergeEditor).toBe('builtin')
    expect(normalizeSettings({}).mergeEditor).toBe('builtin')
    expect(normalizeSettings({ mergeEditor: 'x' }).mergeEditor).toBe('builtin')
    expect(normalizeSettings({ mergeEditor: 3 }).mergeEditor).toBe('builtin')
  })
  it('keeps builtin and mergetool', () => {
    for (const m of ['builtin', 'mergetool']) expect(normalizeSettings({ mergeEditor: m }).mergeEditor).toBe(m)
  })
  it('is global only', () => {
    expect(REPO_KEYS).not.toContain('mergeEditor')
    expect(normalizeRepoValues({ mergeEditor: 'mergetool' })).toEqual({})
    expect(writeTarget('mergeEditor', { tabSize: 2 })).toBe('global')
  })
})

describe('code font validation', () => {
  it('rejects quotes, backslash and !', () => {
    for (const f of ['a"b"c', "a'b", 'a\\b', 'a!b']) expect(normalizeSettings({ codeFontFamily: f }).codeFontFamily).toBe('')
  })
})

describe('legacy quoted fonts', () => {
  it('keeps the names and drops the quotes', () => {
    expect(normalizeSettings({ codeFontFamily: '"Fira Code", monospace' }).codeFontFamily).toBe('Fira Code, monospace')
    expect(normalizeSettings({ codeFontFamily: '3270' }).codeFontFamily).toBe('3270')
  })
})

describe('graph colour keys', () => {
  it('keeps only known keys with #rrggbb values', () => {
    expect(normalizeSettings({ graphColors: { light: { lane0: '#000000', bogus: '#111111', lane1: 'red' } } }).graphColors)
      .toEqual({ light: { lane0: '#000000' } })
  })
})

describe('repository layer', () => {
  it('repo overrides global', () => {
    const e = effectiveSettings({ ...DEFAULT_SETTINGS, tabSize: 4, theme: 'light' }, { tabSize: 8 })
    expect(e.tabSize).toBe(8)
    expect(e.theme).toBe('light')
    expect(normalizeRepoValues({ tabSize: 8, theme: 'dark' })).toEqual({ tabSize: 8 })
  })
  it('lists the eleven overridable keys', () => {
    expect([...REPO_KEYS].sort()).toEqual([
      'backgroundFetchMinutes', 'backgroundFetchPrune', 'commitAutoWrap', 'commitLineLength', 'commitShowGuide',
      'commitShowIgnored', 'commitShowUntracked', 'commitWarnSecondLine', 'diffRulerColumn', 'tabSize', 'updateSubmodulesOnCheckout',
    ])
  })
  it('writes to the layer that supplies the key', () => {
    expect(writeTarget('commitShowUntracked', { commitShowUntracked: false })).toBe('repo')
    expect(writeTarget('commitShowUntracked', {})).toBe('global')
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    expect(writeTarget('theme', { theme: 'x' } as any)).toBe('global')
  })
  it('splits a patch by target', () => {
    expect(splitPatch({ tabSize: 2, theme: 'light' }, { tabSize: 8 })).toEqual({ global: { theme: 'light' }, repo: { tabSize: 2 } })
  })
  it('pendingRepoWrite keeps its root and drops non-repo keys', () => {
    expect(pendingRepoWrite('/a', { tabSize: 8 }, { commitAutoWrap: true })).toEqual({ root: '/a', values: { tabSize: 8, commitAutoWrap: true } })
    expect(pendingRepoWrite('/a', { tabSize: 8 }, { theme: 'light' })).toEqual({ root: '/a', values: { tabSize: 8 } })
  })
})

describe('legacySettings', () => {
  it('reads the old localStorage copy', () => {
    expect(legacySettings(null)).toBeNull()
    expect(legacySettings('{bad')).toBeNull()
    expect(legacySettings('[1]')).toBeNull()
    expect(legacySettings('{"tabSize":3,"bogus":1}')).toEqual({ tabSize: 3 })
    expect(legacySettings('{"highlight":"x"}')).toEqual({})
  })
})
