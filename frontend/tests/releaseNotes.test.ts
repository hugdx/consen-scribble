import { describe, expect, it } from 'vitest'
import type { ReleaseLine } from '../src/api/types'
import { formatReleaseNotes } from '../src/features/stats/releaseNotes'

const line: ReleaseLine = { hash: 'abc1234deadbeef', shortHash: 'abc1234', author: 'Ann', date: 0, subject: 'Fix <b> & *x*', body: 'More' }
const all = { hash: true, author: true, body: true }

describe('formatReleaseNotes', () => {
  it('text', () => {
    expect(formatReleaseNotes([line], 'text', all)).toBe('- Fix <b> & *x* (abc1234, Ann)\n  More\n')
  })
  it('markdown escapes \\ * _ [ ] < >', () => {
    expect(formatReleaseNotes([line], 'markdown', all)).toBe('- Fix &lt;b&gt; & \\*x\\* (`abc1234`, Ann)\n\n  More\n')
    expect(formatReleaseNotes([{ ...line, subject: 'a_b [c] \\d', body: '' }], 'markdown', all)).toBe('- a\\_b \\[c\\] \\\\d (`abc1234`, Ann)\n')
  })
  it('html escapes & < > " \' and turns body newlines into <br>', () => {
    expect(formatReleaseNotes([line], 'html', all)).toBe('<ul>\n<li>Fix &lt;b&gt; &amp; *x* <code>abc1234</code> Ann<br>More</li>\n</ul>\n')
    expect(formatReleaseNotes([{ ...line, subject: '"q" \'s\'', author: '', body: 'a\nb' }], 'html', { hash: false, author: true, body: true }))
      .toBe('<ul>\n<li>&quot;q&quot; &#39;s&#39;<br>a<br>b</li>\n</ul>\n')
  })
  it('omits an option that is off together with its separator', () => {
    expect(formatReleaseNotes([line], 'text', { hash: true, author: false, body: false })).toBe('- Fix <b> & *x* (abc1234)\n')
    expect(formatReleaseNotes([line], 'text', { hash: false, author: false, body: false })).toBe('- Fix <b> & *x*\n')
  })
  it('indents every line of a multi-line body in text', () => {
    expect(formatReleaseNotes([{ ...line, body: 'a\n\nb' }], 'text', { hash: false, author: false, body: true })).toBe('- Fix <b> & *x*\n  a\n\n  b\n')
  })
  it('an empty list', () => {
    expect(formatReleaseNotes([], 'text', all)).toBe('')
    expect(formatReleaseNotes([], 'markdown', all)).toBe('')
    expect(formatReleaseNotes([], 'html', all)).toBe('<ul>\n</ul>\n')
  })
})
