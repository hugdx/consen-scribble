import { describe, expect, it } from 'vitest'
import { GLOBAL_HOTKEYS, assignHotkey, effectiveHotkeys, hotkeyOwner, validateHotkey } from '../src/state/hotkeyModel'

describe('GLOBAL_HOTKEYS', () => {
  it('has unique ids, and the Ctrl+I entry is revisionFilter', () => {
    const ids = GLOBAL_HOTKEYS.map(h => h.id)
    expect(new Set(ids).size).toBe(ids.length)
    expect(GLOBAL_HOTKEYS.find(h => h.keys === 'Ctrl+I')?.id).toBe('revisionFilter')
    expect(GLOBAL_HOTKEYS.find(h => h.keys === 'Ctrl+E')?.id).toBe('focusFilter')
  })
  it('has no duplicate default keys', () => {
    const keys = GLOBAL_HOTKEYS.map(h => h.keys)
    expect(new Set(keys).size).toBe(keys.length)
  })
})

describe('effectiveHotkeys', () => {
  it('applies overrides and keeps unassigned entries', () => {
    const eff = effectiveHotkeys(GLOBAL_HOTKEYS, { commit: 'Ctrl+Alt+K', push: '' })
    expect(eff).toHaveLength(GLOBAL_HOTKEYS.length)
    expect(eff.find(h => h.id === 'commit')?.keys).toBe('Ctrl+Alt+K')
    expect(eff.find(h => h.id === 'push')?.keys).toBe('')
    expect(eff.find(h => h.id === 'createBranch')?.keys).toBe('Ctrl+B')
  })
})

describe('validateHotkey', () => {
  it('accepts Ctrl/Alt combinations and function keys', () => {
    expect(validateHotkey('Ctrl+K')).toBeNull()
    expect(validateHotkey('F7')).toBeNull()
    expect(validateHotkey('Shift+F7')).toBeNull()
    expect(validateHotkey('Alt+Left')).toBeNull()
  })
  it('refuses keys without Ctrl or Alt', () => {
    const m = 'Use Ctrl or Alt with a letter, digit or navigation key'
    expect(validateHotkey('K')).toBe(m)
    expect(validateHotkey('Shift+K')).toBe(m)
    expect(validateHotkey('Enter')).toBe(m)
  })
  it('refuses F5', () => {
    expect(validateHotkey('F5')).toBe('F5 always refreshes')
  })
  it('refuses a lone modifier and an empty key', () => {
    const m = 'Press a key with the modifier'
    expect(validateHotkey('Ctrl')).toBe(m)
    expect(validateHotkey('Ctrl+Control')).toBe(m)
    expect(validateHotkey('Shift+Shift')).toBe(m)
    expect(validateHotkey('Ctrl+Alt+Meta')).toBe(m)
    expect(validateHotkey('')).toBe(m)
  })
})

describe('hotkeyOwner', () => {
  const eff = effectiveHotkeys(GLOBAL_HOTKEYS, {})
  it('finds another global hotkey', () => {
    expect(hotkeyOwner('Ctrl+B', 'commit', eff, [])).toEqual({ id: 'createBranch', label: 'Create branch' })
  })
  it('finds a script', () => {
    expect(hotkeyOwner('Ctrl+Alt+R', 'x', eff, [{ id: 's1', name: 'Build', hotkey: 'Ctrl+Alt+R' }]))
      .toEqual({ id: 'script:s1', label: 'Build' })
  })
  it('ignores itself and unassigned entries', () => {
    expect(hotkeyOwner('Ctrl+B', 'createBranch', eff, [])).toBeNull()
    const un = effectiveHotkeys(GLOBAL_HOTKEYS, { createBranch: '' })
    expect(hotkeyOwner('Ctrl+B', 'commit', un, [])).toBeNull()
    expect(hotkeyOwner('', 'commit', un, [{ id: 's', name: 'S', hotkey: '' }])).toBeNull()
  })
})

describe('assignHotkey', () => {
  it('unassigns the previous owner', () => {
    expect(assignHotkey({}, GLOBAL_HOTKEYS, 'commit', 'Ctrl+B')).toEqual({ commit: 'Ctrl+B', createBranch: '' })
  })
  it('removes an override equal to the default', () => {
    expect(assignHotkey({ commit: 'Ctrl+B', createBranch: '' }, GLOBAL_HOTKEYS, 'commit', 'Ctrl+Space'))
      .toEqual({ createBranch: '' })
  })
  it('clears with an empty key and does not mutate', () => {
    const o = { commit: 'Ctrl+K' }
    expect(assignHotkey(o, GLOBAL_HOTKEYS, 'push', '')).toEqual({ commit: 'Ctrl+K', push: '' })
    expect(o).toEqual({ commit: 'Ctrl+K' })
  })
})
