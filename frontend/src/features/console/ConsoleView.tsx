import { useEffect, useRef, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Text } from '@fluentui/react-components'
import { ArrowClockwiseRegular } from '@fluentui/react-icons'
import { errorMessage } from '../../api'
import { useRepo } from '../../state/repo'
import { useResolvedTheme } from '../../state/settings'
import { attach, consoleStatus, detach, ensureSession, fitConsole, restart, subscribeConsoles } from './terminalRegistry'
import './console.css'

/** The Console tab body: the terminal of the active repository tab. The terminal itself lives in the registry. */
export function ConsoleView() {
  const { t } = useTranslation()
  const { root, tabId, notify } = useRepo()
  const theme = useResolvedTheme()
  const host = useRef<HTMLDivElement>(null)
  const status = useSyncExternalStore(subscribeConsoles, () => consoleStatus(tabId))

  useEffect(() => {
    const el = host.current
    if (!el) return
    // The terminal is created on first view (and starts its shell); later views reattach it.
    ensureSession(tabId, root, 80, 24).catch(e => notify(errorMessage(e), 'error'))
    attach(tabId, el)
    let timer: number | undefined
    const ro = new ResizeObserver(() => {
      window.clearTimeout(timer)
      timer = window.setTimeout(() => fitConsole(tabId), 50)
    })
    ro.observe(el)
    return () => { ro.disconnect(); window.clearTimeout(timer); detach(tabId) }
    // root is only read for the first start: a repository change in the tab ends the session (onTabClosed)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tabId])

  const ended = status.phase === 'exited' || status.phase === 'failed'
  return (
    <div className="console-view" data-theme={theme}>
      <div className="console-host" ref={host} />
      {ended && (
        <div className="console-bar">
          {status.phase === 'failed'
            ? <Text className="console-error" size={200}>{t('console.startFailed', { error: status.error })}</Text>
            : <Text className="console-error" size={200}>{t('console.exited', { code: status.code })}</Text>}
          <Button size="small" icon={<ArrowClockwiseRegular />}
                  onClick={() => restart(tabId, root).catch(e => notify(errorMessage(e), 'error'))}>
            {status.phase === 'failed' ? t('common.retry') : t('console.restart')}
          </Button>
        </div>
      )}
    </div>
  )
}
