import { describe, expect, it } from 'vitest'
import { isTextEntry } from '../src/components/textEntry'

describe('isTextEntry', () => {
  it('accepts editable text, search and untyped inputs', () => {
    expect(isTextEntry({ tagName: 'INPUT', type: 'text' })).toBe(true)
    expect(isTextEntry({ tagName: 'input', type: 'search' })).toBe(true)
    expect(isTextEntry({ tagName: 'INPUT', type: '' })).toBe(true)
    expect(isTextEntry({ tagName: 'INPUT' })).toBe(true)
  })
  it('rejects read-only inputs', () => expect(isTextEntry({ tagName: 'INPUT', type: 'text', readOnly: true })).toBe(false))
  it('rejects radios, checkboxes and buttons', () => {
    expect(isTextEntry({ tagName: 'INPUT', type: 'radio' })).toBe(false)
    expect(isTextEntry({ tagName: 'INPUT', type: 'checkbox' })).toBe(false)
    expect(isTextEntry({ tagName: 'BUTTON' })).toBe(false)
  })
  it('rejects textareas and missing targets', () => {
    expect(isTextEntry({ tagName: 'TEXTAREA' })).toBe(false)
    expect(isTextEntry(null)).toBe(false)
  })
})
