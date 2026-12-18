import type { ReactElement } from 'react'
import { Menu, MenuDivider, MenuItem as FMenuItem, MenuList, MenuPopover, MenuTrigger } from '@fluentui/react-components'
import { CheckmarkRegular } from '@fluentui/react-icons'

export interface MenuItem {
  label: string; onClick: () => void; danger?: boolean; sep?: boolean; disabled?: boolean; icon?: ReactElement
  /** When set, the item opens a submenu with these items (onClick is ignored). */
  children?: MenuItem[]
  /** Keyboard shortcut shown at the right edge (display only). */
  shortcut?: string
  /** Default action of the menu, shown in bold (Git Extensions style). */
  bold?: boolean
  /** Toggle item: shows a check mark in place of the icon when on. */
  checked?: boolean
}

export const SEP: MenuItem = { label: '', sep: true, onClick: () => {} }

/** Drops leading, trailing and doubled separators (left over from hidden items). */
function tidy(items: MenuItem[]): MenuItem[] {
  const out: MenuItem[] = []
  for (const it of items) {
    if (it.sep && (out.length === 0 || out[out.length - 1].sep)) continue
    out.push(it)
  }
  while (out.length && out[out.length - 1].sep) out.pop()
  return out
}

export function renderItems(items: MenuItem[], onClose: () => void) {
  return tidy(items).map((it, i) => {
    if (it.sep) return <MenuDivider key={i} />
    const icon = it.checked ? <CheckmarkRegular /> : it.icon
    const style = it.bold ? { fontWeight: 600 } : undefined
    if (it.children) {
      return (
        <Menu key={i}>
          <MenuTrigger disableButtonEnhancement>
            <FMenuItem icon={icon} disabled={it.disabled} style={style}>{it.label}</FMenuItem>
          </MenuTrigger>
          <MenuPopover onContextMenu={e => e.preventDefault()}>
            <MenuList>{renderItems(it.children, onClose)}</MenuList>
          </MenuPopover>
        </Menu>
      )
    }
    return (
      <FMenuItem key={i} icon={icon} disabled={it.disabled} style={style} secondaryContent={it.shortcut}
                 className={it.danger ? 'menu-danger' : undefined}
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
