import { describe, expect, it } from 'vitest'
import { findRow, relativesOf } from '../src/features/history/quickSearch'
import type { GraphRow } from '../src/api/types'

const row = (hash: string, subject: string, author: string, parents: string[], refs: string[] = []): GraphRow => ({
  commit: {
    hash, shortHash: hash.slice(0, 7), parents, authorName: author, authorEmail: '', authorDate: 0,
    committer: '', commitDate: 0, subject, body: '',
    refs: refs.map(name => ({ name, fullName: name, kind: 'branch' as const })),
  },
  lane: 0, color: 0, edges: [], lanes: 1,
})
const A = row('aaa111' + '0'.repeat(34), 'Fix login', 'Alice', ['bbb222' + '0'.repeat(34)], ['main'])
const B = row('bbb222' + '0'.repeat(34), 'Add tests', 'Bob', ['ccc333' + '0'.repeat(34)])
const C = row('ccc333' + '0'.repeat(34), 'fix typo', 'Carol', [])
const D = row('ddd444' + '0'.repeat(34), 'Other', 'Dan', [])
const rows = [A, B, C, D]

describe('findRow', () => {
  it('finds from the start', () => expect(findRow(rows, 'fix', 0, 1, true)).toBe(0))
  it('skips current when not inclusive', () => expect(findRow(rows, 'fix', 0, 1, false)).toBe(2))
  it('wraps down', () => expect(findRow(rows, 'fix', 2, 1, false)).toBe(0))
  it('searches up with wrap', () => expect(findRow(rows, 'fix', 0, -1, false)).toBe(2))
  it('matches author', () => expect(findRow(rows, 'bob', 0, 1, true)).toBe(1))
  it('matches hash prefix', () => expect(findRow(rows, 'ccc3', 0, 1, true)).toBe(2))
  it('does not match mid-hash', () => expect(findRow(rows, 'c333', 0, 1, true)).toBe(-1))
  it('matches ref names case-insensitively', () => expect(findRow(rows, 'MAIN', 3, 1, true)).toBe(0))
  it('empty query finds nothing', () => expect(findRow(rows, '', 0, 1, true)).toBe(-1))
})

describe('relativesOf', () => {
  it('collects ancestors and descendants', () =>
    expect(relativesOf(rows, B.commit.hash)).toEqual(new Set([A.commit.hash, B.commit.hash, C.commit.hash])))
  it('unrelated commit is alone', () => expect(relativesOf(rows, D.commit.hash)).toEqual(new Set([D.commit.hash])))
  it('finds a grandchild listed before its child', () => {
    // descendants of C: B (child), A (grandchild); rows ordered A, C, B.
    const rel = relativesOf([A, C, B, D], C.commit.hash)
    expect(rel.has(A.commit.hash)).toBe(true)
    expect(rel.has(B.commit.hash)).toBe(true)
    expect(rel.has(D.commit.hash)).toBe(false)
  })
  it('does not depend on row order', () => {
    // child A listed after its parent B (skewed dates).
    expect(relativesOf([B, A, C, D], B.commit.hash)).toEqual(new Set([A.commit.hash, B.commit.hash, C.commit.hash]))
  })
  it('handles merge commits', () => {
    const p1 = row('p1' + '0'.repeat(38), 'p1', 'x', [])
    const p2 = row('p2' + '0'.repeat(38), 'p2', 'x', [])
    const m = row('m0' + '0'.repeat(38), 'merge', 'x', [p1.commit.hash, p2.commit.hash])
    expect(relativesOf([m, p1, p2], p1.commit.hash)).toEqual(new Set([m.commit.hash, p1.commit.hash]))
    expect(relativesOf([m, p1, p2], m.commit.hash)).toEqual(new Set([m.commit.hash, p1.commit.hash, p2.commit.hash]))
  })
})
