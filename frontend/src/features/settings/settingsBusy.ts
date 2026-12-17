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
