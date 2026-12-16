import { useState } from 'react'
import { Text, Toolbar, ToolbarRadioButton, ToolbarRadioGroup, Tooltip } from '@fluentui/react-components'
import { TextBulletListLtrRegular, TextBulletListTreeRegular } from '@fluentui/react-icons'

export type FileView = 'flat' | 'tree'

/** Flat/tree preference persisted in localStorage under `key`. */
export function useFileView(key: string): [FileView, (v: FileView) => void] {
  const [view, setView] = useState<FileView>(() => localStorage.getItem(key) === 'tree' ? 'tree' : 'flat')
  return [view, v => { setView(v); localStorage.setItem(key, v) }]
}

/** "Show files as: [flat] [tree]" bar shown above a file list. */
export function FileViewToggle({ value, onChange, className }: {
  value: FileView; onChange: (v: FileView) => void; className?: string
}) {
  return (
    <Toolbar size="small" className={`file-view-bar ${className ?? ''}`} checkedValues={{ view: [value] }}
             onCheckedValueChange={(_, d) => d.name === 'view' && d.checkedItems[0] && onChange(d.checkedItems[0] as FileView)}>
      <Text size={200} className="muted">Show files as</Text>
      <ToolbarRadioGroup>
        <Tooltip content="Flat list" relationship="label">
          <ToolbarRadioButton name="view" value="flat" appearance="subtle" icon={<TextBulletListLtrRegular />} />
        </Tooltip>
        <Tooltip content="Group by folder (tree)" relationship="label">
          <ToolbarRadioButton name="view" value="tree" appearance="subtle" icon={<TextBulletListTreeRegular />} />
        </Tooltip>
      </ToolbarRadioGroup>
    </Toolbar>
  )
}
