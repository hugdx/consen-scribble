import type { ReactNode, RefObject } from 'react'
import { Badge, Button, Checkbox, Dropdown, Input, Option, Spinner, ToggleButton, Tooltip } from '@fluentui/react-components'
import { DismissRegular, FilterRegular } from '@fluentui/react-icons'
import { isAdvancedActive, type AdvancedFilter, type QuickField, type QuickFilter } from './logFilter'
import { ViewMenu } from './ViewMenu'
import { AdvancedFilterDialog } from './AdvancedFilterDialog'
import { useState } from 'react'

const FIELDS: { value: QuickField; label: string }[] = [
  { value: 'message', label: 'Message' },
  { value: 'author', label: 'Author' },
  { value: 'committer', label: 'Committer' },
  { value: 'pickaxe', label: 'Diff contains' },
]

export function HistoryFilterBar({ quick, onQuick, adv, onAdv, allRefs, onAllRefs, pathFilter, onPathFilter, onClearPath, loading, inputRef, compareChip }: {
  quick: QuickFilter; onQuick: (q: QuickFilter) => void
  adv: AdvancedFilter; onAdv: (a: AdvancedFilter) => void
  allRefs: boolean; onAllRefs: (v: boolean) => void
  pathFilter: string; onPathFilter: (p: string) => void; onClearPath: () => void
  loading: boolean; inputRef: RefObject<HTMLInputElement | null>
  compareChip?: ReactNode
}) {
  const [dlg, setDlg] = useState(false)
  const raw = quick.text.trimStart().startsWith('--')
  const label = FIELDS.find(f => f.value === quick.field)?.label ?? 'Message'
  return (
    <div className="history-filter">
      <Input className="history-search" size="small" contentBefore={<FilterRegular />}
             placeholder="Filter… (Ctrl+E) — prefix -- for git log options" ref={inputRef}
             value={quick.text} onChange={(_, d) => onQuick({ ...quick, text: d.value })}
             onKeyDown={e => { if (e.key === 'Escape') onQuick({ ...quick, text: '' }) }} />
      <Dropdown className="history-field" size="small" disabled={raw} value={label} selectedOptions={[quick.field]}
                onOptionSelect={(_, d) => d.optionValue && onQuick({ ...quick, field: d.optionValue as QuickField })}>
        {FIELDS.map(f => <Option key={f.value} value={f.value}>{f.label}</Option>)}
      </Dropdown>
      <Tooltip content="Regular expression" relationship="label">
        <ToggleButton size="small" checked={quick.regex} onClick={() => onQuick({ ...quick, regex: !quick.regex })}>.*</ToggleButton>
      </Tooltip>
      <Button size="small" onClick={() => setDlg(true)}>
        Advanced… {isAdvancedActive(adv) && <Badge size="extra-small" color="brand" appearance="filled" className="history-adv-dot" />}
      </Button>
      <Checkbox label="All branches" checked={allRefs} onChange={(_, d) => onAllRefs(!!d.checked)} />
      {pathFilter && (
        <span className="history-pathfilter" title={`Showing only commits that change ${pathFilter}`}>
          <FilterRegular /> <span className="history-pathfilter-text">{pathFilter}</span>
          <Button size="small" appearance="transparent" icon={<DismissRegular />} aria-label="Clear path filter" onClick={onClearPath} />
        </span>
      )}
      {compareChip}
      <ViewMenu />
      {loading && <Spinner size="extra-tiny" label="Loading…" />}
      {dlg && <AdvancedFilterDialog value={adv} path={pathFilter} onClose={() => setDlg(false)}
                                    onApply={(a, p) => { onAdv(a); onPathFilter(p); setDlg(false) }} />}
    </div>
  )
}
