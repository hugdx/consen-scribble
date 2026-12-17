import { Badge, Button, Menu, MenuDivider, MenuItem, MenuItemCheckbox, MenuItemRadio, MenuList, MenuPopover, MenuTrigger, ToggleButton, Tooltip } from '@fluentui/react-components'
import {
  AddRegular, DocumentOnePageRegular, MoreHorizontalRegular, SplitVerticalRegular, SubtractRegular,
  TextEditStyleRegular, TextParagraphRegular, TextAddSpaceAfterRegular,
} from '@fluentui/react-icons'
import { DiffWrapToggle } from './DiffView'
import { stepContext, type DiffPrefs } from './diffOptions'
import { useDiffPrefs } from './useDiffPrefs'

const WHITESPACE: { value: DiffPrefs['ignoreWhitespace']; label: string }[] = [
  { value: '', label: 'Show all' },
  { value: 'all', label: 'Ignore all whitespace (-w)' },
  { value: 'change', label: 'Ignore whitespace changes (-b)' },
  { value: 'eol', label: 'Ignore whitespace at end of line' },
]
const ALGORITHMS: { value: DiffPrefs['algorithm']; label: string }[] = [
  { value: '', label: 'Default' },
  { value: 'myers', label: 'Myers' },
  { value: 'minimal', label: 'Minimal' },
  { value: 'patience', label: 'Patience' },
  { value: 'histogram', label: 'Histogram' },
]

/** Diff display options shared by every diff (stored in useDiffPrefs). */
export function DiffToolbar({ allowStagingWarning }: { allowStagingWarning?: boolean }) {
  const [p, set] = useDiffPrefs()
  const toggle = (label: string, icon: React.ReactElement, key: 'fullFile' | 'wordDiff' | 'sideBySide' | 'showNonPrinting') => (
    <Tooltip content={`${label}: ${p[key] ? 'on' : 'off'}`} relationship="label">
      <ToggleButton size="small" appearance="subtle" icon={icon} checked={p[key]} aria-label={label}
                    onClick={() => set({ [key]: !p[key] })}>{label}</ToggleButton>
    </Tooltip>
  )
  return (
    <div className="diff-toolbar">
      {allowStagingWarning && p.ignoreWhitespace !== '' && (
        <Tooltip content="Hunk and line staging need the exact diff; set Whitespace to Show all" relationship="description">
          <Badge size="small" appearance="outline" color="warning">Staging off: whitespace ignored</Badge>
        </Tooltip>
      )}
      {allowStagingWarning && p.treatAsText && (
        <Tooltip content="Hunk and line staging need the exact diff; turn off Treat as text" relationship="description">
          <Badge size="small" appearance="outline" color="warning">Staging off: treat as text</Badge>
        </Tooltip>
      )}
      <Menu checkedValues={{ whitespace: [p.ignoreWhitespace] }}
            onCheckedValueChange={(_, d) => set({ ignoreWhitespace: (d.checkedItems[0] ?? '') as DiffPrefs['ignoreWhitespace'] })}>
        <MenuTrigger disableButtonEnhancement>
          <Button size="small" appearance="subtle" icon={<TextAddSpaceAfterRegular />}>Whitespace</Button>
        </MenuTrigger>
        <MenuPopover><MenuList>
          {WHITESPACE.map(w => <MenuItemRadio key={w.value} name="whitespace" value={w.value}>{w.label}</MenuItemRadio>)}
        </MenuList></MenuPopover>
      </Menu>
      <Tooltip content="Fewer context lines" relationship="label">
        <Button size="small" appearance="subtle" icon={<SubtractRegular />} aria-label="Fewer context lines"
                onClick={() => set({ context: stepContext(p.context, -1) })} />
      </Tooltip>
      <Tooltip content={p.context === 0 ? 'Context lines: git default (3)' : `Context lines: ${p.context}`} relationship="description">
        <span className="diff-toolbar-label">Context: {p.context === 0 ? 'default' : p.context}</span>
      </Tooltip>
      <Tooltip content="More context lines" relationship="label">
        <Button size="small" appearance="subtle" icon={<AddRegular />} aria-label="More context lines"
                onClick={() => set({ context: stepContext(p.context, 1) })} />
      </Tooltip>
      {toggle('Full file', <DocumentOnePageRegular />, 'fullFile')}
      {toggle('Word diff', <TextEditStyleRegular />, 'wordDiff')}
      {toggle('Side by side', <SplitVerticalRegular />, 'sideBySide')}
      {toggle('Show non-printing', <TextParagraphRegular />, 'showNonPrinting')}
      <Menu checkedValues={{ more: [...(p.treatAsText ? ['text'] : []), ...(p.submoduleLog ? ['sublog'] : [])] }}
            onCheckedValueChange={(_, d) => set({ treatAsText: d.checkedItems.includes('text'), submoduleLog: d.checkedItems.includes('sublog') })}>
        <MenuTrigger disableButtonEnhancement>
          <Tooltip content="More diff options" relationship="label">
            <Button size="small" appearance="subtle" icon={<MoreHorizontalRegular />} aria-label="More diff options" />
          </Tooltip>
        </MenuTrigger>
        <MenuPopover><MenuList>
          <MenuItemCheckbox name="more" value="text">Treat all files as text</MenuItemCheckbox>
          <MenuItemCheckbox name="more" value="sublog">Show submodule commit log</MenuItemCheckbox>
          <MenuDivider />
          <Menu checkedValues={{ algorithm: [p.algorithm] }}
                onCheckedValueChange={(_, d) => set({ algorithm: (d.checkedItems[0] ?? '') as DiffPrefs['algorithm'] })}>
            <MenuTrigger disableButtonEnhancement><MenuItem>Diff algorithm</MenuItem></MenuTrigger>
            <MenuPopover><MenuList>
              {ALGORITHMS.map(a => <MenuItemRadio key={a.value} name="algorithm" value={a.value}>{a.label}</MenuItemRadio>)}
            </MenuList></MenuPopover>
          </Menu>
        </MenuList></MenuPopover>
      </Menu>
      <DiffWrapToggle />
    </div>
  )
}
