import { describe, expect, it } from 'vitest'
import { unsupportedRoute } from '../src/features/mergeeditor/mergeRoute'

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
