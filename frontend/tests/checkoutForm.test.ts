import { describe, expect, it } from 'vitest'
import { checkoutWhat, hasTrackedChanges, needsCheckoutConfirm } from '../src/features/branches/checkoutForm'
import type { FileChange } from '../src/api/types'

const f = (state: FileChange['state']): FileChange => ({ path: 'a', oldPath: '', state, binary: false, added: 0, deleted: 0 })

describe('hasTrackedChanges', () => {
  it('ignores untracked files', () => {
    expect(hasTrackedChanges({ staged: [], unstaged: [f('untracked')], conflicts: [] })).toBe(false)
  })
  it('is false for a clean tree', () => {
    expect(hasTrackedChanges({ staged: [], unstaged: [], conflicts: [] })).toBe(false)
  })
  it('counts modified, staged and conflicted files', () => {
    expect(hasTrackedChanges({ staged: [], unstaged: [f('modified')], conflicts: [] })).toBe(true)
    expect(hasTrackedChanges({ staged: [f('added')], unstaged: [], conflicts: [] })).toBe(true)
    expect(hasTrackedChanges({ staged: [], unstaged: [], conflicts: [f('modified')] })).toBe(true)
  })
})

describe('needsCheckoutConfirm', () => {
  it('only reset needs a confirmation', () => {
    expect(needsCheckoutConfirm('reset')).toBe(true)
    for (const m of ['keep', 'merge', 'stash'] as const) expect(needsCheckoutConfirm(m)).toBe(false)
  })
})

describe('checkoutWhat', () => {
  it('names the ref', () => { expect(checkoutWhat('main')).toBe('Checkout main') })
})

describe('parseSavedMode', () => {
  it('accepts keep / merge / stash, never reset or junk', async () => {
    const { parseSavedMode } = await import('../src/features/branches/checkoutForm')
    expect(parseSavedMode('stash')).toBe('stash')
    expect(parseSavedMode('merge')).toBe('merge')
    expect(parseSavedMode('reset')).toBe('keep')
    expect(parseSavedMode(null)).toBe('keep')
    expect(parseSavedMode(5)).toBe('keep')
  })
})
