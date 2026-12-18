import { useTranslation } from 'react-i18next'
import { Badge, Button, Menu, MenuDivider, MenuItem, MenuItemCheckbox, MenuItemRadio, MenuList, MenuPopover, MenuTrigger, ToggleButton, Tooltip } from '@fluentui/react-components'
import {
  AddRegular, DocumentOnePageRegular, MoreHorizontalRegular, SplitVerticalRegular, SubtractRegular,
  TextEditStyleRegular, TextParagraphRegular, TextAddSpaceAfterRegular,
} from '@fluentui/react-icons'
import { DiffWrapToggle } from './DiffView'
import { stepContext, type DiffPrefs } from './diffOptions'
import { useDiffPrefs } from './useDiffPrefs'

const WHITESPACE = [
  { value: '', key: 'diffToolbar.ws.show' },
  { value: 'all', key: 'diffToolbar.ws.all' },
  { value: 'change', key: 'diffToolbar.ws.change' },
  { value: 'eol', key: 'diffToolbar.ws.eol' },
] as const satisfies readonly { value: DiffPrefs['ignoreWhitespace']; key: string }[]
const ALGORITHMS = [
  { value: '', key: 'diffToolbar.algorithm.default' },
  { value: 'myers', key: 'diffToolbar.algorithm.myers' },
  { value: 'minimal', key: 'diffToolbar.algorithm.minimal' },
  { value: 'patience', key: 'diffToolbar.algorithm.patience' },
  { value: 'histogram', key: 'diffToolbar.algorithm.histogram' },
] as const satisfies readonly { value: DiffPrefs['algorithm']; key: string }[]

/** Diff display options shared by every diff (stored in useDiffPrefs). */
export function DiffToolbar({ allowStagingWarning }: { allowStagingWarning?: boolean }) {
  const { t } = useTranslation()
  const [p, set] = useDiffPrefs()
  const toggle = (label: string, icon: React.ReactElement, key: 'fullFile' | 'wordDiff' | 'sideBySide' | 'showNonPrinting') => (
    <Tooltip content={t('diffToolbar.toggleTip', { label, state: p[key] ? t('common.on') : t('common.off') })} relationship="label">
      <ToggleButton size="small" appearance="subtle" icon={icon} checked={p[key]} aria-label={label}
                    onClick={() => set({ [key]: !p[key] })}>{label}</ToggleButton>
    </Tooltip>
  )
  return (
    <div className="diff-toolbar">
      {allowStagingWarning && p.ignoreWhitespace !== '' && (
        <Tooltip content={t('diffToolbar.stagingOffWhitespaceTip')} relationship="description">
          <Badge size="small" appearance="outline" color="warning">{t('diffToolbar.stagingOffWhitespace')}</Badge>
        </Tooltip>
      )}
      {allowStagingWarning && p.treatAsText && (
        <Tooltip content={t('diffToolbar.stagingOffTextTip')} relationship="description">
          <Badge size="small" appearance="outline" color="warning">{t('diffToolbar.stagingOffText')}</Badge>
        </Tooltip>
      )}
      <Menu checkedValues={{ whitespace: [p.ignoreWhitespace] }}
            onCheckedValueChange={(_, d) => set({ ignoreWhitespace: (d.checkedItems[0] ?? '') as DiffPrefs['ignoreWhitespace'] })}>
        <MenuTrigger disableButtonEnhancement>
          <Button size="small" appearance="subtle" icon={<TextAddSpaceAfterRegular />}>{t('diffToolbar.whitespace')}</Button>
        </MenuTrigger>
        <MenuPopover><MenuList>
          {WHITESPACE.map(w => <MenuItemRadio key={w.value} name="whitespace" value={w.value}>{t(w.key)}</MenuItemRadio>)}
        </MenuList></MenuPopover>
      </Menu>
      <Tooltip content={t('diffToolbar.fewerContext')} relationship="label">
        <Button size="small" appearance="subtle" icon={<SubtractRegular />} aria-label={t('diffToolbar.fewerContext')}
                onClick={() => set({ context: stepContext(p.context, -1) })} />
      </Tooltip>
      <Tooltip content={p.context === 0 ? t('diffToolbar.contextDefaultTip') : t('diffToolbar.contextTip', { count: p.context })} relationship="description">
        <span className="diff-toolbar-label">{t('diffToolbar.contextLabel', { value: p.context === 0 ? t('diffToolbar.contextDefault') : p.context })}</span>
      </Tooltip>
      <Tooltip content={t('diffToolbar.moreContext')} relationship="label">
        <Button size="small" appearance="subtle" icon={<AddRegular />} aria-label={t('diffToolbar.moreContext')}
                onClick={() => set({ context: stepContext(p.context, 1) })} />
      </Tooltip>
      {toggle(t('diffToolbar.fullFile'), <DocumentOnePageRegular />, 'fullFile')}
      {toggle(t('diffToolbar.wordDiff'), <TextEditStyleRegular />, 'wordDiff')}
      {toggle(t('diffToolbar.sideBySide'), <SplitVerticalRegular />, 'sideBySide')}
      {toggle(t('diffToolbar.showNonPrinting'), <TextParagraphRegular />, 'showNonPrinting')}
      <Menu checkedValues={{ more: [...(p.treatAsText ? ['text'] : []), ...(p.submoduleLog ? ['sublog'] : [])] }}
            onCheckedValueChange={(_, d) => set({ treatAsText: d.checkedItems.includes('text'), submoduleLog: d.checkedItems.includes('sublog') })}>
        <MenuTrigger disableButtonEnhancement>
          <Tooltip content={t('diffToolbar.moreOptions')} relationship="label">
            <Button size="small" appearance="subtle" icon={<MoreHorizontalRegular />} aria-label={t('diffToolbar.moreOptions')} />
          </Tooltip>
        </MenuTrigger>
        <MenuPopover><MenuList>
          <MenuItemCheckbox name="more" value="text">{t('diffToolbar.treatAsText')}</MenuItemCheckbox>
          <MenuItemCheckbox name="more" value="sublog">{t('diffToolbar.submoduleLog')}</MenuItemCheckbox>
          <MenuDivider />
          <Menu checkedValues={{ algorithm: [p.algorithm] }}
                onCheckedValueChange={(_, d) => set({ algorithm: (d.checkedItems[0] ?? '') as DiffPrefs['algorithm'] })}>
            <MenuTrigger disableButtonEnhancement><MenuItem>{t('diffToolbar.diffAlgorithm')}</MenuItem></MenuTrigger>
            <MenuPopover><MenuList>
              {ALGORITHMS.map(a => <MenuItemRadio key={a.value} name="algorithm" value={a.value}>{t(a.key)}</MenuItemRadio>)}
            </MenuList></MenuPopover>
          </Menu>
        </MenuList></MenuPopover>
      </Menu>
      <DiffWrapToggle />
    </div>
  )
}
