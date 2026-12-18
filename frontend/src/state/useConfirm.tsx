import { useCallback, useEffect, useRef, useState, type ReactElement } from 'react'
import { Checkbox } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { tk } from '../i18n'
import { api } from '../api'
import { getSettings, setSettings } from './settings'
import { CONFIRMATIONS, dontAskLabel, hasTrackedChanges, needsConfirm, type ConfirmKey } from './confirmations'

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
export function useDontAskAgain(key: ConfirmKey, open = true): { checkbox: ReactElement | null; commit: () => void } {
  useTranslation() // re-renders on a language switch, so the label below follows it
  const [checked, setChecked] = useState(false)
  // A dialog hosted by a long-lived parent passes `open`: the tick is cleared when it closes, so Cancel forgets it.
  useEffect(() => { if (!open) setChecked(false) }, [open])
  const english = dontAskLabel(key)
  const lock = CONFIRMATIONS.find(c => c.key === key)?.lock ?? 'never'
  const label = english === null ? null : tk('confirmations.dontAsk.' + lock, english)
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
export function useConfirmFresh(key: ConfirmKey): [ask: (show: () => void, proceed: () => void) => void, cancel: () => void] {
  const ask = useConfirm(key)
  const pending = useRef(false)
  const token = useRef(0)
  // Unmounting cancels a pending ask: nothing may run afterwards.
  useEffect(() => () => { token.current++; pending.current = false }, [])
  const askFresh = useCallback((show: () => void, proceed: () => void) => {
    if (pending.current) return // a status read is outstanding: a double click or repeated Enter acts once
    const prefs = getSettings().confirmations
    if (needsConfirm(key, prefs, false)) { show(); return }
    if (!needsConfirm(key, prefs, true)) { proceed(); return }
    pending.current = true
    const mine = ++token.current
    api.getStatus().then(st => {
      if (token.current !== mine) return
      pending.current = false
      ask(show, proceed, hasTrackedChanges(st))
    }, () => {
      if (token.current !== mine) return
      pending.current = false
      show()
    })
  }, [key, ask])
  /** The user cancelled or closed before the status arrived: neither `show` nor `proceed` runs. */
  const cancel = useCallback(() => { token.current++; pending.current = false }, [])
  return [askFresh, cancel]
}
