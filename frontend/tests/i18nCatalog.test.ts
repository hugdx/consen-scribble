import { describe, expect, it } from 'vitest'
import { flattenKeys, placeholders, pluralBase } from '../src/i18n/catalog'
import en from '../src/i18n/en.json'
import vi from '../src/i18n/vi.json'

function leaf(obj: unknown, path: string): unknown {
  return path.split('.').reduce<unknown>((o, k) => (o as Record<string, unknown> | undefined)?.[k], obj)
}

const enKeys = flattenKeys(en)
const viKeys = flattenKeys(vi)
const bases = (keys: string[]) => [...new Set(keys.map(pluralBase))].sort()

describe('catalogue helpers', () => {
  it('flattens nested objects to leaf paths', () => {
    expect(flattenKeys({ a: { b: 'x', c: { d: 'y' } }, e: 'z' }).sort()).toEqual(['a.b', 'a.c.d', 'e'])
    expect(flattenKeys({ a: 'x' }, 'p')).toEqual(['p.a'])
    expect(flattenKeys('x')).toEqual([])
  })
  it('maps plural keys to their base', () => {
    expect(pluralBase('a.b_other')).toBe('a.b')
    expect(pluralBase('a.b_one')).toBe('a.b')
    expect(pluralBase('a.b_other_thing')).toBe('a.b_other_thing')
    expect(pluralBase('a.b')).toBe('a.b')
  })
  it('lists placeholders and tags, sorted and unique', () => {
    expect(placeholders('Open {{name}} in <0>{{tool}}</0>')).toEqual(['<0>', 'name', 'tool'])
    expect(placeholders('{{n}} and {{ n }} and {{count, number}}')).toEqual(['count', 'n'])
    expect(placeholders('Hello <1/> <1>x</1>')).toEqual(['<1>'])
    expect(placeholders('plain')).toEqual([])
  })
})

describe('catalogues', () => {
  it('has keys', () => {
    expect(enKeys.length).toBeGreaterThan(0)
  })
  it('vi has the keys of en, after mapping plurals to their base', () => {
    expect(bases(viKeys)).toEqual(bases(enKeys))
  })
  it('vi has _other for every plural base of en', () => {
    const viSet = new Set(viKeys)
    const missing = enKeys.filter(k => k !== pluralBase(k)).map(pluralBase)
      .filter(b => !viSet.has(b + '_other'))
    expect(missing).toEqual([])
  })
  it('every leaf is a non-empty string', () => {
    const bad = [...enKeys.map(k => ['en', k, leaf(en, k)]), ...viKeys.map(k => ['vi', k, leaf(vi, k)])]
      .filter(([, , v]) => typeof v !== 'string' || v.trim() === '').map(([l, k]) => `${l}:${k}`)
    expect(bad).toEqual([])
  })
  it('placeholders match for every key in both files', () => {
    const viSet = new Set(viKeys)
    const bad: string[] = []
    for (const k of enKeys) {
      if (!viSet.has(k)) continue
      let a = placeholders(String(leaf(en, k)))
      let b = placeholders(String(leaf(vi, k)))
      if (k.endsWith('_one')) { a = a.filter(x => x !== 'count'); b = b.filter(x => x !== 'count') }
      if (a.join('|') !== b.join('|')) bad.push(`${k}: en [${a}] vi [${b}]`)
    }
    expect(bad).toEqual([])
  })
})
