import { useEffect, useRef, useState } from 'react'
import { Combobox, Option } from '@fluentui/react-components'

/**
 * Freeform combobox for choosing an upstream (a remote-tracking branch such as "origin/main"; '' = none).
 * Commits on option select, Enter or blur when the text differs from `value`. `onCommit` resolves
 * true when the change was applied; on false (or a throw) the text reverts to `value`.
 * Option values are used whole - names are never split at '/'.
 */
export function UpstreamCombobox({ value, options, onCommit, disabled, ariaLabel, placeholder = 'No upstream' }: {
  value: string
  options: string[]
  onCommit: (value: string) => Promise<boolean>
  disabled?: boolean
  ariaLabel?: string
  placeholder?: string
}) {
  const [query, setQuery] = useState(value)
  const committing = useRef(false)
  useEffect(() => setQuery(value), [value])

  const commit = async (next: string) => {
    next = next.trim()
    if (committing.current || next === value) { setQuery(value); return }
    committing.current = true
    try {
      const ok = await onCommit(next)
      if (!ok) setQuery(value)
    } catch {
      setQuery(value)
    } finally {
      committing.current = false
    }
  }
  const q = query.trim().toLowerCase()
  const shown = options.filter(o => !q || o.toLowerCase().includes(q))

  return (
    <Combobox freeform size="small" aria-label={ariaLabel} disabled={disabled} value={query} placeholder={placeholder}
      selectedOptions={value ? [value] : []}
      onChange={e => setQuery(e.target.value)}
      onBlur={() => { void commit(query) }}
      onKeyDown={e => { if (e.key === 'Enter') void commit(query) }}
      onOptionSelect={(_, d) => { const v = d.optionValue ?? ''; setQuery(v); void commit(v) }}>
      {shown.map(o => <Option key={o} value={o}>{o}</Option>)}
    </Combobox>
  )
}
