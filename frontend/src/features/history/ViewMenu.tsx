import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Menu, MenuList, MenuPopover, MenuTrigger } from '@fluentui/react-components'
import { EyeRegular } from '@fluentui/react-icons'
import { renderItems, SEP, type MenuItem } from '../../components/ContextMenu'
import { setSettings, useSettings } from '../../state/settings'
import type { LogOrder } from '../../api'

const ORDERS: { name: 'commitDate' | 'authorDate' | 'topological' | 'gitDefault'; value: LogOrder }[] = [
  { name: 'commitDate', value: '' },
  { name: 'authorDate', value: 'author-date' },
  { name: 'topological', value: 'topo' },
  { name: 'gitDefault', value: 'default' },
]

/** Graph "View" menu: ref visibility toggles, parent simplification and sort order (persisted in settings). */
export function ViewMenu() {
  const { t } = useTranslation()
  const s = useSettings()
  const [open, setOpen] = useState(false)
  const items: MenuItem[] = [
    { label: t('history.view.remoteBranches'), checked: s.graphShowRemotes, onClick: () => setSettings({ graphShowRemotes: !s.graphShowRemotes }) },
    { label: t('history.view.tags'), checked: s.graphShowTags, onClick: () => setSettings({ graphShowTags: !s.graphShowTags }) },
    { label: t('history.view.stashes'), checked: s.graphShowStashes, onClick: () => setSettings({ graphShowStashes: !s.graphShowStashes }) },
    { label: t('history.view.reflog'), checked: s.graphShowReflog, onClick: () => setSettings({ graphShowReflog: !s.graphShowReflog }) },
    { label: t('history.view.notes'), checked: s.graphShowNotes, onClick: () => setSettings({ graphShowNotes: !s.graphShowNotes }) },
    SEP,
    { label: t('history.view.firstParent'), checked: s.graphFirstParent, onClick: () => setSettings({ graphFirstParent: !s.graphFirstParent }) },
    { label: t('history.view.simplifyDecoration'), checked: s.graphSimplifyByDecoration, onClick: () => setSettings({ graphSimplifyByDecoration: !s.graphSimplifyByDecoration }) },
    SEP,
    {
      label: t('history.view.sort'), onClick: () => {},
      children: ORDERS.map(o => ({ label: t(`history.view.order.${o.name}`), checked: s.graphOrder === o.value, onClick: () => setSettings({ graphOrder: o.value }) })),
    },
    SEP,
    { label: t('history.view.highlightOwn'), checked: s.graphHighlightOwn, onClick: () => setSettings({ graphHighlightOwn: !s.graphHighlightOwn }) },
    { label: t('history.view.grayNonRelatives'), checked: s.graphGrayNonRelatives, onClick: () => setSettings({ graphGrayNonRelatives: !s.graphGrayNonRelatives }) },
  ]
  return (
    <Menu open={open} onOpenChange={(_, d) => setOpen(d.open)}>
      <MenuTrigger disableButtonEnhancement>
        <Button size="small" appearance="subtle" icon={<EyeRegular />}>{t('history.view.button')}</Button>
      </MenuTrigger>
      <MenuPopover>
        <MenuList>{renderItems(items, () => setOpen(false))}</MenuList>
      </MenuPopover>
    </Menu>
  )
}
