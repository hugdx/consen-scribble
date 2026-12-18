import { useState, type ReactElement, type ReactNode } from 'react'
import { Button, Dropdown, Field, Option, SpinButton, Switch, Tab, TabList, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { ArrowResetRegular, BranchForkRegular, CheckmarkCircleRegular, PaintBrushRegular, CodeRegular, EditRegular, CloudRegular, GlobeRegular, PlugConnectedRegular, InfoRegular, KeyboardRegular, PlayRegular, KeyRegular, PersonRegular, WrenchRegular, LinkRegular, BuildingRegular, WindowConsoleRegular } from '@fluentui/react-icons'
import { Dialog } from '../../components/Dialog'
import { CodeView } from '../../components/code/CodeView'
import { useDiffWrap } from '../../components/DiffView'
import {
  BG_FETCH_MINUTES, DEFAULT_SETTINGS, REPO_KEYS, clearRepoSettings, setGlobalSettings, useSettingsLayers, type Settings,
} from '../../state/settings'
import { useSettingField, type Scope } from './useSettingField'
import { ShortcutsList } from './ShortcutsList'
import { ConfirmationsPage } from './pages/ConfirmationsPage'
import { AppearancePage } from './pages/AppearancePage'
import { GraphPage } from './pages/GraphPage'
import { GitConfigPage } from './pages/GitConfigPage'
import { ProxyPage } from './pages/ProxyPage'
import { HostingPage } from './pages/HostingPage'
import { RevisionLinksPage } from './pages/RevisionLinksPage'
import { BuildServerPage } from './pages/BuildServerPage'
import { AdvancedPage } from './pages/AdvancedPage'
import { ConsolePage } from './pages/ConsolePage'
import { SettingsBusyContext, SettingsDirtyContext, SettingsNavContext } from './settingsBusy'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ScriptsPage } from '../scripts/ScriptsPage'
import { AboutPanel } from '../about/AboutDialog'
import { SavedPassphrasesPanel } from '../askpass/SavedPassphrases'
import './settings.css'

export type { Scope }
export type SettingsPage = 'appearance' | 'graph' | 'code' | 'commit' | 'remote' | 'confirmations' | 'shortcuts' | 'scripts' | 'console'
  | 'hosting' | 'buildServer' | 'revisionLinks' | 'gitconfig' | 'proxy' | 'ssh' | 'advanced' | 'about'

export { SettingsNavContext }

interface PageDef { id: SettingsPage; label: string; /** A translated label (the English `label` is the fallback of the pages not extracted yet). */ labelKey?: 'settings.nav.console'; icon: ReactElement; scoped?: boolean; render: (scope: Scope) => ReactNode }

type KeysOf<T> = { [K in keyof Settings]: Settings[K] extends T ? K : never }[keyof Settings]

const SAMPLE = `// Preview
import { readFile } from 'node:fs/promises'

/** Counts the lines of a file. */
export async function countLines(path: string): Promise<number> {
\tconst text = await readFile(path, 'utf8')
\treturn text.split('\\n').length // 42
}
`

const MOVE_OPTIONS = ['Off', 'Within the file (-M)', 'From files changed in the same commit (-C)', 'From any commit (-C -C -C)']
const bgLabel = (m: number) => (m === 0 ? 'Off' : `Every ${m} minutes`)
const clampInt = (v: number | null | undefined, min: number, max: number, fallback: number) =>
  v == null || Number.isNaN(v) ? fallback : Math.max(min, Math.min(max, Math.round(v)))

/** "Reset to global" for an overridden field, or the reason a field cannot be edited in repository scope. */
function ScopeNote({ scope, f }: { scope: Scope; f: { overridden: boolean; reset: () => void; disabled: boolean } }) {
  if (f.overridden) return <Button size="small" appearance="subtle" onClick={f.reset}>Reset to global</Button>
  if (scope === 'repo' && f.disabled) return <Text size={200} className="muted">Applies to all repositories</Text>
  return null
}

function BoolField({ k, scope, label, off }: { k: KeysOf<boolean>; scope: Scope; label: string; off?: boolean }) {
  const f = useSettingField(k, scope)
  return (
    <div className="settings-field">
      <Switch label={label} checked={f.value as boolean} disabled={f.disabled || off}
              onChange={(_, d) => f.set(d.checked as never)} />
      <ScopeNote scope={scope} f={f} />
    </div>
  )
}

function NumField({ k, scope, label, hint, min, max, step, off }: {
  k: 'highlightMaxLines' | 'highlightMaxLineLength' | 'tabSize' | 'diffRulerColumn' | 'commitLineLength'
  scope: Scope; label: string; hint?: string; min: number; max: number; step?: number; off?: boolean
}) {
  const f = useSettingField(k, scope)
  const hintText = scope === 'repo' && f.disabled ? 'Applies to all repositories' : hint
  return (
    <Field label={label} hint={hintText}>
      <SpinButton value={f.value} min={min} max={max} step={step} disabled={f.disabled || off}
                  onChange={(_, d) => f.set(clampInt(d.value ?? Number(d.displayValue), min, max, f.value))} />
      {f.overridden && <ScopeNote scope={scope} f={f} />}
    </Field>
  )
}

/** Restore defaults for the keys a page shows: global scope sets them, repository scope clears the overrides. */
function RestoreDefaults({ scope, keys, extra }: { scope: Scope; keys: readonly (keyof Settings)[]; extra?: () => void }) {
  const { root } = useSettingsLayers()
  const repoScope = scope === 'repo' && !!root
  return (
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        if (repoScope) { clearRepoSettings(keys.filter(k => REPO_KEYS.includes(k))); return }
        const patch: Record<string, unknown> = {}
        for (const k of keys) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
        extra?.()
      }}>Restore defaults</Button>
    </div>
  )
}

const CODE_KEYS: (keyof Settings)[] = [
  'highlight', 'highlightDiff', 'highlightMaxLines', 'highlightMaxLineLength', 'tabSize', 'diffRulerColumn',
  'blameIgnoreWhitespace', 'blameDetectMoves', 'fileHistoryFollow', 'fileHistoryExactRenames',
]

function CodePage({ scope }: { scope: Scope }) {
  const hl = useSettingField('highlight', scope)
  const moves = useSettingField('blameDetectMoves', scope)
  const [wrap, setWrap] = useDiffWrap()
  return <>
    <Text as="h3" weight="semibold" size={400} block>Syntax highlighting</Text>
    <BoolField k="highlight" scope={scope} label="Highlight code in file views (File tree, file history, blame)" />
    <BoolField k="highlightDiff" scope={scope} label="Highlight code in diffs" off={!hl.value} />
    <div className="settings-row">
      <NumField k="highlightMaxLines" scope={scope} label="Highlight files up to (lines)" hint="Longer files are shown as plain text."
                min={1000} max={1_000_000} step={10_000} off={!hl.value} />
      <NumField k="highlightMaxLineLength" scope={scope} label="Skip files with a line longer than (characters)" hint="Minified code is shown as plain text."
                min={200} max={100_000} step={1000} off={!hl.value} />
    </div>
    <Text size={200} className="muted" block>
      Long files stay responsive: only the lines on screen are drawn, and files over 1,500 lines are highlighted
      in the background (the lines on screen first).
    </Text>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Display</Text>
    <div className="settings-row">
      <NumField k="tabSize" scope={scope} label="Tab width" min={1} max={16} />
      <NumField k="diffRulerColumn" scope={scope} label="Vertical ruler at column (0 = off)" hint="Drawn in diffs." min={0} max={300} />
    </div>
    <div className="settings-field">
      <Switch label="Wrap long lines (file views, blame, diffs, conflicts)" checked={wrap} disabled={scope === 'repo'}
              onChange={(_, d) => setWrap(d.checked)} />
      {scope === 'repo' && <Text size={200} className="muted">Applies to all repositories</Text>}
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Blame</Text>
    <BoolField k="blameIgnoreWhitespace" scope={scope} label="Ignore whitespace changes" />
    <Field label="Detect moved or copied lines" hint={scope === 'repo' && moves.disabled ? 'Applies to all repositories' : undefined}>
      <Dropdown value={MOVE_OPTIONS[moves.value]} selectedOptions={[String(moves.value)]} disabled={moves.disabled}
                onOptionSelect={(_, d) => d.optionValue != null && moves.set(Number(d.optionValue) as 0 | 1 | 2 | 3)}>
        {MOVE_OPTIONS.map((label, i) => <Option key={i} value={String(i)}>{label}</Option>)}
      </Dropdown>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">File history</Text>
    <BoolField k="fileHistoryFollow" scope={scope} label="Follow renames" />
    <BoolField k="fileHistoryExactRenames" scope={scope} label="Follow only exact (100%) renames" />

    <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
    <RestoreDefaults scope={scope} keys={CODE_KEYS} extra={() => setWrap(false)} />
  </>
}

const COMMIT_KEYS: (keyof Settings)[] = [
  'commitLineLength', 'commitShowGuide', 'commitWarnSecondLine', 'commitAutoWrap', 'commitShowUntracked', 'commitShowIgnored',
]

function CommitPage({ scope }: { scope: Scope }) {
  return <>
    <Text as="h3" weight="semibold" size={400} block>Commit message</Text>
    <div className="settings-row">
      <NumField k="commitLineLength" scope={scope} label="Maximum line length" min={50} max={200} />
    </div>
    <BoolField k="commitShowGuide" scope={scope} label="Show a vertical guide at the maximum line length" />
    <BoolField k="commitWarnSecondLine" scope={scope} label="Warn when the second line is not empty" />
    <BoolField k="commitAutoWrap" scope={scope} label="Wrap long body lines when committing" />
    <Text as="h3" weight="semibold" size={400} block className="settings-h">Changed files</Text>
    <BoolField k="commitShowUntracked" scope={scope} label="Show untracked files" />
    <BoolField k="commitShowIgnored" scope={scope} label="Show ignored files" />
    <RestoreDefaults scope={scope} keys={COMMIT_KEYS} />
  </>
}

const REMOTE_KEYS: (keyof Settings)[] = ['backgroundFetchMinutes', 'backgroundFetchPrune', 'updateSubmodulesOnCheckout']

function RemotePage({ scope }: { scope: Scope }) {
  const bg = useSettingField('backgroundFetchMinutes', scope)
  return <>
    <Text as="h3" weight="semibold" size={400} block>Background fetch</Text>
    <Field label="Fetch in the background">
      <Dropdown value={bgLabel(bg.value)} selectedOptions={[String(bg.value)]} disabled={bg.disabled}
                onOptionSelect={(_, d) => d.optionValue != null && bg.set(Number(d.optionValue))}>
        {BG_FETCH_MINUTES.map(m => <Option key={m} value={String(m)}>{bgLabel(m)}</Option>)}
      </Dropdown>
      <ScopeNote scope={scope} f={bg} />
    </Field>
    <BoolField k="backgroundFetchPrune" scope={scope} label="Prune deleted remote branches" off={bg.value === 0} />
    <Text size={200} className="muted" block>
      Background fetches never ask for passwords; remembered SSH passphrases are used. A remote that needs a password makes the fetch fail; the error is shown on the Fetch button.
    </Text>
    <Text as="h3" weight="semibold" size={400} block>Submodules</Text>
    <BoolField k="updateSubmodulesOnCheckout" scope={scope} label="Update submodules after checkout and pull" />
    <Text size={200} className="muted" block>
      After a checkout or pull, runs git submodule update --recursive (no --init) for initialized submodules whose recorded commit changed during that operation. Submodules you moved yourself are left alone; nested submodules inside an updated one are updated too.
    </Text>
    <RestoreDefaults scope={scope} keys={REMOTE_KEYS} />
  </>
}

/** The pages, in nav order. Later milestones append theirs. */
const PAGES: PageDef[] = [
  { id: 'appearance', label: 'Appearance', icon: <PaintBrushRegular />, render: () => <AppearancePage /> },
  { id: 'graph', label: 'Revision graph', icon: <BranchForkRegular />, render: () => <GraphPage /> },
  { id: 'code', label: 'Code & diff', icon: <CodeRegular />, scoped: true, render: scope => <CodePage scope={scope} /> },
  { id: 'commit', label: 'Commit dialog', icon: <EditRegular />, scoped: true, render: scope => <CommitPage scope={scope} /> },
  { id: 'remote', label: 'Remote', icon: <CloudRegular />, scoped: true, render: scope => <RemotePage scope={scope} /> },
  { id: 'console', label: 'Console', labelKey: 'settings.nav.console', icon: <WindowConsoleRegular />, render: () => <ConsolePage /> },
  { id: 'hosting', label: 'Hosting', icon: <PlugConnectedRegular />, render: () => <HostingPage /> },
  { id: 'buildServer', label: 'Build server', icon: <BuildingRegular />, render: () => <BuildServerPage /> },
  { id: 'revisionLinks', label: 'Revision links', icon: <LinkRegular />, scoped: true, render: scope => <RevisionLinksPage scope={scope} /> },
  { id: 'confirmations', label: 'Confirmations', icon: <CheckmarkCircleRegular />, render: () => <ConfirmationsPage /> },
  { id: 'shortcuts', label: 'Keyboard shortcuts', icon: <KeyboardRegular />, render: () => <ShortcutsList /> },
  { id: 'scripts', label: 'Scripts', icon: <PlayRegular />, render: () => <ScriptsPage /> },
  { id: 'gitconfig', label: 'Git config', icon: <PersonRegular />, render: () => <GitConfigPage /> },
  { id: 'proxy', label: 'Proxy', icon: <GlobeRegular />, render: () => <ProxyPage /> },
  { id: 'ssh', label: 'SSH passphrases', icon: <KeyRegular />,
    render: () => <><Text as="h3" weight="semibold" size={400} block>Remembered SSH passphrases</Text><SavedPassphrasesPanel /></> },
  { id: 'advanced', label: 'Advanced', icon: <WrenchRegular />, render: () => <AdvancedPage /> },
  { id: 'about', label: 'About', icon: <InfoRegular />, render: () => <AboutPanel /> },
]

const folderName = (root: string) => root.split(/[\\/]/).filter(Boolean).pop() ?? root

/** "Settings for: All repositories / This repository" on pages whose settings can be overridden per repository. */
function ScopePicker({ scope, onChange, root, busy }: { scope: Scope; onChange: (s: Scope) => void; root: string; busy: boolean }) {
  const repoLabel = root ? `This repository (${folderName(root)})` : 'This repository'
  return (
    <Field label="Settings for" hint={root ? undefined : 'Open a repository to override settings for it'}>
      <Dropdown value={scope === 'repo' && root ? repoLabel : 'All repositories'} selectedOptions={[scope === 'repo' && root ? 'repo' : 'global']}
                disabled={!root || busy} onOptionSelect={(_, d) => d.optionValue && onChange(d.optionValue as Scope)}>
        <Option value="global">All repositories</Option>
        <Option value="repo">{repoLabel}</Option>
      </Dropdown>
    </Field>
  )
}

/** Settings (Ctrl+,): code display, commit and remote options with a per-repository scope, keyboard shortcuts (F1), remembered SSH passphrases and About. */
export function SettingsDialog({ onClose, initialPage = 'appearance' }: { onClose: () => void; initialPage?: SettingsPage }) {
  const { t } = useTranslation()
  const { root } = useSettingsLayers()
  const [pageId, setPageId] = useState<SettingsPage>(initialPage)
  const [pickedScope, setScope] = useState<Scope>('global')
  const [busy, setBusy] = useState(false) // a page's call is running: Close and Esc wait for it
  const [dirty, setDirty] = useState(false) // a page holds unsaved edits: leaving it asks first
  const [leave, setLeave] = useState<(() => void) | null>(null)
  /** Runs `action` now, or after the user agrees to drop the unsaved edits. */
  const guarded = (action: () => void) => { if (dirty) setLeave(() => action); else action() }
  const def = PAGES.find(p => p.id === pageId) ?? PAGES[0]
  const scope: Scope = root ? pickedScope : 'global'

  return (
    <Dialog title="Settings" xwide ignoreBackdropClick onClose={busy ? () => {} : () => guarded(onClose)}
            actions={<Button appearance="primary" disabled={busy} onClick={() => guarded(onClose)}>Close</Button>}>
      <SettingsBusyContext.Provider value={setBusy}>
      <SettingsDirtyContext.Provider value={setDirty}>
      <SettingsNavContext.Provider value={p => guarded(() => setPageId(p))}>
      <div className="settings">
        <TabList vertical size="small" disabled={busy} selectedValue={def.id} onTabSelect={(_, d) => guarded(() => setPageId(d.value as SettingsPage))} className="settings-nav">
          {PAGES.map(p => <Tab key={p.id} value={p.id} icon={p.icon}>{p.labelKey ? t(p.labelKey) : p.label}</Tab>)}
        </TabList>
        <div className="settings-page">
          {def.scoped && <ScopePicker scope={scope} onChange={s => guarded(() => setScope(s))} root={root} busy={busy} />}
          {def.render(def.scoped ? scope : 'global')}
        </div>
      </div>
      {leave && <ConfirmDialog title="Discard changes?" text="The changes on this page are not saved." okLabel="Discard" danger onOk={leave} onClose={() => setLeave(null)} />}
      </SettingsNavContext.Provider>
      </SettingsDirtyContext.Provider>
      </SettingsBusyContext.Provider>
    </Dialog>
  )
}
