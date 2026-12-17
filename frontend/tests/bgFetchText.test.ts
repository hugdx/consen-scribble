import { describe, expect, it } from 'vitest'
import { bgFetchLabel } from '../src/features/remote/bgFetchText'

const ev = (error: string, at: number) => ({ root: '/r', changed: false, error, at })

describe('bgFetchLabel', () => {
  it('is empty without an event', () => {
    expect(bgFetchLabel(null, 100)).toBe('')
  })
  it('shows the first line of an error', () => {
    expect(bgFetchLabel(ev('git fetch: Permission denied (publickey)\nmore', 100), 130))
      .toBe('Background fetch failed: git fetch: Permission denied (publickey)')
  })
  it('shows the age', () => {
    expect(bgFetchLabel(ev('', 100), 130)).toBe('Last background fetch: just now')
    expect(bgFetchLabel(ev('', 100), 400)).toBe('Last background fetch: 5 min ago')
    expect(bgFetchLabel(ev('', 100), 7300)).toBe('Last background fetch: 2 h ago')
  })
})
