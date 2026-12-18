import { useState, type ReactElement, type ReactNode } from 'react'
import { Button, Dropdown, Field, Option, SpinButton, Switch, Tab, TabList, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { tk } from '../../i18n'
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

interface PageDef { id: SettingsPage; icon: ReactElement; scoped?: boolean; render: (scope: Scope) => ReactNode }

type KeysOf<T> = { [K in keyof Settings]: Settings[K] extends T ? K : never }[keyof Settings]

const SAMPLE = /* i18n-ignore */ `// Preview
import { readFile } from 'node:fs/promises'

/** Counts the lines of a file. */
export async function countLines(path: string): Promise<number> {
\tconst text = await readFile(path, 'utf8')
\treturn text.split('\\n').length // 42
}
`

const MOVE_OPTIONS = ['settings.code.moveOff', 'settings.code.moveFile', 'settings.code.moveCommit', 'settings.code.moveAny'] as const
const clampInt = (v: number | null | undefined, min: number, max: number, fallback: number) =>
  v == null || Number.isNaN(v) ? fallback : Math.max(min, Math.min(max, Math.round(v)))

/** "Reset to global" for an overridden field, or the reason a field cannot be edited in repository scope. */
function ScopeNote({ scope, f }: { scope: Scope; f: { overridden: boolean; reset: () => void; disabled: boolean } }) {
  const { t } = useTranslation()
  if (f.overridden) return <Button size="small" appearance="subtle" onClick={f.reset}>{t('settings.scope.resetToGlobal')}</Button>
  if (scope === 'repo' && f.disabled) return <Text size={200} className="muted">{t('settings.scope.appliesToAll')}</Text>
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
  const { t } = useTranslation()
  const f = useSettingField(k, scope)
  const hintText = scope === 'repo' && f.disabled ? t('settings.scope.appliesToAll') : hint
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
  const { t } = useTranslation()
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
      }}>{t('settings.restoreDefaults')}</Button>
    </div>
  )
}

const CODE_KEYS: (keyof Settings)[] = [
  'highlight', 'highlightDiff', 'highlightMaxLines', 'highlightMaxLineLength', 'tabSize', 'diffRulerColumn',
  'blameIgnoreWhitespace', 'blameDetectMoves', 'fileHistoryFollow', 'fileHistoryExactRenames',
]

function CodePage({ scope }: { scope: Scope }) {
  const { t } = useTranslation()
  const hl = useSettingField('highlight', scope)
  const moves = useSettingField('blameDetectMoves', scope)
  const [wrap, setWrap] = useDiffWrap()
  return <>
    <Text as="h3" weight="semibold" size={400} block>{t('settings.code.syntax')}</Text>
    <BoolField k="highlight" scope={scope} label={t('settings.code.highlight')} />
    <BoolField k="highlightDiff" scope={scope} label={t('settings.code.highlightDiff')} off={!hl.value} />
    <div className="settings-row">
      <NumField k="highlightMaxLines" scope={scope} label={t('settings.code.maxLines')} hint={t('settings.code.maxLinesHint')}
                min={1000} max={1_000_000} step={10_000} off={!hl.value} />
      <NumField k="highlightMaxLineLength" scope={scope} label={t('settings.code.maxLineLength')} hint={t('settings.code.maxLineLengthHint')}
                min={200} max={100_000} step={1000} off={!hl.value} />
    </div>
    <Text size={200} className="muted" block>{t('settings.code.perfNote')}</Text>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.code.display')}</Text>
    <div className="settings-row">
      <NumField k="tabSize" scope={scope} label={t('settings.code.tabWidth')} min={1} max={16} />
      <NumField k="diffRulerColumn" scope={scope} label={t('settings.code.ruler')} hint={t('settings.code.rulerHint')} min={0} max={300} />
    </div>
    <div className="settings-field">
      <Switch label={t('settings.code.wrap')} checked={wrap} disabled={scope === 'repo'}
              onChange={(_, d) => setWrap(d.checked)} />
      {scope === 'repo' && <Text size={200} className="muted">{t('settings.scope.appliesToAll')}</Text>}
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.code.blame')}</Text>
    <BoolField k="blameIgnoreWhitespace" scope={scope} label={t('settings.code.blameIgnoreWhitespace')} />
    <Field label={t('settings.code.detectMoves')} hint={scope === 'repo' && moves.disabled ? t('settings.scope.appliesToAll') : undefined}>
      <Dropdown value={t(MOVE_OPTIONS[moves.value])} selectedOptions={[String(moves.value)]} disabled={moves.disabled}
                onOptionSelect={(_, d) => d.optionValue != null && moves.set(Number(d.optionValue) as 0 | 1 | 2 | 3)}>
        {MOVE_OPTIONS.map((label, i) => <Option key={i} value={String(i)}>{t(label)}</Option>)}
      </Dropdown>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.code.fileHistory')}</Text>
    <BoolField k="fileHistoryFollow" scope={scope} label={t('settings.code.followRenames')} />
    <BoolField k="fileHistoryExactRenames" scope={scope} label={t('settings.code.followExact')} />

    <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
    <RestoreDefaults scope={scope} keys={CODE_KEYS} extra={() => setWrap(false)} />
  </>
}

const COMMIT_KEYS: (keyof Settings)[] = [
  'commitLineLength', 'commitShowGuide', 'commitWarnSecondLine', 'commitAutoWrap', 'commitShowUntracked', 'commitShowIgnored',
]

function CommitPage({ scope }: { scope: Scope }) {
  const { t } = useTranslation()
  return <>
    <Text as="h3" weight="semibold" size={400} block>{t('settings.commit.message')}</Text>
    <div className="settings-row">
      <NumField k="commitLineLength" scope={scope} label={t('settings.commit.maxLength')} min={50} max={200} />
    </div>
    <BoolField k="commitShowGuide" scope={scope} label={t('settings.commit.showGuide')} />
    <BoolField k="commitWarnSecondLine" scope={scope} label={t('settings.commit.warnSecondLine')} />
    <BoolField k="commitAutoWrap" scope={scope} label={t('settings.commit.autoWrap')} />
    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.commit.changedFiles')}</Text>
    <BoolField k="commitShowUntracked" scope={scope} label={t('settings.commit.showUntracked')} />
    <BoolField k="commitShowIgnored" scope={scope} label={t('settings.commit.showIgnored')} />
    <RestoreDefaults scope={scope} keys={COMMIT_KEYS} />
  </>
}

const REMOTE_KEYS: (keyof Settings)[] = ['backgroundFetchMinutes', 'backgroundFetchPrune', 'updateSubmodulesOnCheckout']

function RemotePage({ scope }: { scope: Scope }) {
  const { t } = useTranslation()
  const bg = useSettingField('backgroundFetchMinutes', scope)
  const bgLabel = (m: number) => (m === 0 ? t('settings.remote.bgOff') : t('settings.remote.bgEvery', { minutes: m }))
  return <>
    <Text as="h3" weight="semibold" size={400} block>{t('settings.remote.bgFetch')}</Text>
    <Field label={t('settings.remote.fetchInBackground')}>
      <Dropdown value={bgLabel(bg.value)} selectedOptions={[String(bg.value)]} disabled={bg.disabled}
                onOptionSelect={(_, d) => d.optionValue != null && bg.set(Number(d.optionValue))}>
        {BG_FETCH_MINUTES.map(m => <Option key={m} value={String(m)}>{bgLabel(m)}</Option>)}
      </Dropdown>
      <ScopeNote scope={scope} f={bg} />
    </Field>
    <BoolField k="backgroundFetchPrune" scope={scope} label={t('settings.remote.prune')} off={bg.value === 0} />
    <Text size={200} className="muted" block>{t('settings.remote.bgNote')}</Text>
    <Text as="h3" weight="semibold" size={400} block>{t('settings.remote.submodules')}</Text>
    <BoolField k="updateSubmodulesOnCheckout" scope={scope} label={t('settings.remote.updateSubmodules')} />
    <Text size={200} className="muted" block>{t('settings.remote.submodulesNote')}</Text>
    <RestoreDefaults scope={scope} keys={REMOTE_KEYS} />
  </>
}

function SshPage() {
  const { t } = useTranslation()
  return <><Text as="h3" weight="semibold" size={400} block>{t('settings.ssh.title')}</Text><SavedPassphrasesPanel /></>
}

/** The pages, in nav order. Later milestones append theirs. */
const PAGES: PageDef[] = [
  { id: 'appearance', icon: <PaintBrushRegular />, render: () => <AppearancePage /> },
  { id: 'graph', icon: <BranchForkRegular />, render: () => <GraphPage /> },
  { id: 'code', icon: <CodeRegular />, scoped: true, render: scope => <CodePage scope={scope} /> },
  { id: 'commit', icon: <EditRegular />, scoped: true, render: scope => <CommitPage scope={scope} /> },
  { id: 'remote', icon: <CloudRegular />, scoped: true, render: scope => <RemotePage scope={scope} /> },
  { id: 'console', icon: <WindowConsoleRegular />, render: () => <ConsolePage /> },
  { id: 'hosting', icon: <PlugConnectedRegular />, render: () => <HostingPage /> },
  { id: 'buildServer', icon: <BuildingRegular />, render: () => <BuildServerPage /> },
  { id: 'revisionLinks', icon: <LinkRegular />, scoped: true, render: scope => <RevisionLinksPage scope={scope} /> },
  { id: 'confirmations', icon: <CheckmarkCircleRegular />, render: () => <ConfirmationsPage /> },
  { id: 'shortcuts', icon: <KeyboardRegular />, render: () => <ShortcutsList /> },
  { id: 'scripts', icon: <PlayRegular />, render: () => <ScriptsPage /> },
  { id: 'gitconfig', icon: <PersonRegular />, render: () => <GitConfigPage /> },
  { id: 'proxy', icon: <GlobeRegular />, render: () => <ProxyPage /> },
  { id: 'ssh', icon: <KeyRegular />, render: () => <SshPage /> },
  { id: 'advanced', icon: <WrenchRegular />, render: () => <AdvancedPage /> },
  { id: 'about', icon: <InfoRegular />, render: () => <AboutPanel /> },
]

const folderName = (root: string) => root.split(/[\\/]/).filter(Boolean).pop() ?? root

/** "Settings for: All repositories / This repository" on pages whose settings can be overridden per repository. */
function ScopePicker({ scope, onChange, root, busy }: { scope: Scope; onChange: (s: Scope) => void; root: string; busy: boolean }) {
  const { t } = useTranslation()
  const repoLabel = root ? t('settings.scope.thisRepoNamed', { name: folderName(root) }) : t('settings.scope.thisRepo')
  return (
    <Field label={t('settings.scope.label')} hint={root ? undefined : t('settings.scope.openRepo')}>
      <Dropdown value={scope === 'repo' && root ? repoLabel : t('settings.scope.all')} selectedOptions={[scope === 'repo' && root ? 'repo' : 'global']}
                disabled={!root || busy} onOptionSelect={(_, d) => d.optionValue && onChange(d.optionValue as Scope)}>
        <Option value="global">{t('settings.scope.all')}</Option>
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
    <Dialog title={t('settings.dialog.title')} xwide ignoreBackdropClick onClose={busy ? () => {} : () => guarded(onClose)}
            actions={<Button appearance="primary" disabled={busy} onClick={() => guarded(onClose)}>{t('common.close')}</Button>}>
      <SettingsBusyContext.Provider value={setBusy}>
      <SettingsDirtyContext.Provider value={setDirty}>
      <SettingsNavContext.Provider value={p => guarded(() => setPageId(p))}>
      <div className="settings">
        <TabList vertical size="small" disabled={busy} selectedValue={def.id} onTabSelect={(_, d) => guarded(() => setPageId(d.value as SettingsPage))} className="settings-nav">
          {PAGES.map(p => <Tab key={p.id} value={p.id} icon={p.icon}>{tk('settings.nav.' + p.id, p.id)}</Tab>)}
        </TabList>
        <div className="settings-page">
          {def.scoped && <ScopePicker scope={scope} onChange={s => guarded(() => setScope(s))} root={root} busy={busy} />}
          {def.render(def.scoped ? scope : 'global')}
        </div>
      </div>
      {leave && <ConfirmDialog title={t('settings.dialog.discardTitle')} text={t('settings.dialog.discardText')} okLabel={t('settings.dialog.discardOk')} danger onOk={leave} onClose={() => setLeave(null)} />}
      </SettingsNavContext.Provider>
      </SettingsDirtyContext.Provider>
      </SettingsBusyContext.Provider>
    </Dialog>
  )
}
