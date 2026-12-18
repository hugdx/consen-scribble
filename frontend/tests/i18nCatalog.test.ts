import { describe, expect, it } from 'vitest'
import { catalogProblems, flattenKeys, placeholders, pluralBase } from '../src/i18n/catalog'
import en from '../src/i18n/en.json'
import vi from '../src/i18n/vi.json'

const enKeys = flattenKeys(en)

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

describe('catalogProblems', () => {
  it('accepts en _one/_other with vi _other only', () => {
    const en = { x_one: 'one file', x_other: '{{count}} files', y: 'Open {{name}}' }
    const vi = { x_other: '{{count}} tệp', y: 'Mở {{name}}' }
    expect(catalogProblems(en, vi)).toEqual([])
  })
  it('reports a vi plural without _other', () => {
    const en = { x_one: 'one', x_other: '{{count}} files' }
    expect(catalogProblems(en, { x_one: 'một tệp' }).join('\n')).toContain('x_other')
  })
  it('reports missing and extra keys', () => {
    expect(catalogProblems({ a: 'A', b: 'B' }, { a: 'A' }).join('\n')).toContain('b')
    expect(catalogProblems({ a: 'A' }, { a: 'A', c: 'C' }).join('\n')).toContain('c')
  })
  it('reports a placeholder mismatch', () => {
    expect(catalogProblems({ y: 'Open {{name}}' }, { y: 'Mở {{ten}}' })).toHaveLength(1)
    expect(catalogProblems({ x_other: '{{count}} a' }, { x_other: 'a' })).toHaveLength(1)
    expect(catalogProblems({ z: 'a <0>b</0>' }, { z: 'a b' })).toHaveLength(1)
  })
  it('reports empty values', () => {
    expect(catalogProblems({ a: 'A' }, { a: ' ' })).toHaveLength(1)
  })
})

describe('catalogues', () => {
  it('has keys', () => {
    expect(enKeys.length).toBeGreaterThan(0)
  })
  it('vi agrees with en (keys, plurals, values, placeholders)', () => {
    expect(catalogProblems(en, vi)).toEqual([])
  })
})
