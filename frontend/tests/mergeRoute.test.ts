import { describe, expect, it } from 'vitest'
import { altNavDirection, needsDiscardConfirm, shownLines, unsupportedRoute } from '../src/features/mergeeditor/mergeRoute'

describe('unsupportedRoute (Ruling 12 table, R26)', () => {
  it('sends binary and deleted conflicts to the existing sub-dialogs', () => {
    expect(unsupportedRoute('The file is binary.')).toBe('binary')
    expect(unsupportedRoute('The file was deleted on one side.')).toBe('deleted')
  })
  it('sends every other reason to the external tool', () => {
    for (const r of [
      'The file is a symbolic link.', 'The file is larger than 4 MiB.', 'The file is not UTF-8 text.',
      'The file contains lines that look like conflict markers.', 'The conflict is in a submodule.', '',
    ]) expect(unsupportedRoute(r)).toBe('external')
  })
})


describe('altNavDirection', () => {
  const ev = (key: string, inEditable = false, altKey = true) => ({ key, altKey, inEditable })
  it('maps Alt+Down and Alt+Up', () => {
    expect(altNavDirection(ev('ArrowDown'), false, false)).toBe(1)
    expect(altNavDirection(ev('ArrowUp'), false, false)).toBe(-1)
  })
  it('ignores other keys, a missing Alt, text fields, an open edit and a confirm', () => {
    expect(altNavDirection(ev('ArrowLeft'), false, false)).toBeNull()
    expect(altNavDirection(ev('ArrowDown', false, false), false, false)).toBeNull()
    expect(altNavDirection(ev('ArrowDown', true), false, false)).toBeNull()
    expect(altNavDirection(ev('ArrowDown'), true, false)).toBeNull()
    expect(altNavDirection(ev('ArrowDown'), false, true)).toBeNull()
  })
})

describe('needsDiscardConfirm', () => {
  it('asks for resolutions or an open edit draft', () => {
    expect(needsDiscardConfirm(false, false)).toBe(false)
    expect(needsDiscardConfirm(true, false)).toBe(true)
    expect(needsDiscardConfirm(false, true)).toBe(true)
  })
})

describe('shownLines', () => {
  it('grows by one page per click and stops at the total', () => {
    expect(shownLines(10, 500, 1)).toBe(10)
    expect(shownLines(5000, 500, 1)).toBe(500)
    expect(shownLines(5000, 500, 2)).toBe(1000)
    expect(shownLines(1200, 500, 3)).toBe(1200)
    expect(shownLines(5000, 500, 0)).toBe(500)
  })
})
