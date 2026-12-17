import { Button, Menu, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { MoreHorizontalRegular } from '@fluentui/react-icons'
import { renderItems, type MenuItem } from '../../components/ContextMenu'

/** "More actions" dropdown for a section toolbar; later features append items. */
export function MoreMenu({ items }: { items: MenuItem[] }) {
  return (
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content="More actions" relationship="label" withArrow>
          <Button appearance="subtle" size="small" icon={<MoreHorizontalRegular />} aria-label="More actions" />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>{renderItems(items, () => {})}</MenuList>
      </MenuPopover>
    </Menu>
  )
}
