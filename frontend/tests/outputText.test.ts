import { describe, expect, it } from 'vitest'
import type { CommandEntry } from '../src/api/types'
import { applyPage, durationText, entryCommand, entryDetails, entryStatus, filterLog, folderName, mergeLog, statusLabel } from '../src/features/output/outputText'

const e = (id: number, o: Partial<CommandEntry> = {}): CommandEntry => ({
  id, seq: id, kind: 'git', dir: '/r', args: ['status'], opId: '', started: 1, duration: 5, exitCode: 0, cancelled: false, output: '', ...o,
})

describe('mergeLog', () => {
  it('replaces an entry with the same id (running → finished)', () => {
    const prev = [e(1, { duration: -1 })]
    const out = mergeLog(prev, { seq: 2, entries: [e(1, { duration: 9 })] })
    expect(out).toHaveLength(1)
    expect(out[0].duration).toBe(9)
  })
  it('appends new entries in id order', () => {
    const out = mergeLog([e(1), e(4)], { seq: 9, entries: [e(3), e(2)] })
    expect(out.map(x => x.id)).toEqual([1, 2, 3, 4])
  })
  it('keeps the last cap entries', () => {
    const out = mergeLog([e(1), e(2)], { seq: 9, entries: [e(3), e(4)] }, 3)
    expect(out.map(x => x.id)).toEqual([2, 3, 4])
  })
  it('does not mutate its input', () => {
    const prev = [e(2)]
    mergeLog(prev, { seq: 1, entries: [e(1)] })
    expect(prev.map(x => x.id)).toEqual([2])
  })
})

describe('entryCommand', () => {
  it('prefixes git', () => expect(entryCommand(e(1, { args: ['log', '-1'] }))).toBe('git log -1'))
  it('uses the display text of a script', () => expect(entryCommand(e(1, { kind: 'script', args: ['make test'] }))).toBe('make test'))
  it('copes with a script without args', () => expect(entryCommand(e(1, { kind: 'script', args: [] }))).toBe(''))
})

describe('entryStatus', () => {
  it('running while the duration is -1', () => expect(entryStatus(e(1, { duration: -1, exitCode: -1 }))).toBe('running'))
  it('cancelled', () => expect(entryStatus(e(1, { cancelled: true, exitCode: -1 }))).toBe('cancelled'))
  it('ok on exit 0, with or without output', () => {
    expect(entryStatus(e(1))).toBe('ok')
    expect(entryStatus(e(1, { output: 'warning' }))).toBe('ok')
  })
  it('failed on a non-zero exit with output', () => expect(entryStatus(e(1, { exitCode: 128, output: 'fatal: x' }))).toBe('failed'))
  it('a non-zero exit without output is neutral, not failed (git grep with no match)', () => {
    expect(entryStatus(e(1, { exitCode: 1 }))).toBe('exited')
    expect(entryStatus(e(1, { exitCode: 1, output: ' \n' }))).toBe('exited')
    expect(statusLabel(e(1, { exitCode: 1 }))).toBe('Exit 1')
  })
  it('exit -1 that is not cancelled is failed, even without output', () => {
    expect(entryStatus(e(1, { exitCode: -1 }))).toBe('failed')
    expect(statusLabel(e(1, { exitCode: -1 }))).toBe('Failed')
  })
  it('labels', () => {
    expect(statusLabel(e(1, { duration: -1 }))).toBe('Running')
    expect(statusLabel(e(1))).toBe('OK')
    expect(statusLabel(e(1, { cancelled: true, exitCode: -1 }))).toBe('Cancelled')
    expect(statusLabel(e(1, { exitCode: 128, output: 'x' }))).toBe('Failed (128)')
  })
})

describe('durationText', () => {
  it('formats', () => {
    expect(durationText(-1)).toBe('…')
    expect(durationText(0)).toBe('0 ms')
    expect(durationText(950)).toBe('950 ms')
    expect(durationText(1500)).toBe('1.5 s')
    expect(durationText(1000)).toBe('1 s')
    expect(durationText(59950)).toBe('1 min')
    expect(durationText(59940)).toBe('59.9 s')
    expect(durationText(65000)).toBe('1 min 5 s')
    expect(durationText(120000)).toBe('2 min')
  })
})

describe('folderName', () => {
  it('takes the last segment of either separator', () => {
    expect(folderName('/home/u/proj')).toBe('proj')
    expect(folderName('C:\\Users\\u\\proj\\')).toBe('proj')
    expect(folderName('proj')).toBe('proj')
    expect(folderName('')).toBe('')
  })
})

describe('filterLog', () => {
  const list = [
    e(1, { args: ['log', '-1'] }),
    e(2, { args: ['push'], exitCode: 1, output: 'rejected' }),
    e(3, { args: ['grep', 'x'], exitCode: 1 }),
    e(4, { args: ['status'], dir: '/work/Alpha' }),
  ]
  it('failedOnly keeps only failed entries', () => expect(filterLog(list, '', true).map(x => x.id)).toEqual([2]))
  it('the query matches the command, case-insensitively', () => expect(filterLog(list, 'LOG', false).map(x => x.id)).toEqual([1]))
  it('the query matches the folder', () => expect(filterLog(list, 'alpha', false).map(x => x.id)).toEqual([4]))
  it('combines both', () => expect(filterLog(list, 'push', true).map(x => x.id)).toEqual([2]))
  it('an empty query keeps everything', () => expect(filterLog(list, '  ', false)).toHaveLength(4))
})

describe('entryDetails', () => {
  it('shows the fields it has and nothing else', () => {
    const t = entryDetails(e(1, { args: ['push'], exitCode: 1, output: 'rejected', opId: 'op1' }))
    expect(t).toContain('Command: git push')
    expect(t).toContain('Operation: op1')
    expect(t).toContain('Output:\nrejected')
    expect(entryDetails(e(1))).not.toContain('Operation:')
    expect(entryDetails(e(1))).toContain('(none)')
  })
})

describe('applyPage', () => {
  const st = { list: [e(1)], seq: 5 }
  it('merges a normal page and moves seq', () => {
    const n = applyPage(st, { seq: 7, entries: [e(2)] }, 0, 0)
    expect(n.seq).toBe(7)
    expect(n.list.map(x => x.id)).toEqual([1, 2])
  })
  it('drops a page of an older epoch', () => expect(applyPage(st, { seq: 9, entries: [e(2)] }, 0, 1)).toBe(st))
  it('drops a page with an older seq', () => expect(applyPage(st, { seq: 3, entries: [e(2)] }, 0, 0)).toBe(st))
  it('an empty page with the same seq returns the same state', () => expect(applyPage(st, { seq: 5, entries: [] }, 0, 0)).toBe(st))
  it('an empty page with a newer seq keeps the same list array', () => {
    const n = applyPage(st, { seq: 6, entries: [] }, 0, 0)
    expect(n.seq).toBe(6)
    expect(n.list).toBe(st.list)
  })
})

describe('entryDetails exit code', () => {
  it('shows the exit code once finished, not while running', () => {
    expect(entryDetails(e(1, { exitCode: 128, output: 'x' }))).toContain('Exit code: 128')
    expect(entryDetails(e(1, { duration: -1, exitCode: -1 }))).not.toContain('Exit code')
  })
})

describe('http entries', () => {
  const h = (o: Partial<CommandEntry> = {}) => e(1, { kind: 'http', args: ['GET', 'https://a/b'], ...o })
  it('shows the method and URL', () => expect(entryCommand(h())).toBe('GET https://a/b'))
  it('200 is ok, 404 and -1 are failed', () => {
    expect(entryStatus(h({ exitCode: 200 }))).toBe('ok')
    expect(entryStatus(h({ exitCode: 404 }))).toBe('failed')
    expect(entryStatus(h({ exitCode: -1 }))).toBe('failed')
  })
  it('labels the HTTP status', () => {
    expect(statusLabel(h({ exitCode: 404, output: 'x' }))).toBe('HTTP 404')
    expect(statusLabel(h({ exitCode: 200 }))).toBe('HTTP 200')
    expect(statusLabel(h({ exitCode: -1 }))).toBe('Failed')
  })
  it('details show the HTTP status, not an exit code', () => {
    const d = entryDetails(h({ exitCode: 200 }))
    expect(d).toContain('HTTP status: 200')
    expect(d).not.toContain('Exit code')
  })
})
