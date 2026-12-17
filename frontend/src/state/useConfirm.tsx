import { useCallback, useState, type ReactElement } from 'react'
import { Checkbox } from '@fluentui/react-components'
import { getSettings, setSettings } from './settings'
import { dontAskLabel, needsConfirm, type ConfirmKey } from './confirmations'

/**
 * `ask(show, proceed, dirty?)`: calls `show()` to open the confirm, or `proceed()` when the user switched it off.
 * Call it from the opener (not from an effect), so a skipped confirm runs exactly once.
 */
export function useConfirm(key: ConfirmKey): (show: () => void, proceed: () => void, dirty?: boolean) => void {
  return useCallback((show, proceed, dirty = false) => {
    if (needsConfirm(key, getSettings().confirmations, dirty)) show()
    else proceed()
  }, [key])
}

/** The "Don't ask again" checkbox of a confirm (null for locked keys); `commit()` saves it when the user confirms. */
export function useDontAskAgain(key: ConfirmKey): { checkbox: ReactElement | null; commit: () => void } {
  const [checked, setChecked] = useState(false)
  const label = dontAskLabel(key)
  const checkbox = label === null ? null
    : <Checkbox checked={checked} label={label} onChange={(_, d) => setChecked(!!d.checked)} />
  const commit = () => {
    if (label === null || !checked) return
    setSettings({ confirmations: { ...getSettings().confirmations, [key]: false } })
  }
  return { checkbox, commit }
}
