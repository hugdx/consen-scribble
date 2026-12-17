import { describe, expect, it } from 'vitest'
import {
  insertRow, keyAction, moveRows, moveTo, removeRows, setAction, toItems, toRows, todoSummary, validateRows,
} from '../src/features/rebase/todoEdit'
import type { TodoItem } from '../src/api/types'

const h = (c: string) => c.repeat(40)
const pick = (c: string): TodoItem => ({ action: 'pick', hash: h(c), subject: `s ${c}`, arg: '' })
const base = (): TodoItem[] => [pick('a'), pick('b'), { action: 'update-ref', hash: '', subject: '', arg: 'refs/heads/x' }, pick('c'), pick('d')]
const names = (rows: { key: string }[]) => rows.map(r => r.key)

describe('toRows / toItems', () => {
  it('assigns stable keys and strips them again', () => {
    const items = base()
    const rows = toRows(items)
    expect(names(rows)).toEqual(['r0', 'r1', 'r2', 'r3', 'r4'])
    expect(toItems(rows)).toEqual(items)
    expect('key' in toItems(rows)[0]).toBe(false)
  })
})

describe('setAction', () => {
  it('changes commit rows only', () => {
    const rows = setAction(toRows(base()), new Set(['r1', 'r2']), 'squash')
    expect(rows[1].action).toBe('squash')
    expect(rows[2].action).toBe('update-ref')
  })
  it('keeps the fixup arg only for fixup', () => {
    let rows = setAction(toRows(base()), new Set(['r3']), 'fixup', '-C')
    expect(rows[3]).toMatchObject({ action: 'fixup', arg: '-C' })
    rows = setAction(rows, new Set(['r3']), 'pick')
    expect(rows[3]).toMatchObject({ action: 'pick', arg: '' })
  })
  it('does not mutate the input', () => {
    const rows = toRows(base())
    setAction(rows, new Set(['r0']), 'drop')
    expect(rows[0].action).toBe('pick')
  })
})

describe('moveRows', () => {
  const abcd = () => toRows([pick('a'), pick('b'), pick('c'), pick('d')])
  it('moves a block up keeping order', () => expect(names(moveRows(abcd(), new Set(['r1', 'r2']), -1))).toEqual(['r1', 'r2', 'r0', 'r3']))
  it('is a no-op at the edge', () => {
    const rows = abcd()
    expect(moveRows(rows, new Set(['r0']), -1)).toEqual(rows)
    expect(moveRows(rows, new Set(['r3']), 1)).toEqual(rows)
  })
  it('moves down', () => expect(names(moveRows(abcd(), new Set(['r2']), 1))).toEqual(['r0', 'r1', 'r3', 'r2']))
  it('moves a block down', () => expect(names(moveRows(abcd(), new Set(['r0', 'r1']), 1))).toEqual(['r2', 'r0', 'r1', 'r3']))
})

describe('moveTo', () => {
  const abcd = () => toRows([pick('a'), pick('b'), pick('c'), pick('d')])
  it('to the top', () => expect(names(moveTo(abcd(), 'r3', 0))).toEqual(['r3', 'r0', 'r1', 'r2']))
  it('to the end', () => expect(names(moveTo(abcd(), 'r0', 3))).toEqual(['r1', 'r2', 'r3', 'r0']))
  it('unknown key is a no-op', () => expect(names(moveTo(abcd(), 'zz', 1))).toEqual(['r0', 'r1', 'r2', 'r3']))
})

describe('insertRow / removeRows', () => {
  it('inserts after a key and removes exec / break only', () => {
    const rows = toRows([pick('a'), pick('b')])
    const withExec = insertRow(rows, 'r0', { action: 'exec', hash: '', subject: '', arg: 'make' })
    expect(withExec.map(r => r.action)).toEqual(['pick', 'exec', 'pick'])
    expect(withExec[1].key.startsWith('x')).toBe(true)
    const withTop = insertRow(withExec, null, { action: 'break', hash: '', subject: '', arg: '' })
    expect(withTop[0].action).toBe('break')
    expect(new Set(names(withTop)).size).toBe(4)
    const removed = removeRows(withExec, new Set(['r0', withExec[1].key]))
    expect(names(removed)).toEqual(['r0', 'r1'])
  })
  it('does not remove update-ref rows', () => {
    const rows = toRows(base())
    expect(removeRows(rows, new Set(['r2']))).toEqual(rows)
  })
})

describe('keyAction', () => {
  it('maps letters', () => {
    expect(keyAction('S')).toBe('squash')
    expect(keyAction('p')).toBe('pick')
    expect(keyAction('D')).toBe('drop')
    expect(keyAction('x')).toBeNull()
    expect(keyAction('Delete')).toBeNull()
  })
})

describe('validateRows', () => {
  const r = (items: TodoItem[]) => validateRows(toRows(items))
  const FIRST = 'The first commit cannot be squashed or fixed up'
  it('uppercase hash is rejected (the backend accepts lowercase only)', () =>
    expect(r([{ ...pick('a'), hash: 'A'.repeat(40) }])).toBe('A commit line needs a full commit hash'))
  it('empty', () => expect(r([])).toBe('The todo list is empty'))
  it('first squash', () => expect(r([{ ...pick('a'), action: 'squash' }, pick('b')])).toBe(FIRST))
  it('only drops before a fixup', () => expect(r([{ ...pick('a'), action: 'drop' }, { ...pick('b'), action: 'fixup' }])).toBe(FIRST))
  it('exec without command', () => expect(r([pick('a'), { action: 'exec', hash: '', subject: '', arg: '  ' }])).toBe('Exec command is empty'))
  it('exec with a newline', () => expect(r([pick('a'), { action: 'exec', hash: '', subject: '', arg: 'a\nb' }])).toBe('Exec command must be a single line'))
  it('short hash', () => expect(r([{ ...pick('a'), hash: 'abc' }])).toBe('A commit line needs a full commit hash'))
  it('valid', () => expect(r([pick('a'), { ...pick('b'), action: 'squash' }])).toBeNull())
  it('squash after a break following a pick is fine', () =>
    expect(r([pick('a'), { action: 'break', hash: '', subject: '', arg: '' }, { ...pick('b'), action: 'fixup' }])).toBeNull())
})

describe('todoSummary', () => {
  it('counts', () => {
    const items: TodoItem[] = [
      { ...pick('a'), action: 'drop' }, { ...pick('b'), action: 'reword' }, { ...pick('c'), action: 'edit' }, { ...pick('d'), action: 'fixup' },
    ]
    expect(todoSummary(toRows(items))).toEqual({ dropped: 1, reworded: 1, edited: 1, squashed: 1 })
  })
})
