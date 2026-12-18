import { useEffect, useMemo, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Divider, Input, Popover, PopoverSurface, PopoverTrigger, Spinner } from '@fluentui/react-components'
import { SearchRegular } from '@fluentui/react-icons'
import { useCommand, type Command } from '../state/hotkeys'

export interface PickItem {
  key: string
  /** Main text; also what the search box matches (with `secondary`). */
  primary: string
  secondary?: string
  icon?: ReactElement
  current?: boolean
  disabled?: boolean
}

export interface PickAction { key: string; label: string; icon?: ReactElement; shortcut?: string; onClick: () => void }

/**
 * Toolbar dropdown with a search box, a keyboard-navigable list and optional
 * actions below it (Git Extensions' repository / branch switchers).
 * Items are loaded by `load` each time the dropdown opens.
 */
export function QuickPicker({ trigger, load, onPick, actions = [], placeholder, numbered, emptyText, width = 520, command }: {
  trigger: ReactElement
  load: () => Promise<PickItem[]>
  onPick: (item: PickItem) => void
  actions?: PickAction[]
  placeholder: string
  /** Prefix items with 1:, 2:, … (Git Extensions style). */
  numbered?: boolean
  emptyText?: string
  width?: number
  /** Keyboard command that opens the dropdown. */
  command?: Command
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  useCommand(command ?? 'checkoutBranch', command ? () => setOpen(true) : null)
  const [items, setItems] = useState<PickItem[] | null>(null)
  const [q, setQ] = useState('')
  const [active, setActive] = useState(0)
  const listRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    let live = true
    setItems(null); setQ(''); setActive(0)
    load().then(it => live && setItems(it)).catch(() => live && setItems([]))
    return () => { live = false }
  }, [open]) // eslint-disable-line react-hooks/exhaustive-deps

  const shown = useMemo(() => {
    const s = q.trim().toLowerCase()
    return (items ?? []).filter(i => !s || i.primary.toLowerCase().includes(s) || (i.secondary ?? '').toLowerCase().includes(s))
  }, [items, q])

  useEffect(() => { setActive(0) }, [q])
  useEffect(() => {
    listRef.current?.querySelector<HTMLElement>(`[data-idx="${active}"]`)?.scrollIntoView({ block: 'nearest' })
  }, [active])

  const pick = (it: PickItem | undefined) => {
    if (!it || it.disabled) return
    setOpen(false)
    onPick(it)
  }
  const runAction = (a: PickAction) => { setOpen(false); a.onClick() }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setActive(i => Math.min(shown.length - 1, i + 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActive(i => Math.max(0, i - 1)) }
    else if (e.key === 'Enter') { e.preventDefault(); pick(shown[active]) }
  }

  let list: ReactNode
  if (items === null) list = <div className="qp-empty"><Spinner size="tiny" label={t('common.loading')} /></div>
  else if (shown.length === 0) list = <div className="qp-empty">{emptyText ?? t('quickPicker.empty')}</div>
  else list = shown.map((it, i) => (
    <div key={it.key} data-idx={i} role="option" aria-selected={i === active} aria-disabled={it.disabled}
         className={`qp-item${i === active ? ' active' : ''}${it.current ? ' current' : ''}${it.disabled ? ' disabled' : ''}`}
         onMouseEnter={() => setActive(i)} onClick={() => pick(it)} title={it.primary}>
      {numbered && <span className="qp-num">{i + 1}:</span>}
      {it.icon && <span className="qp-icon">{it.icon}</span>}
      <span className="qp-primary">{it.primary}</span>
      {it.secondary && <span className="qp-secondary">{it.secondary}</span>}
    </div>
  ))

  return (
    <Popover open={open} onOpenChange={(_, d) => setOpen(d.open)} positioning="below-start" trapFocus>
      <PopoverTrigger disableButtonEnhancement>{trigger}</PopoverTrigger>
      <PopoverSurface className="qp" style={{ width }}>
        <Input autoFocus size="small" className="qp-search" contentBefore={<SearchRegular />} placeholder={placeholder}
               value={q} onChange={(_, d) => setQ(d.value)} onKeyDown={onKeyDown} />
        <div className="qp-list" role="listbox" ref={listRef}>{list}</div>
        {actions.length > 0 && <>
          <Divider className="qp-divider" />
          {actions.map(a => (
            <div key={a.key} className="qp-item qp-action" role="button" tabIndex={0} onClick={() => runAction(a)}
                 onKeyDown={e => { if (e.key === 'Enter') runAction(a) }}>
              {a.icon && <span className="qp-icon">{a.icon}</span>}
              <span className="qp-primary">{a.label}</span>
              {a.shortcut && <span className="qp-secondary">{a.shortcut}</span>}
            </div>
          ))}
        </>}
      </PopoverSurface>
    </Popover>
  )
}
