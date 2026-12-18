import { describe, expect, it } from 'vitest'
import { createSerialQueue } from '../src/features/tabs/serialQueue'

describe('createSerialQueue', () => {
  it('runs jobs in call order even when the first is slower', async () => {
    const q = createSerialQueue()
    const log: string[] = []
    const a = q(async () => { await new Promise(r => setTimeout(r, 30)); log.push('a'); return 1 })
    const b = q(async () => { log.push('b'); return 2 })
    expect(await Promise.all([a, b])).toEqual([1, 2])
    expect(log).toEqual(['a', 'b'])
  })

  it('does not start a job before the previous one settled', async () => {
    const q = createSerialQueue()
    let running = 0
    let peak = 0
    const job = async () => { running++; peak = Math.max(peak, running); await new Promise(r => setTimeout(r, 5)); running-- }
    await Promise.all([q(job), q(job), q(job)])
    expect(peak).toBe(1)
  })

  it('a rejected job does not block the next one and still rejects its caller', async () => {
    const q = createSerialQueue()
    const a = q(async () => { throw new Error('boom') })
    const b = q(async () => 'ok')
    await expect(a).rejects.toThrow('boom')
    expect(await b).toBe('ok')
  })
})
