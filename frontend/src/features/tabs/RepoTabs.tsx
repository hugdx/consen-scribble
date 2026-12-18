import { useEffect, useRef, type KeyboardEvent } from 'react'
import { Button, Tooltip } from '@fluentui/react-components'
import { AddRegular, DismissRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { useRepo } from '../../state/repo'
import { tabLabels } from './tabsModel'
import { useTabs } from './tabsStore'
import './tabs.css'

/** The repository tab strip: one tab per open repository, close buttons, and a button for a new empty tab. */
export function RepoTabs() {
  const { t } = useTranslation()
  const { tabs, active } = useTabs()
  const { switchTab, closeTabById, newRepoTab } = useRepo()
  const labels = tabLabels(tabs)
  const list = useRef<HTMLDivElement>(null)
  // The active tab stays visible when the strip scrolls; the wheel scrolls it sideways.
  useEffect(() => {
    list.current?.querySelector<HTMLElement>('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [active])
  useEffect(() => {
    const el = list.current
    if (!el) return
    const onWheel = (e: WheelEvent) => { if (e.deltaY !== 0 && el.scrollWidth > el.clientWidth) { e.preventDefault(); el.scrollLeft += e.deltaY } }
    el.addEventListener('wheel', onWheel, { passive: false })
    return () => el.removeEventListener('wheel', onWheel)
  }, [])
  // Roving tabindex: only the selected tab is in the Tab order; arrows, Home and End move focus (Enter / Space activate).
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const els = Array.from(list.current?.querySelectorAll<HTMLElement>('[role="tab"]') ?? [])
    const i = els.indexOf(document.activeElement as HTMLElement)
    if (i < 0) return
    const next = e.key === 'ArrowRight' ? (i + 1) % els.length : e.key === 'ArrowLeft' ? (i - 1 + els.length) % els.length
      : e.key === 'Home' ? 0 : e.key === 'End' ? els.length - 1 : -1
    if (next < 0) return
    e.preventDefault()
    els[next].focus()
  }
  return (
    <div className="repo-tabs-wrap">
    <div className="repo-tabs" role="tablist" aria-label={t('tabs.list')} ref={list} onKeyDown={onKeyDown}>
      {tabs.map(tab => {
        const label = labels.get(tab.id) || t('tabs.empty')
        const selected = tab.id === active
        return (
          <div key={tab.id} className={`repo-tab${selected ? ' selected' : ''}`}
               onAuxClick={e => { if (e.button === 1) { e.preventDefault(); void closeTabById(tab.id) } }}
               onMouseDown={e => { if (e.button === 1) e.preventDefault() /* no autoscroll cursor */ }}>
            <button type="button" role="tab" aria-selected={selected} tabIndex={selected ? 0 : -1} className="repo-tab-label" title={tab.root || label}
                    onClick={() => void switchTab(tab.id)}>
              {label}
            </button>
            <button type="button" tabIndex={-1} className="repo-tab-close" aria-label={t('tabs.close', { name: label })} title={t('tabs.close', { name: label })}
                    onClick={() => void closeTabById(tab.id)}>
              <DismissRegular />
            </button>
          </div>
        )
      })}
    </div>
      <Tooltip content={t('tabs.new')} relationship="label">
        <Button appearance="subtle" size="small" className="repo-tab-add" icon={<AddRegular />} onClick={newRepoTab} />
      </Tooltip>
    </div>
  )
}
