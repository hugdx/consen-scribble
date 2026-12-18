import { describe, expect, it } from 'vitest'
import { loadText, mergeTemplate, repoFileTitle } from '../src/features/repofiles/repoFileText'

describe('repoFileTitle', () => {
  it('names all five kinds', () => {
    expect(repoFileTitle('gitignore')).toBe('.gitignore')
    expect(repoFileTitle('exclude')).toBe('.git/info/exclude')
    expect(repoFileTitle('gitattributes')).toBe('.gitattributes')
    expect(repoFileTitle('mailmap')).toBe('.mailmap')
    expect(repoFileTitle('config')).toBe('.git/config')
  })
})

describe('mergeTemplate', () => {
  it('drops lines already present and appends the rest under a header', () => {
    expect(mergeTemplate('node_modules/\n', 'Node', '# Node\nnode_modules/\ndist/\n'))
      .toBe('node_modules/\n\n# --- Node ---\n# Node\ndist/\n')
  })
  it('needs no separator for an empty file', () => {
    expect(mergeTemplate('', 'Go', '# Go\n*.test\n')).toBe('# --- Go ---\n# Go\n*.test\n')
  })
  it('leaves the file alone when nothing is new', () => {
    expect(mergeTemplate('a', 'X', 'a\n')).toBe('a')
  })
  it('adds a missing final newline before the header', () => {
    expect(mergeTemplate('a', 'X', 'b\n')).toBe('a\n\n# --- X ---\nb\n')
  })
  it('compares trimmed and skips blank lines', () => {
    expect(mergeTemplate('  a  \n', 'X', '\na\n\nb\n')).toBe('  a  \n\n# --- X ---\nb\n')
  })
  it('does not add the same template twice (only comments left)', () => {
    const once = mergeTemplate('', 'Go', '# Go\n*.test\n')
    expect(mergeTemplate(once, 'Go', '# Go\n*.test\n')).toBe(once)
  })
})

describe('loadText', () => {
  it('shows CRLF content with LF so the textarea text equals the DOM value', () => {
    expect(loadText('a\r\nb\r\n')).toBe('a\nb\n')
    expect(loadText('a\nb')).toBe('a\nb')
  })
  it('a template added to a CRLF file leaves no carriage return', () => {
    expect(mergeTemplate(loadText('a\r\n'), 'X', 'b\n')).not.toContain('\r')
  })
})
