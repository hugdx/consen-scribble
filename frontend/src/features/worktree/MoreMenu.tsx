import { Button, Menu, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { MoreHorizontalRegular } from '@fluentui/react-icons'
import { renderItems, type MenuItem } from '../../components/ContextMenu'

/** "More actions" dropdown for a section toolbar; later features append items. */
export function MoreMenu({ items }: { items: MenuItem[] }) {
  const { t } = useTranslation()
  return (
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content={t('commit.more')} relationship="label" withArrow>
          <Button appearance="subtle" size="small" icon={<MoreHorizontalRegular />} aria-label={t('commit.more')} />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>{renderItems(items, () => {})}</MenuList>
      </MenuPopover>
    </Menu>
  )
}
