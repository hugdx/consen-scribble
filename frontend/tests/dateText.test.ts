import { describe, expect, it } from 'vitest'
import { relativeDate } from '../src/features/history/dateText'

const NOW = 1_000_000_000_000

describe('relativeDate', () => {
  it('uses the compact units', () => {
    expect(relativeDate(NOW / 1000 - 30, NOW)).toBe('just now')
    expect(relativeDate(NOW / 1000 - 120, NOW)).toBe('2 min ago')
    expect(relativeDate(NOW / 1000 - 7200, NOW)).toBe('2 h ago')
    expect(relativeDate(NOW / 1000 - 172800, NOW)).toBe('2 d ago')
  })
  it('falls back to the date after 30 days', () => {
    const sec = NOW / 1000 - 86400 * 40
    expect(relativeDate(sec, NOW)).toBe(new Date(sec * 1000).toLocaleDateString())
  })
})
