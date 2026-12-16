import type { ReactElement } from 'react'
import { Menu, MenuDivider, MenuItem as FMenuItem, MenuList, MenuPopover, MenuTrigger } from '@fluentui/react-components'

export interface MenuItem {
  label: string; onClick: () => void; danger?: boolean; sep?: boolean; disabled?: boolean; icon?: ReactElement
  /** When set, the item opens a submenu with these items (onClick is ignored). */
  children?: MenuItem[]
}

function renderItems(items: MenuItem[], onClose: () => void) {
  return items.map((it, i) => {
    if (it.sep) return <MenuDivider key={i} />
    if (it.children) {
      return (
        <Menu key={i}>
          <MenuTrigger disableButtonEnhancement>
            <FMenuItem icon={it.icon} disabled={it.disabled}>{it.label}</FMenuItem>
          </MenuTrigger>
          <MenuPopover onContextMenu={e => e.preventDefault()}>
            <MenuList>{renderItems(it.children, onClose)}</MenuList>
          </MenuPopover>
        </Menu>
      )
    }
    return (
      <FMenuItem key={i} icon={it.icon} disabled={it.disabled} className={it.danger ? 'menu-danger' : undefined}
                 onClick={() => { onClose(); it.onClick() }}>{it.label}</FMenuItem>
    )
  })
}

/** Context menu (Fluent UI Menu) opened at a viewport point. Render conditionally. */
export function ContextMenu({ x, y, items, onClose }: { x: number; y: number; items: MenuItem[]; onClose: () => void }) {
  const target = {
    getBoundingClientRect: () => ({ x, y, top: y, left: x, bottom: y, right: x, width: 0, height: 0, toJSON: () => ({}) }),
  }
  return (
    <Menu open onOpenChange={(_, d) => { if (!d.open) onClose() }}
          positioning={{ target, position: 'below', align: 'start', offset: 2 }}>
      <MenuPopover onContextMenu={e => e.preventDefault()}>
        <MenuList>{renderItems(items, onClose)}</MenuList>
      </MenuPopover>
    </Menu>
  )
}
