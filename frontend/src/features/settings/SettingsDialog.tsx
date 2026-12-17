import { useState } from 'react'
import { Button, Dropdown, Field, Option, SpinButton, Switch, Tab, TabList, Text } from '@fluentui/react-components'
import { ArrowResetRegular, CodeRegular, EditRegular, CloudRegular, InfoRegular, KeyboardRegular, KeyRegular } from '@fluentui/react-icons'
import { Dialog } from '../../components/Dialog'
import { CodeView } from '../../components/code/CodeView'
import { useDiffWrap } from '../../components/DiffView'
import { BG_FETCH_MINUTES, DEFAULT_SETTINGS, setSettings, useSettings } from '../../state/settings'
import { ShortcutsList } from './ShortcutsList'
import { AboutPanel } from '../about/AboutDialog'
import { SavedPassphrasesPanel } from '../askpass/SavedPassphrases'
import './settings.css'

export type SettingsPage = 'code' | 'commit' | 'remote' | 'shortcuts' | 'ssh' | 'about'

const SAMPLE = `// Preview
import { readFile } from 'node:fs/promises'

/** Counts the lines of a file. */
export async function countLines(path: string): Promise<number> {
\tconst text = await readFile(path, 'utf8')
\treturn text.split('\\n').length // 42
}
`

const bgLabel = (m: number) => (m === 0 ? 'Off' : `Every ${m} minutes`)

/** Settings (Ctrl+,): code display, keyboard shortcuts (F1), remembered SSH passphrases and About. */
export function SettingsDialog({ onClose, initialPage = 'code' }: { onClose: () => void; initialPage?: SettingsPage }) {
  const s = useSettings()
  const [wrap, setWrap] = useDiffWrap()
  const [page, setPage] = useState<SettingsPage>(initialPage)
  const num = (v: number | null | undefined, min: number, max: number, fallback: number) =>
    v == null || Number.isNaN(v) ? fallback : Math.max(min, Math.min(max, Math.round(v)))

  return (
    <Dialog title="Settings" xwide onClose={onClose} actions={<Button appearance="primary" onClick={onClose}>Close</Button>}>
      <div className="settings">
        <TabList vertical size="small" selectedValue={page} onTabSelect={(_, d) => setPage(d.value as SettingsPage)} className="settings-nav">
          <Tab value="code" icon={<CodeRegular />}>Code &amp; diff</Tab>
          <Tab value="commit" icon={<EditRegular />}>Commit dialog</Tab>
          <Tab value="remote" icon={<CloudRegular />}>Remote</Tab>
          <Tab value="shortcuts" icon={<KeyboardRegular />}>Keyboard shortcuts</Tab>
          <Tab value="ssh" icon={<KeyRegular />}>SSH passphrases</Tab>
          <Tab value="about" icon={<InfoRegular />}>About</Tab>
        </TabList>
        <div className="settings-page">
          {page === 'code' ? <>
            <Text as="h3" weight="semibold" size={400} block>Syntax highlighting</Text>
            <Switch label="Highlight code in file views (File tree, file history, blame)" checked={s.highlight}
                    onChange={(_, d) => setSettings({ highlight: d.checked })} />
            <Switch label="Highlight code in diffs" checked={s.highlightDiff} disabled={!s.highlight}
                    onChange={(_, d) => setSettings({ highlightDiff: d.checked })} />
            <div className="settings-row">
              <Field label="Highlight files up to (lines)" hint="Longer files are shown as plain text.">
                <SpinButton value={s.highlightMaxLines} min={1000} max={1_000_000} step={10_000} disabled={!s.highlight}
                            onChange={(_, d) => setSettings({ highlightMaxLines: num(d.value ?? Number(d.displayValue), 1000, 1_000_000, s.highlightMaxLines) })} />
              </Field>
              <Field label="Skip files with a line longer than (characters)" hint="Minified code is shown as plain text.">
                <SpinButton value={s.highlightMaxLineLength} min={200} max={100_000} step={1000} disabled={!s.highlight}
                            onChange={(_, d) => setSettings({ highlightMaxLineLength: num(d.value ?? Number(d.displayValue), 200, 100_000, s.highlightMaxLineLength) })} />
              </Field>
            </div>
            <Text size={200} className="muted" block>
              Long files stay responsive: only the lines on screen are drawn, and files over 1,500 lines are highlighted
              in the background (the lines on screen first).
            </Text>

            <Text as="h3" weight="semibold" size={400} block className="settings-h">Display</Text>
            <div className="settings-row">
              <Field label="Tab width">
                <SpinButton value={s.tabSize} min={1} max={16}
                            onChange={(_, d) => setSettings({ tabSize: num(d.value ?? Number(d.displayValue), 1, 16, s.tabSize) })} />
              </Field>
              <Field label="Vertical ruler at column (0 = off)" hint="Drawn in diffs.">
                <SpinButton value={s.diffRulerColumn} min={0} max={300}
                            onChange={(_, d) => setSettings({ diffRulerColumn: num(d.value ?? Number(d.displayValue), 0, 300, s.diffRulerColumn) })} />
              </Field>
            </div>
            <Switch label="Wrap long lines (file views, blame, diffs, conflicts)" checked={wrap} onChange={(_, d) => setWrap(d.checked)} />

            <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
            <div>
              <Button icon={<ArrowResetRegular />} onClick={() => setSettings(DEFAULT_SETTINGS)}>Restore defaults</Button>
            </div>
          </> : page === 'commit' ? <>
            <Text as="h3" weight="semibold" size={400} block>Commit message</Text>
            <div className="settings-row">
              <Field label="Maximum line length">
                <SpinButton value={s.commitLineLength} min={50} max={200}
                            onChange={(_, d) => setSettings({ commitLineLength: num(d.value ?? Number(d.displayValue), 50, 200, s.commitLineLength) })} />
              </Field>
            </div>
            <Switch label="Show a vertical guide at the maximum line length" checked={s.commitShowGuide}
                    onChange={(_, d) => setSettings({ commitShowGuide: d.checked })} />
            <Switch label="Warn when the second line is not empty" checked={s.commitWarnSecondLine}
                    onChange={(_, d) => setSettings({ commitWarnSecondLine: d.checked })} />
            <Switch label="Wrap long body lines when committing" checked={s.commitAutoWrap}
                    onChange={(_, d) => setSettings({ commitAutoWrap: d.checked })} />
          </> : page === 'remote' ? <>
            <Text as="h3" weight="semibold" size={400} block>Background fetch</Text>
            <Field label="Fetch in the background">
              <Dropdown value={bgLabel(s.backgroundFetchMinutes)} selectedOptions={[String(s.backgroundFetchMinutes)]}
                        onOptionSelect={(_, d) => d.optionValue != null && setSettings({ backgroundFetchMinutes: Number(d.optionValue) })}>
                {BG_FETCH_MINUTES.map(m => <Option key={m} value={String(m)}>{bgLabel(m)}</Option>)}
              </Dropdown>
            </Field>
            <Switch label="Prune deleted remote branches" checked={s.backgroundFetchPrune} disabled={s.backgroundFetchMinutes === 0}
                    onChange={(_, d) => setSettings({ backgroundFetchPrune: d.checked })} />
            <Text size={200} className="muted" block>
              Background fetches never ask for passwords; remembered SSH passphrases are used. A remote that needs a password makes the fetch fail; the error is shown on the Fetch button.
            </Text>
            <Text as="h3" weight="semibold" size={400} block>Submodules</Text>
            <Switch label="Update submodules after checkout and pull" checked={s.updateSubmodulesOnCheckout}
                    onChange={(_, d) => setSettings({ updateSubmodulesOnCheckout: d.checked })} />
            <Text size={200} className="muted" block>
              After a checkout or pull, runs git submodule update --recursive (no --init) for initialized submodules whose recorded commit changed during that operation. Submodules you moved yourself are left alone; nested submodules inside an updated one are updated too.
            </Text>
          </> : page === 'shortcuts' ? <ShortcutsList />
            : page === 'ssh' ? <><Text as="h3" weight="semibold" size={400} block>Remembered SSH passphrases</Text><SavedPassphrasesPanel /></>
            : <AboutPanel />}
        </div>
      </div>
    </Dialog>
  )
}
