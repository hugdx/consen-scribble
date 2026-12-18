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
  return (
    <div className="repo-tabs" role="tablist" aria-label={t('tabs.list')}>
      {tabs.map(tab => {
        const label = labels.get(tab.id) || t('tabs.empty')
        const selected = tab.id === active
        return (
          <div key={tab.id} className={`repo-tab${selected ? ' selected' : ''}`}
               onAuxClick={e => { if (e.button === 1) { e.preventDefault(); void closeTabById(tab.id) } }}
               onMouseDown={e => { if (e.button === 1) e.preventDefault() /* no autoscroll cursor */ }}>
            <button type="button" role="tab" aria-selected={selected} className="repo-tab-label" title={tab.root || label}
                    onClick={() => void switchTab(tab.id)}>
              {label}
            </button>
            <button type="button" className="repo-tab-close" aria-label={t('tabs.close', { name: label })} title={t('tabs.close', { name: label })}
                    onClick={() => void closeTabById(tab.id)}>
              <DismissRegular />
            </button>
          </div>
        )
      })}
      <Tooltip content={t('tabs.new')} relationship="label">
        <Button appearance="subtle" size="small" className="repo-tab-add" icon={<AddRegular />} onClick={newRepoTab} />
      </Tooltip>
    </div>
  )
}
