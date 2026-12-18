import { describe, expect, it } from 'vitest'
import { avatarColorIndex, avatarImageVisible, avatarInitials, avatarShown, avatarSrc, avatarUrlChanged } from '../src/features/hosting/avatarModel'

describe('avatarInitials', () => {
  it.each([
    ['Ada Lovelace', '', 'AL'],
    ['ada', '', 'A'],
    ['  Nguyễn Văn Ánh ', '', 'NÁ'],
    ['Nguyễn Văn Ánh', '', 'NÁ'], // decomposed accents
    ['', 'zed@x.io', 'Z'],
    ['   ', 'zed@x.io', 'Z'],
    ['', '', '?'],
    ['(bot) 42', '', 'B4'],
    ['!!!', '', '?'],
    ['Mary Jane Watson', '', 'MW'],
    ['straße ßen', '', 'SS'], // ß upper-cases to SS: only the first code point is kept
    ['ﬁsh x', '', 'FX'], // the ﬁ ligature upper-cases to FI
  ])('%j / %j -> %s', (name, email, want) => {
    expect(avatarInitials(name, email)).toBe(want)
  })
})

describe('avatarColorIndex', () => {
  it('ignores case and surrounding blanks and stays within 0-7', () => {
    expect(avatarColorIndex('A@x')).toBe(avatarColorIndex(' a@x '))
    for (const e of ['', 'a@x', 'zed@x.io', 'ünï@çode.org', 'x'.repeat(500)]) {
      const i = avatarColorIndex(e)
      expect(Number.isInteger(i) && i >= 0 && i <= 7).toBe(true)
    }
  })
  it('is fnv1a(lower(trim(email))) % 8', () => {
    // fnv1a-32 of "a" is 0xE40C292C; 0xE40C292C % 8 = 4
    expect(avatarColorIndex('a')).toBe(4)
    expect(avatarColorIndex('')).toBe(0x811c9dc5 % 8)
  })
  it('spreads different addresses over several colours', () => {
    const seen = new Set(['a@x', 'b@x', 'c@x', 'd@x', 'e@x', 'f@x'].map(avatarColorIndex))
    expect(seen.size).toBeGreaterThan(2)
  })
})

describe('avatarInitials length', () => {
  it('is one code point per picked word', () => {
    expect(Array.from(avatarInitials('straße ßen', ''))).toHaveLength(2)
    expect(Array.from(avatarInitials('ﬁsh x', ''))).toHaveLength(2)
  })
})

describe('avatarSrc', () => {
  const H = '811c9dc5' // fnv1a of ''
  it('asks the local middleware for twice the pixel size', () => {
    expect(avatarSrc('gravatar', 'a+b@x', 16, '')).toBe(`/_consen/avatar?email=a%2Bb%40x&size=32&p=gravatar&v=${H}`)
    expect(avatarSrc('custom', 'a@x', 48, '')).toBe(`/_consen/avatar?email=a%40x&size=96&p=custom&v=${H}`)
  })
  it('differs by provider and by template, so mounted images reload', () => {
    expect(avatarSrc('gravatar', 'a@x', 16, '')).not.toBe(avatarSrc('custom', 'a@x', 16, ''))
    expect(avatarSrc('custom', 'a@x', 16, 'https://h/{md5}')).not.toBe(avatarSrc('custom', 'a@x', 16, 'https://h/{sha256}'))
    expect(avatarSrc('custom', 'a@x', 16, 'https://h/{md5}')).toBe(avatarSrc('custom', 'a@x', 16, 'https://h/{md5}'))
  })
  it('differs after the cache was cleared', () => {
    expect(avatarSrc('gravatar', 'a@x', 16, '', 1)).not.toBe(avatarSrc('gravatar', 'a@x', 16, ''))
    expect(avatarSrc('gravatar', 'a@x', 16, '', 1)).toContain('size=32&p=gravatar')
  })
  it('is empty for off, initials, unknown providers and an empty address', () => {
    expect(avatarSrc('off', 'a@x', 16, '')).toBe('')
    expect(avatarSrc('initials', 'a@x', 16, '')).toBe('')
    expect(avatarSrc('', 'a@x', 16, '')).toBe('')
    expect(avatarSrc('gravatar', '  ', 16, '')).toBe('')
  })
})

describe('avatarShown / avatarUrlChanged', () => {
  const saved = { provider: 'custom', customUrl: 'https://h/{md5}' }
  it('shows custom while it is picked, else the saved provider, else off', () => {
    expect(avatarShown({ provider: 'gravatar' }, true)).toBe('custom')
    expect(avatarShown({ provider: 'gravatar' }, false)).toBe('gravatar')
    expect(avatarShown(undefined, false)).toBe('off')
  })
  it('only a custom choice with a new provider or URL can be applied', () => {
    expect(avatarUrlChanged(saved, 'custom', 'https://h/{md5}')).toBe(false)
    expect(avatarUrlChanged(saved, 'custom', 'https://h/{sha256}')).toBe(true)
    expect(avatarUrlChanged({ provider: 'gravatar', customUrl: '' }, 'custom', '')).toBe(true)
    expect(avatarUrlChanged(undefined, 'custom', 'x')).toBe(true)
    expect(avatarUrlChanged(saved, 'gravatar', 'zzz')).toBe(false)
  })
})

describe('avatarImageVisible', () => {
  it('hides only an image that failed for this very address', () => {
    expect(avatarImageVisible('/a?x=1', '')).toBe(true)
    expect(avatarImageVisible('/a?x=1', '/a?x=1')).toBe(false)
    expect(avatarImageVisible('/a?x=2', '/a?x=1')).toBe(true)
    expect(avatarImageVisible('', '')).toBe(false)
  })
})
