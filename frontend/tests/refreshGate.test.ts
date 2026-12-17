import { describe, expect, it } from 'vitest'
import { createRefreshGate } from '../src/state/refreshGate'

describe('createRefreshGate', () => {
  it('flushes immediately when nothing holds the gate', () => {
    let n = 0
    const g = createRefreshGate(() => { n++ })
    g.request()
    expect(n).toBe(1)
    expect(g.pending).toBe(false)
  })

  it('defers requests until the last release, flushing once', () => {
    let n = 0
    const g = createRefreshGate(() => { n++ })
    const r = g.hold()
    g.request(); g.request()
    expect(n).toBe(0)
    expect(g.pending).toBe(true)
    const r2 = g.hold()
    r()
    expect(n).toBe(0)
    r() // idempotent
    expect(n).toBe(0)
    r2()
    expect(n).toBe(1)
    expect(g.pending).toBe(false)
  })

  it('does not flush on release when nothing is pending', () => {
    let n = 0
    const g = createRefreshGate(() => { n++ })
    g.hold()()
    expect(n).toBe(0)
  })
})
