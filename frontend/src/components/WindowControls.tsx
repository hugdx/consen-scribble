import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Tooltip } from '@fluentui/react-components'
import { DismissRegular, MaximizeRegular, SquareMultipleRegular, SubtractRegular } from '@fluentui/react-icons'
import { flushSettings } from '../state/settings'
import { appWindow, errorMessage } from '../api'

/**
 * The window has no system title bar (frameless, see main.go): the app's own
 * toolbar is the drag area and these are its minimise / maximise / close
 * buttons. macOS keeps its native traffic lights (hidden-inset title bar), so
 * nothing is drawn there.
 */
export const IS_MAC = /Mac/i.test(navigator.platform || navigator.userAgent)

export function WindowControls() {
  const { t } = useTranslation()
  const [max, setMax] = useState(false)
  useEffect(() => {
    if (IS_MAC) return
    const check = () => { appWindow.isMaximised().then(setMax).catch((e) => console.warn(errorMessage(e))) }
    check()
    window.addEventListener('resize', check)
    return () => window.removeEventListener('resize', check)
  }, [])
  if (IS_MAC) return null
  return (
    <div className="window-controls">
      <Tooltip content={t('window.minimize')} relationship="label">
        <button className="window-btn" onClick={() => void appWindow.minimise()}><SubtractRegular /></button>
      </Tooltip>
      <Tooltip content={max ? t('window.restore') : t('window.maximize')} relationship="label">
        <button className="window-btn" onClick={() => void appWindow.toggleMaximise()}>{max ? <SquareMultipleRegular /> : <MaximizeRegular />}</button>
      </Tooltip>
      <Tooltip content={t('common.close')} relationship="label">
        <button className="window-btn window-close" onClick={() => void flushSettings().finally(() => void appWindow.quit())}><DismissRegular /></button>
      </Tooltip>
    </div>
  )
}

/** Double-click on an empty part of a drag area maximises / restores the window. */
export function onDragAreaDoubleClick(e: React.MouseEvent) {
  const t = e.target as HTMLElement
  if (IS_MAC) return
  if (getComputedStyle(t).getPropertyValue('--wails-draggable').trim() === 'drag') void appWindow.toggleMaximise()
}
