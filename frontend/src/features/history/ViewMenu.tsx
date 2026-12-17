import { useState } from 'react'
import { Button, Menu, MenuList, MenuPopover, MenuTrigger } from '@fluentui/react-components'
import { EyeRegular } from '@fluentui/react-icons'
import { renderItems, SEP, type MenuItem } from '../../components/ContextMenu'
import { setSettings, useSettings } from '../../state/settings'
import type { LogOrder } from '../../api'

const ORDERS: { label: string; value: LogOrder }[] = [
  { label: 'Date (default)', value: '' },
  { label: 'Author date', value: 'author-date' },
  { label: 'Topological', value: 'topo' },
  { label: 'Git default', value: 'default' },
]

/** Graph "View" menu: ref visibility toggles, parent simplification and sort order (persisted in settings). */
export function ViewMenu() {
  const s = useSettings()
  const [open, setOpen] = useState(false)
  const items: MenuItem[] = [
    { label: 'Show remote branches', checked: s.graphShowRemotes, onClick: () => setSettings({ graphShowRemotes: !s.graphShowRemotes }) },
    { label: 'Show tags', checked: s.graphShowTags, onClick: () => setSettings({ graphShowTags: !s.graphShowTags }) },
    { label: 'Show stashes', checked: s.graphShowStashes, onClick: () => setSettings({ graphShowStashes: !s.graphShowStashes }) },
    { label: 'Show reflog (unreachable commits in gray)', checked: s.graphShowReflog, onClick: () => setSettings({ graphShowReflog: !s.graphShowReflog }) },
    { label: 'Show git notes', checked: s.graphShowNotes, onClick: () => setSettings({ graphShowNotes: !s.graphShowNotes }) },
    SEP,
    { label: 'First parent only', checked: s.graphFirstParent, onClick: () => setSettings({ graphFirstParent: !s.graphFirstParent }) },
    { label: 'Simplify by decoration', checked: s.graphSimplifyByDecoration, onClick: () => setSettings({ graphSimplifyByDecoration: !s.graphSimplifyByDecoration }) },
    SEP,
    {
      label: 'Sort', onClick: () => {},
      children: ORDERS.map(o => ({ label: o.label, checked: s.graphOrder === o.value, onClick: () => setSettings({ graphOrder: o.value }) })),
    },
    SEP,
    { label: 'Highlight my commits', checked: s.graphHighlightOwn, onClick: () => setSettings({ graphHighlightOwn: !s.graphHighlightOwn }) },
    { label: 'Gray out non-relatives of the selected commit', checked: s.graphGrayNonRelatives, onClick: () => setSettings({ graphGrayNonRelatives: !s.graphGrayNonRelatives }) },
  ]
  return (
    <Menu open={open} onOpenChange={(_, d) => setOpen(d.open)}>
      <MenuTrigger disableButtonEnhancement>
        <Button size="small" appearance="subtle" icon={<EyeRegular />}>View</Button>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>{renderItems(items, () => setOpen(false))}</MenuList>
      </MenuPopover>
    </Menu>
  )
}
