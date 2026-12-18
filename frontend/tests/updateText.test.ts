import { describe, expect, it } from 'vitest'
import { bannerKind, updateMessage } from '../src/features/updates/updateText'
import type { UpdateResult } from '../src/api/types'

const base: UpdateResult = {
  current: '1.0.0', latest: '', available: false, dev: false, name: '', url: '', notes: '', published: '',
  noReleases: false, skipped: false, notChecked: false,
}
const r = (p: Partial<UpdateResult>): UpdateResult => ({ ...base, ...p })

describe('updateMessage', () => {
  it('an available release names the new and the running version', () => {
    expect(updateMessage(r({ available: true, latest: '1.2.0' })))
      .toEqual({ key: 'updates.available', params: { version: '1.2.0', current: '1.0.0' } })
  })
  it('no newer release says up to date, with the running version', () => {
    expect(updateMessage(r({ latest: '1.0.0' }))).toEqual({ key: 'updates.upToDate', params: { version: '1.0.0' } })
  })
  it('a development build reports the latest release', () => {
    expect(updateMessage(r({ dev: true, current: '1.0.0-dirty', latest: '1.2.0' })))
      .toEqual({ key: 'updates.devBuild', params: { latest: '1.2.0' } })
  })
  it('no releases', () => {
    expect(updateMessage(r({ noReleases: true }))).toEqual({ key: 'updates.noReleases', params: {} })
  })
  it('no request sent (NotChecked) is not "up to date"', () => {
    expect(updateMessage(r({ notChecked: true }))).toEqual({ key: 'updates.notChecked', params: {} })
  })
})

describe('bannerKind', () => {
  it('asks before any request', () => {
    expect(bannerKind('ask', null)).toBe('ask')
  })
  it('shows an available release only when the check is on', () => {
    const avail = r({ available: true, latest: '1.2.0' })
    expect(bannerKind('on', avail)).toBe('available')
    expect(bannerKind('off', avail)).toBeNull()
  })
  it('shows nothing when up to date, not checked, not yet answered or skipped', () => {
    expect(bannerKind('on', r({ latest: '1.0.0' }))).toBeNull()
    expect(bannerKind('on', r({ notChecked: true }))).toBeNull()
    expect(bannerKind('on', null)).toBeNull()
    expect(bannerKind('on', r({ available: true, latest: '1.2.0', skipped: true }))).toBeNull()
  })
})
