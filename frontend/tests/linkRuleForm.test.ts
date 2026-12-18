import { describe, expect, it } from 'vitest'
import type { LinkRule } from '../src/api/types'
import { LINK_PRESETS, adoptSaved, hasLinks, isActivateKey, moveRule, previewKey, removeRule, uniqueRuleName, upsertRule } from '../src/features/hosting/linkRuleForm'

const r = (name: string): LinkRule => ({ name, pattern: 'x', url: 'https://e.com/{0}', enabled: true })

describe('LINK_PRESETS', () => {
  it('has the three presets of Ruling 11, enabled, with a web address or https url', () => {
    expect(LINK_PRESETS).toHaveLength(3)
    expect(LINK_PRESETS.map(p => p.rule.name)).toEqual(['GitHub / Gitea issue', 'GitLab issue', 'Jira key'])
    for (const p of LINK_PRESETS) {
      expect(p.rule.enabled).toBe(true)
      expect(p.rule.url.startsWith('{RepoWebUrl}') || p.rule.url.startsWith('https://')).toBe(true)
    }
    expect(LINK_PRESETS[0].rule.pattern).toBe('#(\\d+)')
    expect(LINK_PRESETS[0].rule.url).toBe('{RepoWebUrl}/issues/{1}')
    expect(LINK_PRESETS[1].rule.url).toBe('{RepoWebUrl}/-/issues/{1}')
    expect(LINK_PRESETS[2].rule.pattern).toBe('\\b([A-Z][A-Z0-9]+-\\d+)\\b')
  })
})

describe('moveRule', () => {
  const l = [r('a'), r('b'), r('c')]
  it('swaps neighbours without mutating', () => {
    expect(moveRule(l, 1, -1).map(x => x.name)).toEqual(['b', 'a', 'c'])
    expect(moveRule(l, 1, 1).map(x => x.name)).toEqual(['a', 'c', 'b'])
    expect(l.map(x => x.name)).toEqual(['a', 'b', 'c'])
  })
  it('ignores out-of-range moves', () => {
    expect(moveRule(l, 0, -1).map(x => x.name)).toEqual(['a', 'b', 'c'])
    expect(moveRule(l, 2, 1).map(x => x.name)).toEqual(['a', 'b', 'c'])
    expect(moveRule(l, 5, -1).map(x => x.name)).toEqual(['a', 'b', 'c'])
    expect(moveRule(l, -1, 1).map(x => x.name)).toEqual(['a', 'b', 'c'])
  })
})

describe('upsertRule', () => {
  it('appends for null', () => {
    const l = [r('a')]
    expect(upsertRule(l, null, r('b')).map(x => x.name)).toEqual(['a', 'b'])
    expect(l).toHaveLength(1)
  })
  it('replaces without mutating', () => {
    const l = [r('a'), r('b')]
    const out = upsertRule(l, 0, r('z'))
    expect(out.map(x => x.name)).toEqual(['z', 'b'])
    expect(l.map(x => x.name)).toEqual(['a', 'b'])
  })
  it('appends when the index is out of range', () => {
    expect(upsertRule([r('a')], 4, r('b')).map(x => x.name)).toEqual(['a', 'b'])
  })
})

describe('removeRule', () => {
  it('drops one rule without mutating', () => {
    const l = [r('a'), r('b'), r('c')]
    expect(removeRule(l, 1).map(x => x.name)).toEqual(['a', 'c'])
    expect(l).toHaveLength(3)
    expect(removeRule(l, 9).map(x => x.name)).toEqual(['a', 'b', 'c'])
  })
})

describe('previewKey', () => {
  it('changes with rules and sample, not with identity', () => {
    const a = previewKey([r('a')], 'hi')
    expect(previewKey([r('a')], 'hi')).toBe(a)
    expect(previewKey([r('b')], 'hi')).not.toBe(a)
    expect(previewKey([r('a')], 'ho')).not.toBe(a)
    expect(previewKey([{ ...r('a'), enabled: false }], 'hi')).not.toBe(a)
  })
})

describe('isActivateKey / hasLinks', () => {
  it('opens on Enter and Space only', () => {
    expect(isActivateKey('Enter')).toBe(true)
    expect(isActivateKey(' ')).toBe(true)
    expect(isActivateKey('a')).toBe(false)
    expect(isActivateKey('Tab')).toBe(false)
  })
  it('detects a link segment', () => {
    expect(hasLinks([{ text: 'a', url: '' }])).toBe(false)
    expect(hasLinks([{ text: 'a', url: '' }, { text: '#1', url: 'https://x/1' }])).toBe(true)
    expect(hasLinks([])).toBe(false)
  })
})

describe('uniqueRuleName', () => {
  it('keeps a free name and numbers a taken one, ignoring case', () => {
    expect(uniqueRuleName([r('a')], 'b')).toBe('b')
    expect(uniqueRuleName([r('Jira key')], 'jira key')).toBe('jira key (2)')
    expect(uniqueRuleName([r('x'), r('x (2)')], 'x')).toBe('x (3)')
  })
})

describe('adoptSaved', () => {
  const saved = [r('a')]
  const sj = JSON.stringify(saved)
  const nj = JSON.stringify([r('a'), r('n')])
  it('adopts a new saved copy when the draft is clean', () => {
    expect(adoptSaved(saved, sj, nj, false)).toEqual([r('a'), r('n')])
  })
  it('keeps a dirty draft when only the saved copy moved', () => {
    expect(adoptSaved([r('a'), r('edited')], sj, nj, false)).toBeNull()
  })
  it('adopts after the scope changed, even when dirty', () => {
    expect(adoptSaved([r('x')], sj, nj, true)).toEqual([r('a'), r('n')])
  })
  it('adopts the first load (nothing saved before)', () => {
    expect(adoptSaved([], null, nj, false)).toEqual([r('a'), r('n')])
  })
  it('empties the draft when nothing is saved (damaged file)', () => {
    expect(adoptSaved([r('a')], sj, null, false)).toEqual([])
  })
})
