import { describe, expect, it } from 'vitest'
import {
  EMPTY_ADVANCED, EMPTY_QUICK, buildLogOptions, isAdvancedActive, splitArgs,
  type AdvancedFilter, type QuickFilter, type ViewPrefs,
} from '../src/features/history/logFilter'

const view0: ViewPrefs = {
  showRemotes: true, showTags: true, showStashes: true, showReflog: false, showNotes: false,
  firstParent: false, simplifyByDecoration: false, order: '',
}
const build = (quick: Partial<QuickFilter> = {}, adv: Partial<AdvancedFilter> = {}, view: Partial<ViewPrefs> = {}) =>
  buildLogOptions({
    skip: 0, limit: 500, allRefs: true, path: '',
    quick: { ...EMPTY_QUICK, ...quick }, adv: { ...EMPTY_ADVANCED, ...adv }, view: { ...view0, ...view },
  })

describe('splitArgs', () => {
  it('groups quotes and strips them', () => {
    expect(splitArgs('--a="b c" --d=e\'f g\' x')).toEqual(['--a=b c', '--d=ef g', 'x'])
  })
  it('returns [] for whitespace', () => expect(splitArgs('  ')).toEqual([]))
  it('throws on an unterminated quote', () => expect(() => splitArgs('--a="b')).toThrow(/Unterminated quote/))
})

describe('buildLogOptions', () => {
  it('message quick filter', () => {
    const o = build({ text: 'fix' })
    expect(o.message).toBe('fix'); expect(o.regex).toBe(false); expect(o.author).toBe(''); expect(o.rawArgs).toEqual([])
    expect(o.search).toBe('')
  })
  it('quick author overrides advanced author', () => {
    expect(build({ text: 'bob', field: 'author' }, { author: 'x' }).author).toBe('bob')
  })
  it('rejects mixed regex settings between quick and advanced text filters', () => {
    expect(() => build({ text: 'fix', regex: true }, { author: 'bob' })).toThrow(/same regular-expression/)
    expect(() => build({ text: 'fix', regex: false }, { message: 'x', regex: true })).toThrow(/same regular-expression/)
    expect(build({ text: 'fix', regex: true }, { author: 'bob', regex: true }).regex).toBe(true)
    expect(build({ text: 'fix', regex: true }).regex).toBe(true)
    expect(build({ text: 'foo', field: 'pickaxe', regex: true }, { author: 'bob' }).pickaxe).toBe('foo')
    expect(build({ text: '--since=1.week', regex: true }, { author: 'bob' }).rawArgs).toEqual(['--since=1.week'])
  })
  it('-- prefix becomes rawArgs', () => {
    const o = build({ text: '--since=1.week --author="Jane Roe"' })
    expect(o.rawArgs).toEqual(['--since=1.week', '--author=Jane Roe']); expect(o.message).toBe('')
  })
  it('legacy author: syntax maps to author', () => {
    const o = build({ text: 'author: bob ' })
    expect(o.author).toBe('bob'); expect(o.message).toBe('')
  })
  it('pickaxe quick filter', () => {
    const o = build({ text: 'foo', field: 'pickaxe', regex: true })
    expect(o.pickaxe).toBe('foo'); expect(o.pickaxeRegex).toBe(true); expect(o.regex).toBe(false)
  })
  it('advanced merges, limit and revision', () => {
    const o = build({}, { merges: 'only', maxCount: 50, revision: 'main..feat' })
    expect(o.mergesOnly).toBe(true); expect(o.noMerges).toBe(false)
    expect(o.maxCount).toBe(50); expect(o.revision).toBe('main..feat')
  })
  it('view prefs map to hide flags', () => {
    const o = build({}, {}, { showRemotes: false, showStashes: false, order: 'topo', showReflog: true })
    expect(o.hideRemotes).toBe(true); expect(o.hideStashes).toBe(true); expect(o.hideTags).toBe(false)
    expect(o.order).toBe('topo'); expect(o.reflog).toBe(true)
  })
})

describe('isAdvancedActive', () => {
  it('detects activity', () => {
    expect(isAdvancedActive(EMPTY_ADVANCED)).toBe(false)
    expect(isAdvancedActive({ ...EMPTY_ADVANCED, since: '2020-01-01' })).toBe(true)
  })
})
