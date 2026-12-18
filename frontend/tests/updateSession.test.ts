import { describe, expect, it, vi } from 'vitest'
import { createUpdateSession, sessionBanner } from '../src/features/updates/updateSession'
import { updateMessage } from '../src/features/updates/updateText'
import type { UpdateResult } from '../src/api/types'
import en from '../src/i18n/en.json'
import vi_ from '../src/i18n/vi.json'

const base: UpdateResult = {
  current: '1.0.0', latest: '1.2.0', available: true, dev: false, name: '', url: 'u', notes: '', published: '',
  noReleases: false, skipped: false, notChecked: false,
}
const r = (p: Partial<UpdateResult> = {}): UpdateResult => ({ ...base, ...p })

describe('update session store', () => {
  it('starts unknown and shows nothing', () => {
    const s = createUpdateSession()
    expect(s.get().mode).toBeNull()
    expect(sessionBanner(s.get())).toBeNull()
  })
  it('keeps the answer to the question for the whole session (a remount reads the same state)', () => {
    const s = createUpdateSession()
    s.setMode('ask')
    expect(sessionBanner(s.get())).toBe('ask')
    s.setMode('off')
    expect(sessionBanner(s.get())).toBeNull()
  })
  it('hide and skip survive: skip marks the result skipped and hides', () => {
    const s = createUpdateSession()
    s.setMode('on'); s.setResult(r())
    expect(sessionBanner(s.get())).toBe('available')
    s.skip()
    expect(s.get().result?.skipped).toBe(true)
    expect(sessionBanner(s.get())).toBeNull()
    const t = createUpdateSession()
    t.setMode('on'); t.setResult(r())
    t.hide()
    expect(sessionBanner(t.get())).toBeNull()
  })
  it('a one-off check made while asking shows its release even if it was skipped', () => {
    const s = createUpdateSession()
    s.setMode('ask')
    s.setResult(r({ skipped: true }), true)
    expect(sessionBanner(s.get())).toBe('available')
    const u = createUpdateSession()
    u.setMode('ask')
    u.setResult(r({ available: false }), true)
    expect(sessionBanner(u.get())).toBe('ask')
  })
  it('enabling clears the one-off and an error shows even with nothing else to show', () => {
    const s = createUpdateSession()
    s.setMode('ask')
    s.setResult(r({ available: false }), true)
    s.setMode('on')
    expect(s.get().oneOff).toBe(false)
    s.setError('boom')
    expect(sessionBanner(s.get())).toBe('error')
    s.hide()
    expect(sessionBanner(s.get())).toBeNull()
  })
  it('notifies subscribers on every change and stops after unsubscribe', () => {
    const s = createUpdateSession()
    const f = vi.fn()
    const off = s.subscribe(f)
    s.setMode('on'); s.hide()
    expect(f).toHaveBeenCalledTimes(2)
    off(); s.setMode('off')
    expect(f).toHaveBeenCalledTimes(2)
  })
})

describe('in-flight checks', () => {
  it('only one check at a time; end releases it', () => {
    const s = createUpdateSession()
    expect(s.begin()).toBe(true)
    expect(s.get().inFlight).toBe(true)
    expect(s.begin()).toBe(false)
    s.end()
    expect(s.get().inFlight).toBe(false)
    expect(s.begin()).toBe(true)
  })
  it('a notChecked result (single-flight refusal) never overwrites a real one while a check is in flight', () => {
    const s = createUpdateSession()
    s.setMode('on'); s.setResult(r())
    s.begin()
    s.setResult(r({ notChecked: true, available: false }))
    expect(s.get().result?.available).toBe(true)
    s.end()
    s.setResult(r({ notChecked: true, available: false }))
    expect(s.get().result?.notChecked).toBe(true)
  })
  it('a late startup result does not reset a mode the user changed meanwhile', () => {
    const s = createUpdateSession()
    s.setMode('on')        // startup: the mode first
    s.begin()
    s.setMode('off')       // the user switches it off in About
    s.setResult(r())       // the startup check answers: only the result is stored
    s.end()
    expect(s.get().mode).toBe('off')
    expect(sessionBanner(s.get())).toBeNull()
  })
})

describe('update message keys exist in both catalogues', () => {
  it('every key updateMessage can return', () => {
    const results = [r({ notChecked: true }), r({ noReleases: true }), r({ dev: true }), r(), r({ available: false })]
    for (const res of results) {
      const k = updateMessage(res).key.replace(/^updates\./, '') as keyof typeof en.updates
      expect(en.updates[k]).toBeTruthy()
      expect(vi_.updates[k]).toBeTruthy()
    }
  })
})
