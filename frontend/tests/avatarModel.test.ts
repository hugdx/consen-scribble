import { describe, expect, it } from 'vitest'
import { avatarColorIndex, avatarInitials, avatarSrc } from '../src/features/hosting/avatarModel'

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

describe('avatarSrc', () => {
  it('asks the local middleware for twice the pixel size', () => {
    expect(avatarSrc('gravatar', 'a+b@x', 16)).toBe('/_consen/avatar?email=a%2Bb%40x&size=32')
    expect(avatarSrc('custom', 'a@x', 48)).toBe('/_consen/avatar?email=a%40x&size=96')
  })
  it('is empty for off, initials, unknown providers and an empty address', () => {
    expect(avatarSrc('off', 'a@x', 16)).toBe('')
    expect(avatarSrc('initials', 'a@x', 16)).toBe('')
    expect(avatarSrc('', 'a@x', 16)).toBe('')
    expect(avatarSrc('gravatar', '  ', 16)).toBe('')
  })
})
