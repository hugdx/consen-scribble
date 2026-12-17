import { describe, expect, it } from 'vitest'
import type { DiffHunk, DiffLine, FileDiff } from '../src/api/types'
import { buildLinePatch } from '../src/features/worktree/hunkPatch'

const HEADER = 'diff --git a/ố -x.txt b/ố -x.txt\nindex 8a1218a..5ee632d 100644\n--- a/ố -x.txt\t\n+++ b/ố -x.txt\t\n'

function mk(header: string, hunks: { head: string; oldStart: number; newStart: number; body: string[] }[], eol = ''): FileDiff {
  const parsed: DiffHunk[] = hunks.map(h => ({
    header: h.head, oldStart: h.oldStart, oldLines: 0, newStart: h.newStart, newLines: 0,
    lines: h.body.map((b): DiffLine => ({
      kind: b[0] === '+' ? 'add' : b[0] === '-' ? 'delete' : b[0] === '\\' ? 'noeol' : 'context',
      oldLine: 0, newLine: 0, text: b.slice(1),
    })),
  }))
  const raw = header + hunks.map(h => [h.head, ...h.body].map(l => l + eol).join('\n')).join('\n') + '\n'
  return { path: 'f', oldPath: 'f', state: 'modified', binary: false, hunks: parsed, raw }
}

const BODY = [' 1', '-2', '+TWO', ' 3', '-4', ' 5', '+six']
const fixture = (eol = '') => mk(HEADER, [{ head: '@@ -1,5 +1,5 @@', oldStart: 1, newStart: 1, body: BODY }], eol)
const sel = (...k: string[]) => new Set(k)

describe('buildLinePatch', () => {
  it('F1: forward, stage a deletion', () => {
    expect(buildLinePatch(fixture(), sel('0:4'), false)).toBe(HEADER + '@@ -1,5 +1,4 @@\n 1\n 2\n 3\n-4\n 5\n')
  })
  it('F2: forward, stage an addition', () => {
    expect(buildLinePatch(fixture(), sel('0:2'), false)).toBe(HEADER + '@@ -1,5 +1,6 @@\n 1\n 2\n+TWO\n 3\n 4\n 5\n')
  })
  it('R1: reverse, unstage one line', () => {
    expect(buildLinePatch(fixture(), sel('0:6'), true)).toBe(HEADER + '@@ -1,4 +1,5 @@\n 1\n TWO\n 3\n 5\n+six\n')
  })
  it('N1: forward on a new file keeps the header', () => {
    const h = 'diff --git a/new.txt b/new.txt\nnew file mode 100644\nindex 0000000..1111111\n--- /dev/null\n+++ b/new.txt\n'
    const d = mk(h, [{ head: '@@ -0,0 +1,3 @@', oldStart: 0, newStart: 1, body: ['+x', '+y', '+z'] }])
    expect(buildLinePatch(d, sel('0:1'), false)).toBe(h + '@@ -0,0 +1,1 @@\n+y\n')
  })
  it('N2: reverse on a staged new file drops the new-file header', () => {
    const h = 'diff --git a/new2.txt b/new2.txt\nnew file mode 100644\nindex 0000000..1111111\n--- /dev/null\n+++ b/new2.txt\n'
    const d = mk(h, [{ head: '@@ -0,0 +1,2 @@', oldStart: 0, newStart: 1, body: ['+p', '+q'] }])
    expect(buildLinePatch(d, sel('0:1'), true)).toBe(
      'diff --git a/new2.txt b/new2.txt\n--- a/new2.txt\n+++ b/new2.txt\n@@ -1,1 +1,2 @@\n p\n+q\n')
  })
  it('returns null when nothing is selected', () => {
    expect(buildLinePatch(fixture(), new Set(), false)).toBeNull()
    expect(buildLinePatch(fixture(), sel('0:0'), false)).toBeNull()
  })
  it('keeps CR of CRLF lines', () => {
    const out = buildLinePatch(fixture('\r'), sel('0:4'), false)!
    expect(out).toContain(' 2\r\n')
    expect(out).toContain('-4\r\n')
  })
  it('shifts the new start of later hunks', () => {
    const d = mk(HEADER, [
      { head: '@@ -1,3 +1,4 @@', oldStart: 1, newStart: 1, body: [' a', '+X', ' b', ' c'] },
      { head: '@@ -10,3 +11,3 @@', oldStart: 10, newStart: 11, body: [' j', '-k', '+K', ' l'] },
    ])
    const out = buildLinePatch(d, sel('0:1', '1:1'), false)!
    expect(out).toContain('@@ -1,3 +1,4 @@\n')
    expect(out).toContain('@@ -10,3 +11,2 @@\n')
  })
  const NOEOL = '\\ No newline at end of file'
  const noeol = () => mk(HEADER, [{ head: '@@ -1,2 +1,2 @@', oldStart: 1, newStart: 1, body: [' 1', '-2', NOEOL, '+3', NOEOL] }])
  it('drops the noeol marker with its line', () => {
    expect(buildLinePatch(noeol(), sel('0:1'), false)!.endsWith('\n 1\n-2\n' + NOEOL + '\n')).toBe(true)
  })
  it('throws on an unsupported noeol split', () => {
    expect(() => buildLinePatch(noeol(), sel('0:3'), false)).toThrow(/whole hunk/)
  })
  it('throws on a reverse noeol split (kept - marker followed by context)', () => {
    expect(() => buildLinePatch(noeol(), sel('0:1'), true)).toThrow(/whole hunk/)
  })
  it('keeps a - line marker followed by a + line', () => {
    expect(buildLinePatch(noeol(), sel('0:1', '0:3'), false)!.endsWith(
      '@@ -1,2 +1,2 @@\n 1\n-2\n' + NOEOL + '\n+3\n' + NOEOL + '\n')).toBe(true)
  })
  it('throws when a - marker is followed by several + lines', () => {
    const d = mk(HEADER, [{ head: '@@ -1,2 +1,3 @@', oldStart: 1, newStart: 1, body: [' 1', '-2', NOEOL, '+3', '+4', NOEOL] }])
    expect(() => buildLinePatch(d, sel('0:1', '0:3'), true)).toThrow(/whole hunk/)
  })
})
