import { useState } from 'react'
import { Button, Field, Input, Radio, RadioGroup, SpinButton, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { CodeView } from '../../../components/code/CodeView'
import { fontFamilyError as fontError } from '../../../state/themePalette'
import { DEFAULT_SETTINGS, setGlobalSettings, type Settings, type ThemeMode } from '../../../state/settings'
import { useSettingField } from '../useSettingField'

const SAMPLE = `// Preview
import { readFile } from 'node:fs/promises'

/** Counts the lines of a file. */
export async function countLines(path: string): Promise<number> {
\tconst text = await readFile(path, 'utf8')
\treturn text.split('\\n').length // 42
}
`

const KEYS: (keyof Settings)[] = ['theme', 'codeFontFamily', 'codeFontSize', 'relativeDates']

/** Settings > Appearance: theme, code font and size, date format (global settings). */
export function AppearancePage() {
  const theme = useSettingField('theme', 'global')
  const family = useSettingField('codeFontFamily', 'global')
  const size = useSettingField('codeFontSize', 'global')
  const rel = useSettingField('relativeDates', 'global')
  // What the user typed while it is not a valid font list; the setting itself only ever holds valid text.
  const [draft, setDraft] = useState<string | null>(null)
  const shown = draft ?? family.value
  const err = draft === null ? '' : fontError(draft)
  return <>
    <Text as="h3" weight="semibold" size={400} block>Theme</Text>
    <Field hint="Same as the system follows the operating system live. If the window does not report a preference, the light theme is used.">
      <RadioGroup value={theme.value} onChange={(_, d) => theme.set(d.value as ThemeMode)}>
        <Radio value="dark" label="Dark" />
        <Radio value="light" label="Light" />
        <Radio value="system" label="Same as the system" />
      </RadioGroup>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Code</Text>
    <div className="settings-row">
      <Field label="Code font" hint="Font names separated by commas; the built-in monospace fonts follow as fallbacks."
             validationState={err ? 'error' : 'none'} validationMessage={err || undefined}>
        <Input value={shown} placeholder="Default (Cascadia Code, Consolas, Menlo, …)"
               onChange={(_, d) => {
                 const v = d.value
                 if (fontError(v)) { setDraft(v); return }
                 setDraft(null); family.set(v)
               }} />
      </Field>
      <Field label="Code font size" hint="Pixels, 9 to 24. Applies to file views, blame, diffs and conflicts.">
        <SpinButton value={size.value} min={9} max={24}
                    onChange={(_, d) => {
                      if (d.value == null && (d.displayValue ?? '').trim() === '') return // field cleared while typing
                      const v = d.value ?? Number(d.displayValue)
                      if (Number.isNaN(v)) return
                      size.set(Math.max(9, Math.min(24, Math.round(v))))
                    }} />
      </Field>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Dates</Text>
    <div className="settings-field">
      <Switch label="Relative dates in the commit list" checked={rel.value} onChange={(_, d) => rel.set(d.checked)} />
    </div>
    <Text size={200} className="muted" block>Off shows the full date and time. Hovering a date always shows it.</Text>

    <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        setDraft(null)
        const patch: Record<string, unknown> = {}
        for (const k of KEYS) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
      }}>Restore defaults</Button>
    </div>
  </>
}
