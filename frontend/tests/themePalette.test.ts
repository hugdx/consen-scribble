import { describe, expect, it } from 'vitest'
import {
  GRAPH_COLORS, SURFACE, codeRowHeight, contrastRatio, fontFamilyError, monoStack, stripFontQuotes, graphColors, isHexColor, resolveTheme,
  type GraphColorKey, type ResolvedTheme,
} from '../src/state/themePalette'

const THEMES: ResolvedTheme[] = ['dark', 'light']

describe('contrastRatio', () => {
  it('is 21 for black on white and 1 for equal colours', () => {
    expect(Math.abs(contrastRatio('#ffffff', '#000000') - 21)).toBeLessThan(0.01)
    expect(contrastRatio('#292929', '#292929')).toBe(1)
  })
})

describe('default graph colours', () => {
  for (const t of THEMES) {
    it(`every ${t} default clears 3:1 on its surface`, () => {
      for (const k of Object.keys(GRAPH_COLORS[t]) as GraphColorKey[]) {
        expect(contrastRatio(GRAPH_COLORS[t][k], SURFACE[t]), `${t} ${k}`).toBeGreaterThanOrEqual(3)
      }
    })
  }
  it('has the 12 keys in both themes', () => {
    expect(Object.keys(GRAPH_COLORS.dark)).toHaveLength(12)
    expect(Object.keys(GRAPH_COLORS.light)).toEqual(Object.keys(GRAPH_COLORS.dark))
    expect(SURFACE).toEqual({ dark: '#292929', light: '#ffffff' })
  })
})

describe('resolveTheme', () => {
  it('system follows the preference; explicit modes win', () => {
    expect(resolveTheme('system', true)).toBe('dark')
    expect(resolveTheme('system', false)).toBe('light')
    expect(resolveTheme('light', true)).toBe('light')
    expect(resolveTheme('dark', false)).toBe('dark')
  })
})

describe('graphColors', () => {
  it('applies only the overrides of the requested theme', () => {
    const c = graphColors('light', { light: { lane0: '#000000' }, dark: { lane1: '#ffffff' } })
    expect(c.lane0).toBe('#000000')
    expect(c.lane1).toBe(GRAPH_COLORS.light.lane1)
  })
  it('ignores invalid override values', () => {
    expect(graphColors('dark', { dark: { lane0: 'red' } }).lane0).toBe(GRAPH_COLORS.dark.lane0)
  })
})

describe('isHexColor', () => {
  it('accepts #rrggbb only', () => {
    expect(isHexColor('#a1B2c3')).toBe(true)
    expect(isHexColor('red')).toBe(false)
    expect(isHexColor('#abc')).toBe(false)
  })
})

describe('codeRowHeight', () => {
  it('scales the row with the font and never shrinks below the base', () => {
    expect(codeRowHeight(12, 20)).toBe(20)
    expect(codeRowHeight(9, 20)).toBe(20)
    expect(codeRowHeight(24, 20)).toBe(40)
    expect(codeRowHeight(12, 18)).toBe(18)
  })
})

describe('monoStack', () => {
  it('is the default stack for an empty family and follows a custom family with the fallbacks', () => {
    expect(monoStack('')).toBe(monoStack('   '))
    expect(monoStack('')).toContain('monospace')
    const s = monoStack(' Fira Code ')
    expect(s.startsWith('"Fira Code", ')).toBe(true)
    expect(s.endsWith(monoStack(''))).toBe(true)
  })
  it('quotes names that are not generic keywords', () => {
    expect(monoStack('3270').startsWith('"3270", ')).toBe(true)
    expect(monoStack('Fira Code, monospace').startsWith('"Fira Code", monospace, ')).toBe(true)
    expect(monoStack(' JetBrains Mono ,ui-monospace').startsWith('"JetBrains Mono", ui-monospace, ')).toBe(true)
  })
  it('strips quotes of a legacy value', () => {
    expect(stripFontQuotes('"Fira Code", monospace')).toBe('Fira Code, monospace')
    expect(stripFontQuotes("'A B' , C")).toBe('A B, C')
  })
})

describe('fontFamilyError', () => {
  it('accepts plain lists and rejects characters that could break the CSS value', () => {
    expect(fontFamilyError('Fira Code, monospace')).toBe('')
    expect(fontFamilyError('')).toBe('')
    for (const bad of ['a;b', 'a{b', 'a}b', 'a"b', "a'b", 'a\\b', 'a!b', 'x'.repeat(201)]) expect(fontFamilyError(bad), bad).not.toBe('')
  })
})
