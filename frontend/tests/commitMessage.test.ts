import { describe, expect, it } from 'vitest'
import { messageProblems, stripTemplateComments, wrapBody } from '../src/features/worktree/commitMessage'

describe('messageProblems', () => {
  it('handles an empty message', () => {
    expect(messageProblems('', 72)).toEqual({ subjectLength: 0, secondLineNotEmpty: false, longLines: [] })
  })
  it('flags a non-empty second line', () => {
    expect(messageProblems('abc\ndef', 72).secondLineNotEmpty).toBe(true)
    expect(messageProblems('abc\n\ndef', 72).secondLineNotEmpty).toBe(false)
  })
  it('lists long lines, skipping comments', () => {
    expect(messageProblems('abc\n\n' + 'x'.repeat(73) + '\n# ' + 'y'.repeat(80), 72).longLines).toEqual([3])
  })
})

describe('wrapBody', () => {
  it('wraps only lines 3+ at spaces', () => {
    const subj = 'Subj ' + 'w '.repeat(10)
    expect(wrapBody(subj + '\n\naaa bbb ccc', 7)).toBe(subj + '\n\naaa bbb\nccc')
  })
  it('leaves indented lines and long words alone', () => {
    const a = 'S\n\n    indented line that is long'
    expect(wrapBody(a, 10)).toBe(a)
    const b = 'S\n\n' + 'z'.repeat(12)
    expect(wrapBody(b, 10)).toBe(b)
  })
})

describe('wrapBody exemptions', () => {
  it('keeps trailers, comments and handles runs of spaces', () => {
    const t = 'Reviewed-on: https://example.com/' + 'a'.repeat(60)
    expect(wrapBody('S\n\n' + t, 50)).toBe('S\n\n' + t)
    const c = 'Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>'
    expect(wrapBody('S\n\n' + c, 50)).toBe('S\n\n' + c)
    const h = '# ' + 'comment '.repeat(10)
    expect(wrapBody('S\n\n' + h, 20)).toBe('S\n\n' + h)
    expect(wrapBody('S\n\naaa    bbb    ccc', 7)).toBe('S\n\naaa bbb\nccc')
  })
})

describe('stripTemplateComments', () => {
  it('drops comment lines and trailing blanks', () => {
    expect(stripTemplateComments('Subject\n\n# why\nBody\n# end\n\n')).toBe('Subject\n\nBody')
  })
})
