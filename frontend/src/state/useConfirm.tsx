import { useCallback, useState, type ReactElement } from 'react'
import { Checkbox } from '@fluentui/react-components'
import { api } from '../api'
import { getSettings, setSettings } from './settings'
import { dontAskLabel, hasTrackedChanges, needsConfirm, type ConfirmKey } from './confirmations'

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

/**
 * Like `useConfirm` for the `dirty`-locked keys (resetHard, createEmptyBranch, abortOperation): `ask(show, proceed)`
 * skips the confirm only when the working tree has no tracked changes right now. The status held in state can be
 * stale (a file edited outside the app, a refresh still running), so it reads a fresh one and, if that fails,
 * asks. A status is only fetched when the confirm could be skipped.
 */
export function useConfirmFresh(key: ConfirmKey): (show: () => void, proceed: () => void) => void {
  const ask = useConfirm(key)
  return useCallback((show, proceed) => {
    const prefs = getSettings().confirmations
    if (needsConfirm(key, prefs, false)) { show(); return }
    if (!needsConfirm(key, prefs, true)) { proceed(); return }
    api.getStatus().then(st => ask(show, proceed, hasTrackedChanges(st)), () => show())
  }, [key, ask])
}
