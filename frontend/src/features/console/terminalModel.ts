/**
 * Pure logic of the Console: input encoding, paste splitting, output acknowledgement batching, key routing and
 * the session router. No React, no DOM, no xterm: it is unit-tested on its own.
 */

/** UTF-8 bytes of a string as base64 (what `TerminalInput` takes). */
export function utf8ToBase64(s: string): string {
  return bytesToBase64(new TextEncoder().encode(s))
}

/** xterm's `onBinary` string: each char code is one byte. */
export function binaryToBase64(s: string): string {
  const b = new Uint8Array(s.length)
  for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i) & 0xff
  return bytesToBase64(b)
}

function bytesToBase64(b: Uint8Array): string {
  let bin = ''
  for (let i = 0; i < b.length; i += 0x8000) bin += String.fromCharCode(...b.subarray(i, i + 0x8000))
  return btoa(bin)
}

export function base64ToBytes(b64: string): Uint8Array {
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

function utf8Len(cp: number): number {
  return cp < 0x80 ? 1 : cp < 0x800 ? 2 : cp < 0x10000 ? 3 : 4
}

/** Splits a paste at code-point boundaries so that each chunk is at most `maxBytes` of UTF-8 (a code point is never split). */
export function chunkString(s: string, maxBytes: number): string[] {
  const out: string[] = []
  let start = 0
  let size = 0
  let i = 0
  while (i < s.length) {
    const cp = s.codePointAt(i)!
    const w = utf8Len(cp)
    if (size + w > maxBytes && i > start) {
      out.push(s.slice(start, i))
      start = i
      size = 0
    }
    size += w
    i += cp > 0xffff ? 2 : 1
  }
  if (start < s.length) out.push(s.slice(start))
  return out
}

/** Collects the byte counts of output the terminal has processed; `add` says when to acknowledge (R21: decoded bytes). */
export class AckBatcher {
  private pending = 0
  constructor(private readonly threshold = 64 * 1024) {}
  /** Returns the bytes to acknowledge now (0 = not yet). */
  add(n: number): number {
    this.pending += n
    if (this.pending < this.threshold) return 0
    return this.flush()
  }
  /** Returns whatever is still pending and resets. */
  flush(): number {
    const n = this.pending
    this.pending = 0
    return n
  }
}

export type ConsoleKeyAction = 'app' | 'copy' | 'paste' | 'terminal'

/** The commands whose shortcuts the application keeps while the terminal has the focus. */
const APP_COMMANDS = ['toggleConsole', 'newRepoTab', 'nextRepoTab', 'prevRepoTab']
const DEFAULT_APP_KEYS: ReadonlySet<string> = new Set(['Ctrl+`', 'Ctrl+PageDown', 'Ctrl+PageUp', 'Ctrl+Shift+T'])

/** The effective keys (user overrides applied, unassigned skipped) of the commands that stay with the application. */
export function terminalAppKeys(hotkeys: readonly { command: string; keys: string }[]): ReadonlySet<string> {
  return new Set(hotkeys.filter(h => h.keys !== '' && APP_COMMANDS.includes(h.command)).map(h => h.keys))
}

/**
 * What a key press in the terminal does. `name` is `keyName(e)` ("Ctrl" also stands for Cmd).
 * Everything not listed goes to the shell, Ctrl+W and Ctrl+B included.
 */
export function consoleKeyAction(
  name: string, hasSelection: boolean, isMac: boolean, appKeys: ReadonlySet<string> = DEFAULT_APP_KEYS,
): ConsoleKeyAction {
  if (appKeys.has(name)) return 'app'
  if (name === 'Ctrl+Shift+V') return 'paste'
  if (name === 'Ctrl+Shift+C') return hasSelection ? 'copy' : 'terminal'
  if (isMac && name === 'Ctrl+V') return 'paste'
  if (isMac && name === 'Ctrl+C' && hasSelection) return 'copy'
  return 'terminal'
}

export interface Dropped { id: string; bytes: number }

/**
 * id to entry, plus a bounded buffer for events that arrive before the id is known (R8: `TerminalStart` returns
 * the id after the first output was already sent). `push` returns what it had to drop, so the caller can
 * acknowledge those bytes and the Go pump never stalls.
 */
export function sessionRouter<T, B = unknown>(opts: { perIdCap?: number; maxIds?: number } = {}) {
  const perIdCap = opts.perIdCap ?? 256 * 1024
  const maxIds = opts.maxIds ?? 8
  const MAX_CLOSED = 64
  const entries = new Map<string, T>()
  const buffers = new Map<string, { items: B[]; bytes: number }>() // insertion order = oldest id first
  const closed = new Set<string>()
  const overflowed = new Set<string>() // ids that lost a chunk: everything after it is dropped too, so no hole reaches the replay

  return {
    /** Registers the entry and returns the items buffered for it, in arrival order. */
    set(id: string, v: T): B[] {
      entries.set(id, v)
      closed.delete(id)
      const b = buffers.get(id)
      buffers.delete(id)
      overflowed.delete(id)
      return b ? b.items : []
    },
    get: (id: string): T | undefined => entries.get(id),
    delete(id: string): void {
      entries.delete(id)
      buffers.delete(id)
      overflowed.delete(id)
      closed.add(id)
      if (closed.size > MAX_CLOSED) closed.delete(closed.values().next().value as string)
    },
    /** Keeps an item for an id that is not registered yet. Returns the bytes dropped (to acknowledge). */
    push(id: string, item: B, bytes: number): Dropped[] {
      if (closed.has(id)) return bytes > 0 ? [{ id, bytes }] : []
      const dropped: Dropped[] = []
      let b = buffers.get(id)
      if (!b) {
        b = { items: [], bytes: 0 }
        buffers.set(id, b)
        while (buffers.size > maxIds) {
          const [oldId, old] = buffers.entries().next().value as [string, { items: B[]; bytes: number }]
          buffers.delete(oldId)
          overflowed.delete(oldId)
          if (old.bytes > 0) dropped.push({ id: oldId, bytes: old.bytes })
        }
      }
      if (bytes > 0 && (overflowed.has(id) || b.bytes + bytes > perIdCap)) {
        overflowed.add(id)
        dropped.push({ id, bytes })
        return dropped
      }
      b.items.push(item)
      b.bytes += bytes
      return dropped
    },
    /** Forgets every entry and buffered item (the startup `TerminalCloseAll`). */
    clear(): void {
      entries.clear()
      buffers.clear()
      overflowed.clear()
      closed.clear()
    },
  }
}
