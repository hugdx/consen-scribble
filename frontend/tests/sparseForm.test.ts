import { describe, expect, it } from 'vitest'
import { conePatternWarning, parseSparseLines } from '../src/features/sparse/sparseForm'

describe('parseSparseLines', () => {
  it('trims, drops blanks and comments, converts backslashes in cone mode and dedupes', () => {
    expect(parseSparseLines(' d1 \n\n# c\nsrc\\app\nd1\n', true)).toEqual(['d1', 'src/app'])
  })
  it('keeps backslash escapes in pattern mode', () => {
    expect(parseSparseLines('\\!x\n', false)).toEqual(['\\!x'])
  })
  it('handles CRLF', () => {
    expect(parseSparseLines('a\r\nb\r\n', false)).toEqual(['a', 'b'])
  })
})

describe('conePatternWarning', () => {
  it('warns about wildcards and negation', () => {
    expect(conePatternWarning('*.txt')).not.toBe('')
    expect(conePatternWarning('!x')).not.toBe('')
  })
  it('accepts folder paths', () => { expect(conePatternWarning('docs/api')).toBe('') })
})
