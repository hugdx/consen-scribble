import { describe, expect, it } from 'vitest'
import { GLOBAL_HOTKEYS, assignHotkey, effectiveHotkeys, globalKeyBlocked, hotkeyOwner, validateHotkey } from '../src/state/hotkeyModel'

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

describe('toggleConsole', () => {
  it('is Ctrl+` in Navigation and conflicts with nothing', () => {
    const h = GLOBAL_HOTKEYS.find(x => x.id === 'toggleConsole')
    expect(h).toMatchObject({ keys: 'Ctrl+`', command: 'toggleConsole', label: 'Console', group: 'Navigation' })
    expect(hotkeyOwner('Ctrl+`', 'toggleConsole', effectiveHotkeys(GLOBAL_HOTKEYS, {}), [])).toBeNull()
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

describe('repository tab hotkeys', () => {
  const by = (id: string) => GLOBAL_HOTKEYS.find(h => h.id === id)
  it('are in the table with their keys and group', () => {
    expect(by('newRepoTab')).toMatchObject({ keys: 'Ctrl+Shift+T', command: 'newRepoTab', label: 'New tab', group: 'Repository' })
    expect(by('nextRepoTab')).toMatchObject({ keys: 'Ctrl+PageDown', command: 'nextRepoTab', label: 'Next tab', group: 'Repository' })
    expect(by('prevRepoTab')).toMatchObject({ keys: 'Ctrl+PageUp', command: 'prevRepoTab', label: 'Previous tab', group: 'Repository' })
  })
  it('collide with no other default key', () => {
    const eff = effectiveHotkeys(GLOBAL_HOTKEYS, {})
    for (const id of ['newRepoTab', 'nextRepoTab', 'prevRepoTab']) {
      const h = by(id)!
      expect(hotkeyOwner(h.keys, id, eff, [])).toBeNull()
      expect(validateHotkey(h.keys)).toBeNull()
    }
  })
})

describe('globalKeyBlocked', () => {
  const none = { dialogOpen: false, target: null }
  const input = { tagName: 'INPUT', type: 'text' }
  const area = { tagName: 'TEXTAREA' } // xterm's helper element is a textarea
  it('lets a shortcut through when nothing is in the way', () => {
    expect(globalKeyBlocked('Ctrl+PageDown', 'nextRepoTab', none)).toBe(false)
    expect(globalKeyBlocked('Ctrl+W', 'closeRepo', { dialogOpen: false, target: { tagName: 'BUTTON' } })).toBe(false)
  })
  it('blocks every shortcut while a modal dialog is open (long operations are not covered by the busy gate)', () => {
    for (const [name, cmd] of [['Ctrl+W', 'closeRepo'], ['Ctrl+Shift+T', 'newRepoTab'], ['Ctrl+PageUp', 'prevRepoTab'], ['Ctrl+O', 'openRepo']] as const) {
      expect(globalKeyBlocked(name, cmd, { dialogOpen: true, target: null })).toBe(true)
    }
    expect(globalKeyBlocked('Ctrl+K', undefined, { dialogOpen: true, target: null })).toBe(true) // a script key
  })
  it('keeps the tab shortcuts out of text inputs, text areas (terminal) and editable content', () => {
    for (const name of ['Ctrl+Shift+T', 'Ctrl+PageDown', 'Ctrl+PageUp']) {
      const cmd = name === 'Ctrl+Shift+T' ? 'newRepoTab' : name === 'Ctrl+PageDown' ? 'nextRepoTab' : 'prevRepoTab'
      expect(globalKeyBlocked(name, cmd, { dialogOpen: false, target: input })).toBe(true)
      expect(globalKeyBlocked(name, cmd, { dialogOpen: false, target: area })).toBe(true)
      expect(globalKeyBlocked(name, cmd, { dialogOpen: false, target: { tagName: 'DIV', isContentEditable: true } })).toBe(true)
    }
  })
  it('inside the terminal only the app keys act; Ctrl+W and the rest stay with the shell', () => {
    const term = { dialogOpen: false, target: area, terminal: true }
    expect(globalKeyBlocked('Ctrl+`', 'toggleConsole', term)).toBe(false)
    expect(globalKeyBlocked('Ctrl+PageDown', 'nextRepoTab', term)).toBe(false)
    expect(globalKeyBlocked('Ctrl+PageUp', 'prevRepoTab', term)).toBe(false)
    expect(globalKeyBlocked('Ctrl+Shift+T', 'newRepoTab', term)).toBe(false)
    expect(globalKeyBlocked('Ctrl+W', 'closeRepo', term)).toBe(true)
    expect(globalKeyBlocked('Ctrl+B', 'createBranch', term)).toBe(true)
    expect(globalKeyBlocked('Ctrl+K', undefined, term)).toBe(true) // a script key
    expect(globalKeyBlocked('Ctrl+`', 'toggleConsole', { ...term, dialogOpen: true })).toBe(true)
  })
  it('keeps the older rule for other shortcuts: Ctrl and Alt keys still work in a field, bare keys do not', () => {
    expect(globalKeyBlocked('Ctrl+O', 'openRepo', { dialogOpen: false, target: input })).toBe(false)
    expect(globalKeyBlocked('F8', 'quickPullOrFetch', { dialogOpen: false, target: input })).toBe(true)
    expect(globalKeyBlocked('Alt+Left', 'navigateBack', { dialogOpen: false, target: input })).toBe(true)
  })
})
