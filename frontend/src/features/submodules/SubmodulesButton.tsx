import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Button, CounterBadge, Menu, MenuDivider, MenuGroup, MenuGroupHeader, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip,
} from '@fluentui/react-components'
import { ArrowUpRegular, BoxMultipleRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import { useRepo } from '../../state/repo'
import { ManageSubmodulesDialog } from './ManageSubmodulesDialog'
import { useSubmodules, useUpdateSubmodules } from './SubmodulesShared'
import { DEFAULT_UPDATE_FORM, attentionCount, baseName, nestingLevel, statusLabel, submoduleSummary, updateOptions } from './submoduleText'
import './submodules.css'

/** Toolbar dropdown: open a submodule or the superproject, update / synchronize, manage. Hidden when there is nothing to show. */
export function SubmodulesButton() {
  const { t } = useTranslation()
  const { openRepo, run, notify } = useRepo()
  const { list, location } = useSubmodules()
  const update = useUpdateSubmodules()
  const [manage, setManage] = useState(false)
  const superproject = location?.superproject ?? ''
  const hidden = list.length === 0 && !superproject
  const attention = attentionCount(list)
  const tip = submoduleSummary(list) || t('submodules.button.superproject', { name: baseName(superproject) })
  return <>
    {!hidden && <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content={tip} relationship="label">
          <Button appearance="subtle" icon={<BoxMultipleRegular />} aria-label={t('submodules.button.aria')}>
            {attention > 0 && <CounterBadge className="sub-badge" size="small" color="danger" count={attention} overflowCount={99} />}
          </Button>
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          {superproject && (
            <MenuItem icon={<ArrowUpRegular />} onClick={() => { void openRepo(superproject) }}>
              {t('submodules.button.openSuperproject', { name: baseName(superproject) })}
            </MenuItem>
          )}
          {list.length > 0 && (
            <MenuGroup>
              <MenuGroupHeader>{t('submodules.manage.title')}</MenuGroupHeader>
              {list.map(s => (
                <MenuItem key={s.fullPath} disabled={s.status === 'uninitialized'} secondaryContent={statusLabel(s)}
                  onClick={() => { void openRepo(s.fullPath) }}>
                  <span style={{ paddingLeft: nestingLevel(s, list) * 12 }}>{s.path}</span>
                </MenuItem>
              ))}
            </MenuGroup>
          )}
          {list.length > 0 && <>
            <MenuDivider />
            <MenuItem onClick={() => update(updateOptions({ ...DEFAULT_UPDATE_FORM, init: false }, []))}>{t('submodules.button.updateAll')}</MenuItem>
            <MenuItem onClick={() => update(updateOptions(DEFAULT_UPDATE_FORM, []))}>{t('submodules.button.initUpdateAll')}</MenuItem>
            <MenuItem onClick={() => {
              void run(() => api.syncSubmodules([]).then(() => true)).then(ok => { if (ok) notify(t('submodules.synced')) })
            }}>{t('submodules.button.syncUrls')}</MenuItem>
          </>}
          <MenuItem onClick={() => setManage(true)}>{t('submodules.button.manage')}</MenuItem>
        </MenuList>
      </MenuPopover>
    </Menu>}
    {manage && <ManageSubmodulesDialog onClose={() => setManage(false)} />}
  </>
}
