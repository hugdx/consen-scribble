import { describe, expect, it } from 'vitest'
import type { Build, BuildServerConfig, BuildStatus, BuildStatusPage } from '../src/api/types'
import {
  STATE_LABEL, adoptConfig, applyPage, durationText, fieldsFor, hashesToQuery, nextPollDelay, normalizeConfig, pollWait, shouldQuery, statusTitle,
} from '../src/features/buildstatus/buildModel'

const page = (running: boolean, statuses: Record<string, BuildStatus> = {}): BuildStatusPage => ({ statuses, running, fetched: 1000 })
const st = (state: BuildStatus['state'], count = 1): BuildStatus => ({ state, summary: '', url: '', count })
const build = (o: Partial<Build>): Build => ({ id: '1', name: 'ci', hash: 'a'.repeat(40), state: 'success', description: '', url: '', started: 0, finished: 0, ...o })
const cfg = (o: Partial<BuildServerConfig> = {}): BuildServerConfig => ({ type: '', remote: '', url: '', project: '', job: '', definitions: '', ...o })

describe('STATE_LABEL', () => {
  it('names every state', () => {
    expect(STATE_LABEL).toEqual({
      success: 'Succeeded', failure: 'Failed', running: 'Running', pending: 'Pending',
      cancelled: 'Cancelled', skipped: 'Skipped', unknown: 'Unknown',
    })
  })
})

describe('nextPollDelay', () => {
  it('polls every minute only while a build runs and the window is visible', () => {
    expect(nextPollDelay(page(true), true)).toBe(60000)
    expect(nextPollDelay(page(true), false)).toBeNull()
    expect(nextPollDelay(page(false), true)).toBeNull()
    expect(nextPollDelay(null, true)).toBeNull()
  })
})

describe('hashesToQuery', () => {
  it('removes duplicates and caps at 200', () => {
    expect(hashesToQuery(['a', 'b', 'a', 'c', 'b'], {})).toEqual(['a', 'b', 'c'])
    const many = Array.from({ length: 300 }, (_, i) => `h${i}`)
    expect(hashesToQuery(many, {})).toHaveLength(200)
    expect(hashesToQuery(many, {}, 5)).toEqual(['h0', 'h1', 'h2', 'h3', 'h4'])
  })
  it('asks for unknown hashes first and then the known ones again (running builds must update)', () => {
    expect(hashesToQuery(['a', 'b', 'c'], { b: 1 })).toEqual(['a', 'c', 'b'])
  })
  it('keeps the cap after reordering', () => {
    expect(hashesToQuery(['a', 'b', 'c'], { a: 1 }, 2)).toEqual(['b', 'c'])
  })
})

describe('applyPage', () => {
  it('merges into the same root, new keys winning', () => {
    const prev = { root: '/r', value: { a: st('running'), b: st('success') } }
    const next = applyPage(prev, '/r', page(false, { a: st('failure'), c: st('pending') }))
    expect(next.root).toBe('/r')
    expect(Object.keys(next.value).sort()).toEqual(['a', 'b', 'c'])
    expect(next.value.a.state).toBe('failure')
    expect(next.value.b.state).toBe('success')
  })
  it('statuses of another root are ignored', () => {
    const prev = { root: '/r', value: { a: st('running'), b: st('success') } }
    const next = applyPage(prev, '/other', page(false, { c: st('pending') }))
    expect(next).toEqual({ root: '/other', value: { c: st('pending') } })
  })
  it('starts from nothing', () => {
    expect(applyPage(null, '/r', page(false, { a: st('success') }))).toEqual({ root: '/r', value: { a: st('success') } })
  })
})

describe('durationText', () => {
  it('finished build: its duration', () => {
    expect(durationText(build({ started: 1000, finished: 1125 }), 5000)).toBe('2 min 5 s')
    expect(durationText(build({ started: 1000, finished: 1042 }), 5000)).toBe('42 s')
    expect(durationText(build({ started: 1000, finished: 1000 + 3600 + 120 }), 9999)).toBe('1 h 2 min')
  })
  it('running build: time since the start', () => {
    expect(durationText(build({ state: 'running', started: 970, finished: 0 }), 1000)).toBe('30 s')
  })
  it('unknown start gives nothing', () => {
    expect(durationText(build({ started: 0, finished: 0 }), 1000)).toBe('')
    expect(durationText(build({ state: 'running', started: 0 }), 1000)).toBe('')
    expect(durationText(build({ started: 0, finished: 500 }), 1000)).toBe('')
  })
  it('never negative', () => {
    expect(durationText(build({ state: 'running', started: 2000 }), 1000)).toBe('0 s')
  })
})

describe('fieldsFor and normalizeConfig', () => {
  it('shows the fields each type uses', () => {
    expect(fieldsFor('')).toEqual(['remote'])
    expect(fieldsFor('none')).toEqual([])
    expect(fieldsFor('github-actions')).toEqual(['remote'])
    expect(fieldsFor('gitlab')).toEqual(['remote', 'url', 'project'])
    expect(fieldsFor('azure')).toEqual(['remote', 'url', 'project', 'definitions'])
    expect(fieldsFor('jenkins')).toEqual(['url', 'job'])
  })
  it('trims and blanks the fields the type does not use', () => {
    const c = cfg({ type: 'jenkins', remote: 'origin', url: ' https://j.example.com/ ', project: 'p', job: ' folder/job ', definitions: '1' })
    expect(normalizeConfig(c)).toEqual(cfg({ type: 'jenkins', url: 'https://j.example.com/', job: 'folder/job' }))
  })
})

describe('adoptConfig', () => {
  const a = cfg({ type: 'gitlab', project: 'g/p' })
  const b = cfg({ type: 'jenkins', url: 'https://j', job: 'x' })
  it('a clean draft follows the saved copy', () => {
    expect(adoptConfig(a, a, b, false)).toEqual(b)
  })
  it('a dirty draft is not overwritten by a moved saved copy', () => {
    expect(adoptConfig(cfg({ type: 'azure' }), a, b, false)).toBeNull()
  })
  it('another scope or repository replaces the draft', () => {
    expect(adoptConfig(cfg({ type: 'azure' }), a, b, true)).toEqual(b)
  })
  it('nothing saved gives the empty configuration', () => {
    expect(adoptConfig(a, a, null, false)).toEqual(cfg())
  })
  it('the first saved copy is adopted', () => {
    expect(adoptConfig(cfg(), null, a, false)).toEqual(a)
  })
})

describe('shouldQuery', () => {
  const on = { enabled: true, type: 'github-actions', label: 'GitHub Actions (o/r)', error: '' }
  it('needs a repository, the global switch and a resolved server', () => {
    expect(shouldQuery('/r', true, on)).toBe(true)
    expect(shouldQuery('', true, on)).toBe(false)
    expect(shouldQuery('/r', false, on)).toBe(false)
    expect(shouldQuery('/r', true, null)).toBe(false)
    expect(shouldQuery('/r', true, { ...on, enabled: false })).toBe(false)
  })
})

describe('statusTitle', () => {
  it('names the state and adds the summary', () => {
    expect(statusTitle(st('failure'))).toBe('Failed')
    expect(statusTitle({ ...st('running'), summary: '2 of 3 jobs' })).toBe('Running: 2 of 3 jobs')
    expect(statusTitle(undefined)).toBe('')
  })
})

describe('pollWait', () => {
  it('waits the rest of the minute since the last request; a long wait polls at once', () => {
    expect(pollWait(page(true), true, 100000, 130000)).toBe(30000)
    expect(pollWait(page(true), true, 100000, 100000)).toBe(60000)
    expect(pollWait(page(true), true, 100000, 400000)).toBe(0)
  })
  it('no poll when not running, hidden or without a page', () => {
    expect(pollWait(page(false), true, 0, 1)).toBeNull()
    expect(pollWait(page(true), false, 0, 1)).toBeNull()
    expect(pollWait(null, true, 0, 1)).toBeNull()
  })
})
