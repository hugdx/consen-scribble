import { describe, expect, it } from 'vitest'
import { LANGUAGES, resolveLanguage } from '../src/i18n/language'

describe('resolveLanguage', () => {
  it('uses an explicit setting whatever the system says', () => {
    expect(resolveLanguage('en', ['vi-VN'])).toBe('en')
    expect(resolveLanguage('vi', ['en-US'])).toBe('vi')
    expect(resolveLanguage('vi', [])).toBe('vi')
  })
  it('follows the first known primary subtag for system', () => {
    expect(resolveLanguage('system', ['vi-VN', 'en'])).toBe('vi')
    expect(resolveLanguage('system', ['en-US', 'vi'])).toBe('en')
    expect(resolveLanguage('system', ['fr-FR', 'vi'])).toBe('vi')
    expect(resolveLanguage('system', ['VI'])).toBe('vi')
    expect(resolveLanguage('system', ['vi_VN'])).toBe('vi')
  })
  it('falls back to English', () => {
    expect(resolveLanguage('system', ['fr-FR'])).toBe('en')
    expect(resolveLanguage('system', [])).toBe('en')
    expect(resolveLanguage('system', ['', 'de'])).toBe('en')
  })
  it('lists the supported languages', () => {
    expect([...LANGUAGES]).toEqual(['en', 'vi'])
  })
})
