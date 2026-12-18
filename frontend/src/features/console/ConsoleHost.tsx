import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useRepo } from '../../state/repo'
import { useResolvedTheme, useSettings } from '../../state/settings'
import { monoStack } from '../../state/themePalette'
import { useTabs } from '../tabs/tabsStore'
import { tabLabels } from '../tabs/tabsModel'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { initConsoles, setConsoleStyle, setLeaveDialog } from './terminalRegistry'

interface Ask { tabId: string; resolve: (ok: boolean) => void }

/**
 * Always mounted. It wires the console registry to the UI: toasts, theme and font, and the question asked before
 * a tab whose console is running is closed, emptied or given another repository ('closeRunningTerminal').
 */
export function ConsoleHost() {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const s = useSettings()
  const dark = useResolvedTheme() === 'dark'
  const tabs = useTabs()
  const [ask, setAsk] = useState<Ask | null>(null)
  const decided = useRef(false)

  useEffect(() => { initConsoles(notify) }, [notify])
  useEffect(() => {
    const family = s.codeFontFamily.trim()
    setConsoleStyle({ dark, fontFamily: family ? monoStack(family) : '', fontSize: s.codeFontSize })
  }, [dark, s.codeFontFamily, s.codeFontSize])
  useEffect(() => {
    setLeaveDialog(tabId => new Promise<boolean>(resolve => { decided.current = false; setAsk({ tabId, resolve }) }))
    return () => setLeaveDialog(null)
  }, [])

  if (!ask) return null
  const label = tabLabels(tabs.tabs).get(ask.tabId) || t('tabs.empty')
  // ConfirmDialog calls onClose and then onOk when the user agrees, so a close only means "no" if onOk did not follow.
  const close = () => { queueMicrotask(() => { if (!decided.current) ask.resolve(false) }); setAsk(null) }
  const ok = () => { decided.current = true; ask.resolve(true) }
  return <ConfirmDialog title={t('console.closeTitle')} text={t('console.closeText', { name: label })} okLabel={t('console.closeOk')}
                        danger confirmKey="closeRunningTerminal" onOk={ok} onClose={close} />
}
