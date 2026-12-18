import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createFollowUpStore } from '../src/features/cli/cliFollowUpStore'
import type { CliFollowUp } from '../src/features/cli/cliPlan'

const F: CliFollowUp = { kind: 'conflicts' }
const settled = (p: Promise<void>) => { let done = false; void p.then(() => { done = true }); return () => done }

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

describe('follow-up store', () => {
  it('keeps the promise pending until the follow-up is taken, and take returns it once', async () => {
    const s = createFollowUpStore(10_000)
    const done = settled(s.set('/a', F))
    await vi.advanceTimersByTimeAsync(0)
    expect(done()).toBe(false)
    expect(s.take('/b')).toBeUndefined()
    expect(s.take('/a')).toEqual(F)
    await vi.advanceTimersByTimeAsync(0)
    expect(done()).toBe(true)
    expect(s.take('/a')).toBeUndefined()
  })

  it('clear and clearAll resolve the promise and drop the entry', async () => {
    const s = createFollowUpStore(10_000)
    const a = settled(s.set('/a', F)); const b = settled(s.set('/b', F)); const c = settled(s.set('/c', F))
    s.clear('/a')
    await vi.advanceTimersByTimeAsync(0)
    expect([a(), b(), c()]).toEqual([true, false, false])
    s.clearAll()
    await vi.advanceTimersByTimeAsync(0)
    expect([b(), c()]).toEqual([true, true])
    expect(s.take('/b')).toBeUndefined()
  })

  it('an entry expires after the ttl and resolves', async () => {
    const s = createFollowUpStore(10_000)
    const done = settled(s.set('/a', F))
    await vi.advanceTimersByTimeAsync(9_999)
    expect(done()).toBe(false)
    await vi.advanceTimersByTimeAsync(2)
    expect(done()).toBe(true)
    expect(s.take('/a')).toBeUndefined()
  })

  it('a second set for the same root replaces the first and resolves it', async () => {
    const s = createFollowUpStore(10_000)
    const first = settled(s.set('/a', F))
    const second = settled(s.set('/a', { kind: 'view', view: 'history' }))
    await vi.advanceTimersByTimeAsync(0)
    expect([first(), second()]).toEqual([true, false])
    expect(s.take('/a')).toEqual({ kind: 'view', view: 'history' })
  })

  it('notifies subscribers when a follow-up is set', () => {
    const s = createFollowUpStore(10_000)
    const l = vi.fn()
    const off = s.subscribe(l)
    void s.set('/a', F)
    expect(l).toHaveBeenCalledTimes(1)
    off()
    void s.set('/b', F)
    expect(l).toHaveBeenCalledTimes(1)
  })
})
