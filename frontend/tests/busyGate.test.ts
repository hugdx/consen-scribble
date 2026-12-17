import { describe, expect, it, vi } from 'vitest'
import { createBusyGate } from '../src/state/busyGate'

describe('createBusyGate', () => {
  it('enters once and reports busy', () => {
    const g = createBusyGate()
    expect(g.busy).toBe(false)
    const release = g.tryEnter()
    expect(release).not.toBeNull()
    expect(g.busy).toBe(true)
    expect(g.tryEnter()).toBeNull()
  })

  it('release is idempotent and frees the gate', () => {
    const g = createBusyGate()
    const release = g.tryEnter()!
    release()
    release()
    expect(g.busy).toBe(false)
    expect(g.tryEnter()).not.toBeNull()
  })

  it('a stale release does not free a later holder', () => {
    const g = createBusyGate()
    const first = g.tryEnter()!
    first()
    const second = g.tryEnter()
    first()
    expect(g.busy).toBe(true)
    second!()
    expect(g.busy).toBe(false)
  })

  it('notifies on every busy change but not on a refused enter', () => {
    const g = createBusyGate()
    const fn = vi.fn()
    const off = g.subscribe(fn)
    const release = g.tryEnter()!
    expect(fn).toHaveBeenCalledTimes(1)
    g.tryEnter()
    expect(fn).toHaveBeenCalledTimes(1)
    release()
    expect(fn).toHaveBeenCalledTimes(2)
    release()
    expect(fn).toHaveBeenCalledTimes(2)
    off()
    g.tryEnter()
    expect(fn).toHaveBeenCalledTimes(2)
  })
})
