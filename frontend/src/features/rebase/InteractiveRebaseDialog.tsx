import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Caption1, Dropdown, Input, MessageBar, MessageBarBody, Option } from '@fluentui/react-components'
import { ReOrderDotsVerticalRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import type { RebaseOptions, TodoAction, TodoItem } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useOp } from '../branches/useOp'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import {
  COMMIT_ACTIONS, insertRow, keyAction, moveRows, moveTo, removeRows, setAction, toItems, toRows, todoSummary,
  validateRows, type TodoRow,
} from './todoEdit'
import './rebase.css'

const FIXUP_C = 'fixup -C' // i18n-ignore: git todo keyword (its description is translated)

/** The value shown / selected in the action dropdown. */
const choiceOf = (r: TodoRow) => (r.action === 'fixup' && r.arg === '-C' ? FIXUP_C : r.action)

interface RowProps {
  row: TodoRow
  selected: boolean
  lineTop: boolean
  lineBottom: boolean
  onSelect: (key: string, e: React.MouseEvent) => void
  onChoice: (key: string, choice: string) => void
  onExec: (key: string, value: string) => void
  onDragStart: (key: string, e: React.DragEvent) => void
  onDragOver: (index: number, e: React.DragEvent) => void
  onDrop: (e: React.DragEvent) => void
  onDragEnd: () => void
  index: number
  fixupAmend: boolean
}

// Memoised: a click or key press re-renders only the rows whose own props changed.
const Row = memo(function Row({ row, selected, lineTop, lineBottom, onSelect, onChoice, onExec, onDragStart, onDragOver, onDrop, onDragEnd, index, fixupAmend }: RowProps) {
  const { t } = useTranslation()
  const choiceLabel = (c: string) => (c === FIXUP_C ? t('rebase.todo.fixupC') : c) // todo actions are git keywords
  const commit = row.hash !== ''
  const cls = ['rebase-row', selected ? 'sel' : '', lineTop ? 'line-top' : '', lineBottom ? 'line-bottom' : '',
    row.action === 'drop' ? 'dropped' : '', row.action === 'squash' || row.action === 'fixup' ? 'squashed' : ''].filter(Boolean).join(' ')
  return (
    <tr className={cls} data-key={row.key} onMouseDown={e => onSelect(row.key, e)} onDragOver={e => onDragOver(index, e)} onDrop={onDrop}>
      <td className="rebase-handle" draggable onDragStart={e => onDragStart(row.key, e)} onDragEnd={onDragEnd}>
        <ReOrderDotsVerticalRegular />
      </td>
      <td className="rebase-action">
        {commit ? (
          <Dropdown size="small" aria-label={t('rebase.todo.action')} value={choiceLabel(choiceOf(row))} selectedOptions={[choiceOf(row)]}
                    onOptionSelect={(_, d) => d.optionValue && onChoice(row.key, d.optionValue)}>
            {COMMIT_ACTIONS.flatMap(a => a === 'fixup' && (fixupAmend || row.arg === '-C') ? [a, FIXUP_C] : [a]).map(a => (
              <Option key={a} value={a} text={choiceLabel(a)}>{choiceLabel(a)}</Option>
            ))}
          </Dropdown>
        ) : row.action === 'exec' ? (
          <Input size="small" aria-label={t('rebase.todo.execCommand')} placeholder={t('rebase.todo.execPlaceholder')} value={row.arg} autoFocus={row.arg === ''}
                 onChange={(_, d) => onExec(row.key, d.value)} />
        ) : (
          <span className="rebase-word">{row.action}{row.action === 'update-ref' ? ` ${row.arg}` : ''}</span>
        )}
      </td>
      <td className="rebase-hash">{commit && <code>{row.hash.slice(0, 8)}</code>}</td>
      <td className="rebase-subject"><span>{row.subject}</span></td>
    </tr>
  )
})

export function InteractiveRebaseDialog({ opts, todo, title, fixupAmend, onClose }: {
  opts: RebaseOptions; todo: TodoItem[]; title: string; fixupAmend: boolean; onClose: () => void
}) {
  const { t } = useTranslation()
  const op = useOp()
  const [rows, setRows] = useState<TodoRow[]>(() => toRows(todo))
  const [sel, setSel] = useState<ReadonlySet<string>>(new Set())
  const [dropAt, setDropAt] = useState<number | null>(null) // insertion position 0..n while dragging
  const [confirmDrop, setConfirmDrop] = useState(false)
  const askDrop = useConfirm('dropCommits')
  const dontAskDrop = useDontAskAgain('dropCommits', confirmDrop)
  const rowsRef = useRef(rows); rowsRef.current = rows
  const selRef = useRef(sel); selRef.current = sel
  const anchor = useRef<string | null>(null)
  const dragKey = useRef<string | null>(null)
  const dropRef = useRef<number | null>(null)
  const tableRef = useRef<HTMLTableElement>(null)
  const scrollKey = useRef<string | null>(null)

  // Toolbar buttons take focus; give it back so the row keys keep working, and
  // keep the row that was moved / added in view.
  const refocus = (key?: string) => {
    tableRef.current?.focus({ preventScroll: true })
    if (key) scrollKey.current = key
  }
  useEffect(() => {
    const k = scrollKey.current
    if (!k) return
    scrollKey.current = null
    const tr = [...(tableRef.current?.querySelectorAll('tr[data-key]') ?? [])].find(el => el.getAttribute('data-key') === k)
    tr?.scrollIntoView({ block: 'nearest' })
  }, [rows])

  const error = useMemo(() => validateRows(rows), [rows])
  const summary = useMemo(() => todoSummary(rows), [rows])

  const select = useCallback((key: string, e: React.MouseEvent) => {
    if ((e.target as HTMLElement).closest('input,button,[role=combobox],[role=listbox]')) return
    const cur = rowsRef.current
    if (e.shiftKey && anchor.current) {
      const a = cur.findIndex(r => r.key === anchor.current), b = cur.findIndex(r => r.key === key)
      if (a >= 0 && b >= 0) {
        const [lo, hi] = a < b ? [a, b] : [b, a]
        setSel(new Set(cur.slice(lo, hi + 1).map(r => r.key)))
        return
      }
    }
    anchor.current = key
    if (e.ctrlKey || e.metaKey) {
      const next = new Set(selRef.current)
      if (!next.delete(key)) next.add(key)
      setSel(next)
    } else {
      setSel(new Set([key]))
    }
  }, [])

  // Rows are acted on together when the changed row is part of the selection.
  const targets = (key: string): ReadonlySet<string> => (selRef.current.has(key) ? selRef.current : new Set([key]))
  const onChoice = useCallback((key: string, choice: string) => {
    const [action, arg] = choice === FIXUP_C ? ['fixup' as TodoAction, '-C'] : [choice as TodoAction, '']
    setRows(rs => setAction(rs, targets(key), action, arg))
  }, [])
  const onExec = useCallback((key: string, value: string) => {
    setRows(rs => rs.map(r => (r.key === key ? { ...r, arg: value } : r)))
  }, [])

  const onDragStart = useCallback((key: string, e: React.DragEvent) => {
    dragKey.current = key
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', key)
  }, [])
  const onDragOver = useCallback((index: number, e: React.DragEvent) => {
    if (!dragKey.current) return
    e.preventDefault()
    const box = e.currentTarget.getBoundingClientRect()
    const at = e.clientY < box.top + box.height / 2 ? index : index + 1
    if (dropRef.current !== at) { dropRef.current = at; setDropAt(at) }
  }, [])
  // relatedTarget is null in WebKit, so compare the pointer with the tbody bounds instead.
  const onTbodyDragLeave = (e: React.DragEvent<HTMLTableSectionElement>) => {
    const b = e.currentTarget.getBoundingClientRect()
    if (e.clientX < b.left || e.clientX >= b.right || e.clientY < b.top || e.clientY >= b.bottom) {
      dropRef.current = null
      setDropAt(null)
    }
  }
  const endDrag = useCallback(() => { dragKey.current = null; dropRef.current = null; setDropAt(null) }, [])
  const onDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault()
    const from = dragKey.current, at = dropRef.current
    endDrag()
    if (from === null || at === null) return
    const f = rowsRef.current.findIndex(r => r.key === from)
    if (f < 0) return
    setRows(rs => moveTo(rs, from, at > f ? at - 1 : at))
  }, [endDrag])

  const move = (delta: -1 | 1) => {
    const cur = rowsRef.current
    const picked = cur.filter(r => selRef.current.has(r.key))
    setRows(moveRows(cur, selRef.current, delta))
    refocus(picked.length ? picked[delta < 0 ? 0 : picked.length - 1].key : undefined)
  }
  const remove = () => {
    const next = removeRows(rowsRef.current, selRef.current)
    const keep = new Set(next.map(r => r.key))
    setRows(next)
    setSel(new Set([...selRef.current].filter(k => keep.has(k))))
  }
  const insertAfterSelection = (row: Omit<TodoRow, 'key'>) => {
    const cur = rowsRef.current
    let after: string | null = cur.length ? cur[cur.length - 1].key : null
    for (let i = cur.length - 1; i >= 0; i--) if (selRef.current.has(cur[i].key)) { after = cur[i].key; break }
    const next = insertRow(cur, after, row)
    setRows(next)
    const added = next[after === null ? 0 : next.findIndex(r => r.key === after) + 1].key
    setSel(new Set([added]))
    // A new exec row then autofocuses its own input on mount; a break row keeps the table focused.
    refocus(added)
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if ((e.target as HTMLElement).closest('input,textarea,button,[role=combobox],[role=listbox]')) return
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) {
      e.preventDefault(); move(e.key === 'ArrowUp' ? -1 : 1); return
    }
    if (e.key === 'Delete') { e.preventDefault(); remove(); return }
    if (e.ctrlKey || e.metaKey || e.altKey) return
    const a = keyAction(e.key)
    if (a) { e.preventDefault(); setRows(rs => setAction(rs, selRef.current, a)) }
  }

  const start = () => {
    const items = toItems(rows)
    onClose()
    void op(() => api.startInteractiveRebase(opts, items), 'Interactive rebase' /* English: opOutcome builds an English sentence */)
  }
  const onStart = () => { if (!error) { if (summary.dropped > 0) askDrop(() => setConfirmDrop(true), start); else start() } }

  const dragging = dropAt !== null
  return (
    <>
      <Dialog xwide title={title} onClose={onClose} ignoreBackdropClick actions={<>
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!!error} onClick={onStart}>{t('rebase.todo.start')}</Button>
      </>}>
        <div className="rebase-todo-body">
          <div className="rebase-toolbar">
            <Button size="small" disabled={sel.size === 0} onClick={() => move(-1)}>{t('rebase.todo.moveUp')}</Button>
            <Button size="small" disabled={sel.size === 0} onClick={() => move(1)}>{t('rebase.todo.moveDown')}</Button>
            <Button size="small" onClick={() => insertAfterSelection({ action: 'exec', hash: '', subject: '', arg: '' })}>{t('rebase.todo.addExec')}</Button>
            <Button size="small" onClick={() => insertAfterSelection({ action: 'break', hash: '', subject: '', arg: '' })}>{t('rebase.todo.insertBreak')}</Button>
            <Button size="small" onClick={() => { setRows(toRows(todo)); setSel(new Set()); anchor.current = null; refocus() }}>{t('rebase.todo.reset')}</Button>
          </div>
          {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
          <div className="rebase-todo-scroll">
            <table ref={tableRef} className="rebase-todo" tabIndex={0} onKeyDown={onKeyDown} aria-label={t('rebase.todo.table')}>
              <thead><tr><th /><th>{t('rebase.todo.action')}</th><th>{t('rebase.todo.commit')}</th><th>{t('rebase.todo.subject')}</th></tr></thead>
              <tbody onDragLeave={onTbodyDragLeave}>
                {rows.map((r, i) => (
                  <Row key={r.key} row={r} index={i} selected={sel.has(r.key)}
                       lineTop={dragging && dropAt === i} lineBottom={dragging && dropAt === rows.length && i === rows.length - 1}
                       onSelect={select} onChoice={onChoice} onExec={onExec}
                       onDragStart={onDragStart} onDragOver={onDragOver} onDrop={onDrop} onDragEnd={endDrag} fixupAmend={fixupAmend} />
                ))}
              </tbody>
            </table>
          </div>
          <Caption1 className="rebase-caption">
            {t('rebase.todo.keys')}
            {' — '}{t('rebase.todo.summary', { dropped: summary.dropped, reworded: summary.reworded, edited: summary.edited, squashed: summary.squashed })}
          </Caption1>
        </div>
      </Dialog>
      {confirmDrop && (
        <Dialog title={t('rebase.todo.dropTitle')} onClose={() => setConfirmDrop(false)} actions={<>
          <Button onClick={() => setConfirmDrop(false)}>{t('common.cancel')}</Button>
          <Button appearance="primary" className="btn-danger" onClick={() => { dontAskDrop.commit(); setConfirmDrop(false); start() }}>{t('rebase.todo.dropOk')}</Button>
        </>}>
          <div>{t('rebase.todo.dropText', { n: summary.dropped })}</div>
          {dontAskDrop.checkbox && <div style={{ marginTop: 10 }}>{dontAskDrop.checkbox}</div>}
        </Dialog>
      )}
    </>
  )
}
