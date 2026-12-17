import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, Tooltip } from '@fluentui/react-components'
import { CodeRegular } from '@fluentui/react-icons'
import { useRepo } from '../../state/repo'
import { getScriptSelection } from './scriptSelection'
import { requestScriptRun, useScripts } from './scriptStore'

/** Toolbar "Scripts" menu: the enabled scripts marked "Show in the Scripts menu". Hidden when there are none. */
export function ScriptsMenu() {
  const { root } = useRepo()
  const items = useScripts().filter(s => s.enabled && s.inMenu)
  if (items.length === 0) return null
  return (
    <Menu>
      <MenuTrigger disableButtonEnhancement>
        <Tooltip content="Scripts" relationship="label">
          <Button appearance="subtle" icon={<CodeRegular />} aria-label="Scripts" />
        </Tooltip>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>
          {items.map(s => (
            <MenuItem key={s.id} secondaryContent={s.hotkey || undefined} onClick={() => requestScriptRun(s, getScriptSelection(root))}>{s.name}</MenuItem>
          ))}
        </MenuList>
      </MenuPopover>
    </Menu>
  )
}
