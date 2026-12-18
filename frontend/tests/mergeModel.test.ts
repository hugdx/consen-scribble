import { describe, expect, it } from 'vitest'
import type { MergeChunk } from '../src/api/types'
import {
  choose, chooseAllUnresolved, chunkResult, collapseText, conflictIndexes, detectEol, editChunk, initMerge,
  isDirty, joinBoth, nextConflict, resetChunk, resultText, unresolvedCount,
} from '../src/features/mergeeditor/mergeModel'

const T = (text: string): MergeChunk => ({ conflict: false, text, local: '', base: '', remote: '' })
const C = (local: string, base: string, remote: string): MergeChunk => ({ conflict: true, text: '', local, base, remote })

const basic = () => initMerge([T('a\n'), C('L\n', 'B\n', 'R\n'), T('z\n')])

describe('initial state', () => {
  it('counts unresolved conflicts and renders diff3 markers', () => {
    const s = basic()
    expect(unresolvedCount(s)).toBe(1)
    expect(conflictIndexes(s)).toEqual([1])
    expect(resultText(s)).toBe('a\n<<<<<<< local\nL\n||||||| base\nB\n=======\nR\n>>>>>>> remote\nz\n')
  })
  it('uses the detected EOL for markers and adds it after a side without a final newline', () => {
    const s = initMerge([T('a\r\n'), C('L', 'B\r\n', 'R\r\n'), T('z\r\n')])
    expect(resultText(s)).toBe('a\r\n<<<<<<< local\r\nL\r\n||||||| base\r\nB\r\n=======\r\nR\r\n>>>>>>> remote\r\nz\r\n')
  })
  it('a mode-only conflict (no conflict chunks) is all resolved at once', () => {
    const s = initMerge([T('same\n')])
    expect(unresolvedCount(s)).toBe(0)
    expect(conflictIndexes(s)).toEqual([])
    expect(resultText(s)).toBe('same\n')
    expect(nextConflict(s, 0, 1, false)).toBeNull()
    expect(isDirty(s)).toBe(false)
    expect(resultText(initMerge([]))).toBe('')
  })
})

describe('choices', () => {
  it.each([
    ['local', 'a\nL\nz\n'], ['remote', 'a\nR\nz\n'], ['base', 'a\nB\nz\n'],
    ['localRemote', 'a\nL\nR\nz\n'], ['remoteLocal', 'a\nR\nL\nz\n'],
  ] as const)('%s', (choice, want) => {
    const s = choose(basic(), 1, choice)
    expect(resultText(s)).toBe(want)
    expect(unresolvedCount(s)).toBe(0)
  })
  it('both-order join adds the EOL when the first side lacks a newline (CRLF, end of file)', () => {
    const s = choose(initMerge([T('a\r\n'), C('L', 'B', 'R')]), 1, 'localRemote')
    expect(resultText(s)).toBe('a\r\nL\r\nR')
  })
  it('a final conflict without a newline gets none added', () => {
    const s = choose(initMerge([T('a\n'), C('L', 'b', 'R')]), 1, 'local')
    expect(resultText(s)).toBe('a\nL')
  })
  it('a choice on a text index leaves the state unchanged', () => {
    const s = basic()
    expect(choose(s, 0, 'local')).toBe(s)
    expect(editChunk(s, 0, 'x')).toBe(s)
    expect(resetChunk(s, 0)).toBe(s)
    expect(choose(s, 9, 'local')).toBe(s)
  })
  it('does not mutate the previous state', () => {
    const s = basic()
    choose(s, 1, 'local')
    expect(unresolvedCount(s)).toBe(1)
  })
})

describe('joinBoth', () => {
  it('inserts the EOL only when a is non-empty and lacks a final newline', () => {
    expect(joinBoth('L', 'R', '\n')).toBe('L\nR')
    expect(joinBoth('', 'R', '\n')).toBe('R')
    expect(joinBoth('L\r\n', 'R\r\n', '\r\n')).toBe('L\r\nR\r\n')
    expect(joinBoth('L\n', '', '\n')).toBe('L\n')
    expect(joinBoth('L', '', '\n')).toBe('L')
  })
})

describe('fix round 1 edge cases', () => {
  it('a non-integer index leaves the state unchanged', () => {
    const s = basic()
    expect(choose(s, 1.5, 'local')).toBe(s)
    expect(choose(s, NaN, 'local')).toBe(s)
    expect(editChunk(s, 1.5, 'x')).toBe(s)
    expect(resetChunk(choose(s, 1, 'local'), 0.5).res[1]).toBeDefined()
    const c = choose(s, 1, 'local')
    expect(resetChunk(c, 1.5)).toBe(c)
  })
  it('remoteLocal inserts the EOL when Remote lacks a final newline', () => {
    const s = choose(initMerge([T('a\n'), C('L\n', 'B\n', 'R'), T('z\n')]), 1, 'remoteLocal')
    expect(resultText(s)).toBe('a\nR\nL\nz\n')
  })
  it('markers with an empty side (no base) have no content line for it', () => {
    const s = initMerge([T('a\n'), C('L\n', '', 'R\n')])
    expect(resultText(s)).toBe('a\n<<<<<<< local\nL\n||||||| base\n=======\nR\n>>>>>>> remote\n')
  })
  it('an end-of-file conflict where only one side lacks the final newline', () => {
    const base = [T('a\n'), C('L\n', 'B\n', 'R')]
    expect(resultText(choose(initMerge(base), 1, 'localRemote'))).toBe('a\nL\nR')
    expect(resultText(choose(initMerge(base), 1, 'remoteLocal'))).toBe('a\nR\nL\n')
    const other = [T('a\n'), C('L', 'B\n', 'R\n')]
    expect(resultText(choose(initMerge(other), 1, 'localRemote'))).toBe('a\nL\nR\n')
    expect(resultText(choose(initMerge(other), 1, 'remoteLocal'))).toBe('a\nR\nL')
  })
})

describe('manual edit and reset', () => {
  it('editChunk stores a manual result and resetChunk makes it unresolved again', () => {
    const e = editChunk(basic(), 1, 'X\n')
    expect(resultText(e)).toBe('a\nX\nz\n')
    expect(e.res[1]).toEqual({ choice: 'manual', text: 'X\n' })
    expect(unresolvedCount(e)).toBe(0)
    const r = resetChunk(e, 1)
    expect(unresolvedCount(r)).toBe(1)
    expect(resultText(r)).toBe(resultText(basic()))
  })
  it('an empty manual text resolves the hunk to nothing', () => {
    expect(resultText(editChunk(basic(), 1, ''))).toBe('a\nz\n')
  })
})

describe('chunkResult', () => {
  it('returns null for an unresolved conflict and the text for a text chunk', () => {
    expect(chunkResult(C('L', 'B', 'R'), undefined, '\n')).toBeNull()
    expect(chunkResult(T('t'), undefined, '\n')).toBe('t')
    expect(chunkResult(C('L', 'B', 'R'), { choice: 'base', text: '' }, '\n')).toBe('B')
  })
})

describe('chooseAllUnresolved', () => {
  it('leaves resolved conflicts alone', () => {
    const s0 = initMerge([T('a\n'), C('L1\n', 'B1\n', 'R1\n'), T('m\n'), C('L2\n', 'B2\n', 'R2\n')])
    const s = chooseAllUnresolved(choose(s0, 1, 'local'), 'remote')
    expect(resultText(s)).toBe('a\nL1\nm\nR2\n')
    expect(unresolvedCount(s)).toBe(0)
  })
})

describe('nextConflict', () => {
  const s0 = initMerge([C('a', 'b', 'c'), T('t\n'), C('a', 'b', 'c'), T('t\n'), C('a', 'b', 'c')])
  const s = choose(s0, 0, 'local')
  it('moves forward, wraps, and skips resolved ones', () => {
    expect(nextConflict(s, 0, 1, true)).toBe(2)
    expect(nextConflict(s, 2, 1, true)).toBe(4)
    expect(nextConflict(s, 4, 1, true)).toBe(2)
  })
  it('moves backward over all conflicts', () => {
    expect(nextConflict(s, 2, -1, false)).toBe(0)
    expect(nextConflict(s, 0, -1, false)).toBe(4)
  })
  it('is null when nothing is unresolved', () => {
    expect(nextConflict(chooseAllUnresolved(s, 'local'), 0, 1, true)).toBeNull()
  })
  it('works from a text index and from a position before the start', () => {
    expect(nextConflict(s, 1, 1, true)).toBe(2)
    expect(nextConflict(s, -1, 1, false)).toBe(0)
  })
})

describe('detectEol', () => {
  it('takes the majority of line ends', () => {
    expect(detectEol([T('a\r\nb\r\nc\n')])).toBe('\r\n')
    expect(detectEol([T('a\nb\nc\r\n')])).toBe('\n')
  })
  it('is LF on a tie or with no line ends', () => {
    expect(detectEol([T('a\r\nb\n')])).toBe('\n')
    expect(detectEol([T('abc'), C('x', 'y', 'z')])).toBe('\n')
    expect(detectEol([])).toBe('\n')
  })
  it('counts line ends inside conflict sides', () => {
    expect(detectEol([C('a\r\n', 'b\r\n', 'c\r\n')])).toBe('\r\n')
  })
})

describe('isDirty', () => {
  it('follows choices and resets', () => {
    const s = basic()
    expect(isDirty(s)).toBe(false)
    const c = choose(s, 1, 'local')
    expect(isDirty(c)).toBe(true)
    expect(isDirty(resetChunk(c, 1))).toBe(false)
  })
})

describe('collapseText', () => {
  const t8 = '1\n2\n3\n4\n5\n6\n7\n8\n'
  it('between keeps ctx at both ends', () => {
    expect(collapseText(t8, 3, 'between')).toEqual({ head: ['1', '2', '3'], hidden: 2, tail: ['6', '7', '8'] })
  })
  it('before keeps only the tail, after only the head', () => {
    expect(collapseText(t8, 3, 'before')).toEqual({ head: [], hidden: 5, tail: ['6', '7', '8'] })
    expect(collapseText(t8, 3, 'after')).toEqual({ head: ['1', '2', '3'], hidden: 5, tail: [] })
    expect(collapseText('1\n2\n3\n4\n5\n', 3, 'before')).toEqual({ head: [], hidden: 2, tail: ['3', '4', '5'] })
  })
  it('all behaves like between', () => {
    expect(collapseText(t8, 3, 'all')).toEqual({ head: ['1', '2', '3'], hidden: 2, tail: ['6', '7', '8'] })
  })
  it('does not collapse fewer than 2 hidden lines', () => {
    expect(collapseText('1\n2\n3\n4\n5\n6\n', 3, 'between')).toEqual({ head: ['1', '2', '3', '4', '5', '6'], hidden: 0, tail: [] })
    expect(collapseText('1\n2\n3\n4\n5\n6\n7\n', 3, 'between').hidden).toBe(0)
    expect(collapseText('1\n2\n3\n4\n', 3, 'before').hidden).toBe(0)
  })
  it('handles CRLF, no final newline and empty text', () => {
    expect(collapseText('1\r\n2\r\n3', 3, 'between')).toEqual({ head: ['1', '2', '3'], hidden: 0, tail: [] })
    expect(collapseText('', 3, 'between')).toEqual({ head: [], hidden: 0, tail: [] })
  })
})

describe('round trips are byte exact', () => {
  // [prefix, local, base, remote, suffix]
  const cases: Record<string, [string, string, string, string, string]> = {
    LF: ['a\n', 'L\n', 'B\n', 'R\n', 'z\n'],
    CRLF: ['a\r\n', 'L\r\n', 'B\r\n', 'R\r\n', 'z\r\n'],
    'LF, no final newline': ['a\n', 'L\n', 'B\n', 'R\n', 'z'],
    'CRLF, no final newline': ['a\r\n', 'L\r\n', 'B\r\n', 'R\r\n', 'z'],
    'conflict last, no final newline': ['a\n', 'L', 'B', 'R', ''],
    'conflict last, CRLF, no final newline': ['a\r\n', 'L', 'B', 'R', ''],
  }
  for (const [name, [pre, l, b, r, suf]] of Object.entries(cases)) {
    it(name, () => {
      const chunks = [T(pre), C(l, b, r)]
      if (suf) chunks.push(T(suf))
      const s = initMerge(chunks)
      expect(resultText(choose(s, 1, 'local'))).toBe(pre + l + suf)
      expect(resultText(choose(s, 1, 'base'))).toBe(pre + b + suf)
      expect(resultText(choose(s, 1, 'remote'))).toBe(pre + r + suf)
      expect(resultText(chooseAllUnresolved(s, 'local'))).toBe(pre + l + suf)
      expect(resultText(chooseAllUnresolved(s, 'remote'))).toBe(pre + r + suf)
    })
  }
  it('several conflicts concatenate without normalising', () => {
    const chunks = [C('l1\r\n', 'b1\r\n', 'r1\r\n'), T('m\r\n'), C('l2', 'b2', 'r2')]
    const s = initMerge(chunks)
    expect(resultText(chooseAllUnresolved(s, 'local'))).toBe('l1\r\nm\r\nl2')
    expect(resultText(chooseAllUnresolved(s, 'remote'))).toBe('r1\r\nm\r\nr2')
  })
})
