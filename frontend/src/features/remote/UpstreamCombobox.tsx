import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Combobox, Option } from '@fluentui/react-components'

/**
 * Freeform combobox for choosing an upstream (a remote-tracking branch such as "origin/main"; '' = none).
 * Commits on option select, Enter or blur when the text differs from `value`. `onCommit` resolves
 * true when the change was applied; on false (or a throw) the text reverts to `value`.
 * Option values are used whole - names are never split at '/'.
 */
export function UpstreamCombobox({ value, options, onCommit, onQueryChange, disabled, ariaLabel, placeholder }: {
  value: string
  options: string[]
  onCommit: (value: string) => Promise<boolean>
  /** Optional: called with the text on every edit and option pick (before any commit). */
  onQueryChange?: (text: string) => void
  disabled?: boolean
  ariaLabel?: string
  placeholder?: string
}) {
  const { t } = useTranslation()
  const [query, setQuery] = useState(value)
  const committing = useRef(false)
  // Last value applied successfully; stops a blur right after Enter/select from sending it twice
  // while the parent's `value` prop is still stale.
  const applied = useRef<string | null>(null)
  useEffect(() => { setQuery(value); applied.current = null }, [value])

  const commit = async (next: string) => {
    next = next.trim()
    if (committing.current || next === applied.current) return
    if (next === value) { setQuery(value); return }
    committing.current = true
    try {
      const ok = await onCommit(next)
      if (ok) applied.current = next
      else setQuery(value)
    } catch {
      setQuery(value)
    } finally {
      committing.current = false
    }
  }
  const q = query.trim().toLowerCase()
  const shown = options.filter(o => !q || o.toLowerCase().includes(q))

  return (
    <Combobox freeform size="small" aria-label={ariaLabel} disabled={disabled} value={query} placeholder={placeholder ?? t('remote.upstream.none')}
      selectedOptions={value ? [value] : []}
      onChange={e => { setQuery(e.target.value); onQueryChange?.(e.target.value) }}
      onBlur={() => { void commit(query) }}
      onKeyDown={e => { if (e.key === 'Enter') void commit(query) }}
      onOptionSelect={(_, d) => { const v = d.optionValue ?? ''; setQuery(v); onQueryChange?.(v); void commit(v) }}>
      {shown.map(o => <Option key={o} value={o}>{o}</Option>)}
    </Combobox>
  )
}
