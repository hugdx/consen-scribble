import { describe, expect, it } from 'vitest'
import {
  AckBatcher, base64ToBytes, binaryToBase64, chunkString, consoleKeyAction, sessionRouter, terminalAppKeys, utf8ToBase64,
} from '../src/features/console/terminalModel'

const bytes = (...n: number[]) => Uint8Array.from(n)

describe('encoding', () => {
  it('input round-trips UTF-8', () => {
    expect(base64ToBytes(utf8ToBase64('ố\u{1F600}'))).toEqual(new TextEncoder().encode('ố\u{1F600}'))
  })
  it('binary input is one byte per char code', () => {
    expect(Array.from(base64ToBytes(binaryToBase64('\x1b[M !!')))).toEqual([27, 91, 77, 32, 33, 33])
    expect(Array.from(base64ToBytes(binaryToBase64('ǿ')))).toEqual([0xff]) // & 0xff
  })
  it('an empty string is an empty payload', () => {
    expect(utf8ToBase64('')).toBe('')
    expect(base64ToBytes('').length).toBe(0)
  })
})

describe('chunkString', () => {
  it('keeps every UTF-8 chunk within the limit and never splits a code point', () => {
    const s = 'a'.repeat(70000) + 'ố'
    const chunks = chunkString(s, 65536)
    expect(chunks.join('')).toBe(s)
    for (const c of chunks) expect(new TextEncoder().encode(c).length).toBeLessThanOrEqual(65536)
    expect(chunks.some(c => c.includes('ố'))).toBe(true)
  })
  it('does not split a surrogate pair', () => {
    const s = 'a'.repeat(7) + '\u{1F600}' + 'b'
    const chunks = chunkString(s, 8) // the emoji is 4 bytes: 7 + 4 > 8
    expect(chunks.join('')).toBe(s)
    for (const c of chunks) {
      expect(new TextEncoder().encode(c).length).toBeLessThanOrEqual(8)
      expect(c).not.toMatch(/^[\udc00-\udfff]|[\ud800-\udbff]$/)
    }
  })
  it('returns nothing for an empty string', () => {
    expect(chunkString('', 10)).toEqual([])
  })
})

describe('AckBatcher', () => {
  it('acks once 64 KiB is pending and flushes the rest', () => {
    const b = new AckBatcher(65536)
    expect(b.add(1000)).toBe(0)
    expect(b.add(70000)).toBe(71000)
    expect(b.add(5)).toBe(0)
    expect(b.flush()).toBe(5)
    expect(b.flush()).toBe(0)
  })
  it('defaults to 64 KiB', () => {
    const b = new AckBatcher()
    expect(b.add(65535)).toBe(0)
    expect(b.add(1)).toBe(65536)
  })
})

describe('consoleKeyAction', () => {
  it('app keys stay with the application', () => {
    expect(consoleKeyAction('Ctrl+`', false, false)).toBe('app')
    expect(consoleKeyAction('Ctrl+PageDown', false, false)).toBe('app')
    expect(consoleKeyAction('Ctrl+PageUp', false, false)).toBe('app')
    expect(consoleKeyAction('Ctrl+Shift+T', false, false)).toBe('app')
  })
  it('Ctrl+Shift+C copies only with a selection', () => {
    expect(consoleKeyAction('Ctrl+Shift+C', true, false)).toBe('copy')
    expect(consoleKeyAction('Ctrl+Shift+C', false, false)).toBe('terminal')
  })
  it('Ctrl+C is copy on macOS with a selection and SIGINT elsewhere', () => {
    expect(consoleKeyAction('Ctrl+C', true, true)).toBe('copy')
    expect(consoleKeyAction('Ctrl+C', false, true)).toBe('terminal')
    expect(consoleKeyAction('Ctrl+C', true, false)).toBe('terminal')
  })
  it('paste', () => {
    expect(consoleKeyAction('Ctrl+Shift+V', false, false)).toBe('paste')
    expect(consoleKeyAction('Ctrl+V', false, true)).toBe('paste')
    expect(consoleKeyAction('Ctrl+V', false, false)).toBe('terminal')
  })
  it('everything else, including Ctrl+W and Ctrl+B, belongs to the shell', () => {
    for (const k of ['Ctrl+B', 'F5', 'Ctrl+W', 'Ctrl+O', 'Alt+Left', 'Ctrl+Tab']) expect(consoleKeyAction(k, true, false)).toBe('terminal')
  })
})

describe('terminalAppKeys (rebound shortcuts)', () => {
  const hk = (command: string, keys: string) => ({ command, keys })
  const rebound = terminalAppKeys([
    hk('toggleConsole', 'Ctrl+Alt+K'), hk('nextRepoTab', 'Ctrl+Alt+Right'), hk('prevRepoTab', ''), hk('newRepoTab', 'Ctrl+Shift+T'),
    hk('closeRepo', 'Ctrl+W'),
  ])
  it('collects the effective keys of the console and tab commands only', () => {
    expect([...rebound].sort()).toEqual(['Ctrl+Alt+K', 'Ctrl+Alt+Right', 'Ctrl+Shift+T'])
  })
  it('a rebound key is an app key and the old default goes to the shell', () => {
    expect(consoleKeyAction('Ctrl+Alt+K', false, false, rebound)).toBe('app')
    expect(consoleKeyAction('Ctrl+Alt+Right', false, false, rebound)).toBe('app')
    expect(consoleKeyAction('Ctrl+`', false, false, rebound)).toBe('terminal')
    expect(consoleKeyAction('Ctrl+PageDown', false, false, rebound)).toBe('terminal')
    expect(consoleKeyAction('Ctrl+PageUp', false, false, rebound)).toBe('terminal') // unassigned
    expect(consoleKeyAction('Ctrl+W', false, false, rebound)).toBe('terminal')
  })
})

describe('sessionRouter', () => {
  it('routes data by session id', () => {
    const r = sessionRouter<string>()
    r.set('a', 'A')
    r.set('b', 'B')
    expect(r.get('a')).toBe('A')
    expect(r.get('b')).toBe('B')
    r.delete('a')
    expect(r.get('a')).toBeUndefined()
    expect(r.get('b')).toBe('B')
  })
  it('buffers data that arrives before set', () => {
    const r = sessionRouter<string, string>()
    expect(r.push('x', 'a', 1)).toEqual([])
    expect(r.push('x', 'b', 1)).toEqual([])
    expect(r.set('x', 'X')).toEqual(['a', 'b'])
    expect(r.get('x')).toBe('X')
    expect(r.set('x', 'X2')).toEqual([]) // consumed once
  })
  it('acks the bytes it drops past the per-id cap, and keeps the oldest bytes', () => {
    const r = sessionRouter<string, string>({ perIdCap: 10, maxIds: 8 })
    expect(r.push('x', 'a', 6)).toEqual([])
    expect(r.push('x', 'b', 6)).toEqual([{ id: 'x', bytes: 6 }])
    expect(r.set('x', 'X')).toEqual(['a'])
  })
  it('after an overflow drops and acks every later chunk of that id, so the replay has no hole', () => {
    const r = sessionRouter<string, string>({ perIdCap: 10, maxIds: 8 })
    expect(r.push('x', 'a', 6)).toEqual([])
    expect(r.push('x', 'big', 6)).toEqual([{ id: 'x', bytes: 6 }]) // overflow
    expect(r.push('x', 'small', 1)).toEqual([{ id: 'x', bytes: 1 }]) // would fit, but a hole would follow
    expect(r.push('x', 'exit', 0)).toEqual([]) // an exit has no bytes and is kept
    expect(r.set('x', 'X')).toEqual(['a', 'exit'])
    expect(r.push('y', 'ok', 1)).toEqual([]) // other ids are unaffected
  })
  it('keeps at most 8 unknown ids, dropping the oldest and reporting its bytes', () => {
    const r = sessionRouter<string, string>({ perIdCap: 100, maxIds: 2 })
    r.push('a', 'a1', 3)
    r.push('b', 'b1', 4)
    expect(r.push('c', 'c1', 5)).toEqual([{ id: 'a', bytes: 3 }])
    expect(r.set('a', 'A')).toEqual([])
    expect(r.set('b', 'B')).toEqual(['b1'])
  })
  it('ignores late events of a deleted session', () => {
    const r = sessionRouter<string, string>()
    r.set('x', 'X')
    r.delete('x')
    expect(r.push('x', 'late', 7)).toEqual([{ id: 'x', bytes: 7 }]) // nothing to deliver to: acked and dropped
    expect(r.set('y', 'Y')).toEqual([])
  })
  it('clear forgets buffered items and entries', () => {
    const r = sessionRouter<string, string>()
    r.push('x', 'a', 1)
    r.set('y', 'Y')
    r.clear()
    expect(r.get('y')).toBeUndefined()
    expect(r.set('x', 'X')).toEqual([])
  })
})
