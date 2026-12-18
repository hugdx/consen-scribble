import { describe, expect, it } from 'vitest'
import type { DiffLine, FileDiff } from '../src/api/types'
import { nextLineSelection, selectableKeys } from '../src/components/lineSelection'

const L = (kind: DiffLine['kind'], text: string): DiffLine => ({ kind, oldLine: 0, newLine: 0, text })
const diff: FileDiff = {
  path: 'f.txt', oldPath: 'f.txt', state: 'modified', binary: false, raw: '',
  hunks: [{
    header: '@@ -1,5 +1,5 @@', oldStart: 1, oldLines: 5, newStart: 1, newLines: 5,
    lines: [L('context', '1'), L('delete', '2'), L('add', 'TWO'), L('context', '3'), L('delete', '4'), L('context', '5'), L('add', 'six')],
  }],
}
const none = { shift: false, ctrl: false }

describe('lineSelection', () => {
  it('lists add/delete keys in display order', () => {
    expect(selectableKeys(diff)).toEqual(['0:1', '0:2', '0:4', '0:6'])
  })
  it('plain click selects only the clicked line', () => {
    expect([...nextLineSelection(diff, new Set(['0:1']), null, '0:4', none)]).toEqual(['0:4'])
  })
  it('ctrl click toggles', () => {
    const a = nextLineSelection(diff, new Set(['0:4']), '0:4', '0:2', { shift: false, ctrl: true })
    expect([...a].sort()).toEqual(['0:2', '0:4'])
    const b = nextLineSelection(diff, a, '0:2', '0:2', { shift: false, ctrl: true })
    expect([...b]).toEqual(['0:4'])
  })
  it('shift click selects the range from the anchor', () => {
    const s = nextLineSelection(diff, new Set(['0:1']), '0:1', '0:6', { shift: true, ctrl: false })
    expect([...s]).toEqual(['0:1', '0:2', '0:4', '0:6'])
  })
  it('shift click without anchor selects just the key', () => {
    expect([...nextLineSelection(diff, new Set(), null, '0:4', { shift: true, ctrl: false })]).toEqual(['0:4'])
  })
  it('click on a context line keeps the selection', () => {
    const prev = new Set(['0:2'])
    const s = nextLineSelection(diff, prev, '0:2', '0:3', none)
    expect([...s]).toEqual(['0:2'])
    expect(s).not.toBe(prev)
  })
})
