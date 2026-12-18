import { useState } from 'react'
import { useTranslation } from 'react-i18next'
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
  const { t } = useTranslation()
  return (
    <Toolbar size="small" className={`file-view-bar ${className ?? ''}`} checkedValues={{ view: [value] }}
             onCheckedValueChange={(_, d) => d.name === 'view' && d.checkedItems[0] && onChange(d.checkedItems[0] as FileView)}>
      <Text size={200} className="muted">{t('fileView.showAs')}</Text>
      <ToolbarRadioGroup>
        <Tooltip content={t('fileView.flat')} relationship="label">
          <ToolbarRadioButton name="view" value="flat" appearance="subtle" icon={<TextBulletListLtrRegular />} />
        </Tooltip>
        <Tooltip content={t('fileView.tree')} relationship="label">
          <ToolbarRadioButton name="view" value="tree" appearance="subtle" icon={<TextBulletListTreeRegular />} />
        </Tooltip>
      </ToolbarRadioGroup>
    </Toolbar>
  )
}
