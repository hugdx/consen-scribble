import { createContext, useContext, useEffect } from 'react'

/** Lets a page tell the Settings dialog that a call is running, so Close and Esc do nothing until it returns. */
export const SettingsBusyContext = createContext<(busy: boolean) => void>(() => {})

export function useReportBusy(busy: boolean) {
  const set = useContext(SettingsBusyContext)
  useEffect(() => {
    set(busy)
    return () => set(false)
  }, [busy, set])
}

/** Lets a page tell the Settings dialog that it holds unsaved edits: Close, Esc and switching pages then ask first. */
export const SettingsDirtyContext = createContext<(dirty: boolean) => void>(() => {})

export function useReportDirty(dirty: boolean) {
  const set = useContext(SettingsDirtyContext)
  useEffect(() => {
    set(dirty)
    return () => set(false)
  }, [dirty, set])
}
