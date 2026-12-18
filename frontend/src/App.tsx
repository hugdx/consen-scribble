import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Button, Caption1, CounterBadge, Tab, TabList, Title1, Toaster, Tooltip,
} from '@fluentui/react-components'
import {
  ArrowClockwiseRegular, FolderOpenRegular, FolderAddRegular, HomeRegular, HistoryRegular,
  CheckmarkCircleRegular, SettingsRegular, WindowConsoleRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, onScriptFinished } from './api'
import { setRepoLayer, setSettingsErrorSink, takeSettingsLoadWarning, useSettings } from './state/settings'
import { normalizeRepoValues } from './state/settingsModel'
import { RepoProvider, useRepo } from './state/repo'
import { HistoryView } from './features/history/HistoryView'
import { ConsoleView } from './features/console/ConsoleView'
import { ConsoleHost } from './features/console/ConsoleHost'
import { WorktreeView } from './features/worktree/WorktreeView'
import { BranchesSidebar } from './features/branches/BranchesSidebar'
import { OperationBanner } from './features/branches/OperationBanner'
import { RemoteToolbar } from './features/remote/RemoteToolbar'
import { HostingMenu } from './features/hosting/HostingMenu'
import { reloadIntegrations } from './features/hosting/integrationsStore'
import { setSettingsPageSink } from './state/settingsNav'
import { CloneButton } from './features/remote/CloneButton'
import { InitRepoDialog } from './features/init/InitRepoDialog'
import { Dashboard } from './features/dashboard/Dashboard'
import { Splitter, useSplitSize } from './components/Splitter'
import { BranchSwitcher, RepoSwitcher, pickAndOpenRepo } from './features/switcher/Switchers'
import { StashMenu } from './features/stash/StashMenu'
import { useAppInfo } from './features/about/AboutDialog'
import { AskpassHost } from './features/askpass/AskpassHost'
import { MessagePromptHost } from './features/rebase/MessagePromptHost'
import { ConflictsHost } from './features/conflicts/ConflictsHost'
import { CheckoutHost } from './features/branches/CheckoutHost'
import { MergeButton } from './features/branches/MergeButton'
import { BisectBanner } from './features/bisect/BisectBanner'
import { BisectProvider } from './features/bisect/BisectShared'
import { SubmoduleAutoUpdateHost, SubmodulesProvider } from './features/submodules/SubmodulesShared'
import { SubmodulesButton } from './features/submodules/SubmodulesButton'
import { requestHistoryJump, useHistoryJumpRequests } from './state/historyJump'
import { FileHistoryDialog } from './features/history/FileHistoryDialog'
import { RebaseDialog } from './features/rebase/RebaseDialog'
import { openResolveConflicts } from './features/conflicts/conflictsStore'
import { CliHost } from './features/cli/CliHost'
import { useCliFollowUp } from './features/cli/cliFollowUp'
import { cliName } from './features/cli/cliPlan'
import { RepoTabs } from './features/tabs/RepoTabs'
import { activeTab, cycle, restoreTarget, setView as setTabView, type MainView } from './features/tabs/tabsModel'
import { getTabs, updateTabs, useTabs } from './features/tabs/tabsStore'
import { ToolsMenu } from './features/tools/ToolsMenu'
import { RepositoryMenu } from './features/maintenance/RepositoryMenu'
import logo from './assets/logo.png'
import { OutputHistoryDialog } from './features/output/OutputHistoryDialog'
import { handleGlobalKey, runCommand, setHotkeyOverrides, setScriptHotkeys, useCommand } from './state/hotkeys'
import { dialogGate } from './state/dialogGate'
import { IS_MAC, WindowControls, onDragAreaDoubleClick } from './components/WindowControls'
import { SettingsDialog, type SettingsPage } from './features/settings/SettingsDialog'
import { ScriptsMenu } from './features/scripts/ScriptsMenu'
import { ScriptRunHost } from './features/scripts/ScriptRunHost'
import { getScriptSelection } from './features/scripts/scriptSelection'
import { reloadScripts, requestScriptRun, useScripts } from './features/scripts/scriptStore'
import { finishedToast } from './features/scripts/scriptText'
import { SetupBanner } from './features/settings/SetupBanner'
import { UpdateBanner } from './features/updates/UpdateBanner'
import type { SetupIssue } from './api/types'

function Welcome() {
  const { t } = useTranslation()
  const { openRepo, notify } = useRepo()
  const [gitVersion, setGitVersion] = useState('')
  const [initOpen, setInitOpen] = useState(false)
  const info = useAppInfo()
  useEffect(() => {
    api.gitVersion().then(setGitVersion).catch(() => setGitVersion(''))
  }, [])
  const pick = async () => {
    let dir = ''
    try { dir = await api.pickDirectory(t('app.pickRepository')) } catch (e) { notify(errorMessage(e), 'error'); return }
    if (dir) await openRepo(dir)
  }
  return (
    <div className="welcome">
      <div className="welcome-brand">
        <img src={logo} alt="" draggable={false} />
        <div>
          <Title1>{info?.name ?? 'Consen - Scribble' /* i18n-ignore */}</Title1>
          {info && <div className="about-version">{t('app.version', { version: info.version })}</div>}
        </div>
        <span className="welcome-about"><Button appearance="subtle" icon={<SettingsRegular />} title={t('app.settingsTooltip')} onClick={() => runCommand('settings')} /></span>
      </div>
      <Caption1 className="muted">{gitVersion || t('app.gitNotFound')}</Caption1>
      <div className="welcome-actions">
        <Button appearance="primary" icon={<FolderOpenRegular />} onClick={pick}>{t('app.openRepository')}</Button>
        <Button icon={<FolderAddRegular />} onClick={() => setInitOpen(true)}>{t('app.createRepository')}</Button>
        <CloneButton />
      </div>
      {initOpen && <InitRepoDialog onClose={() => setInitOpen(false)} />}
      <Dashboard />
    </div>
  )
}

function Main({ banner }: { banner: ReactNode }) {
  const { t } = useTranslation()
  const { root, status, statusReady, refresh, closeRepo, tabId, notify } = useRepo()
  const current = activeTab(useTabs())
  const tab: MainView = current.view
  const setTab = useCallback((v: MainView) => updateTabs(s => setTabView(s, tabId, v)), [tabId])
  const [sideW, setSideW, sideInit] = useSplitSize('layout.sidebarWidth', 240)
  const [sideHidden, setSideHidden] = useState(() => localStorage.getItem('layout.sidebarHidden') === '1')
  const toggleSide = () => setSideHidden(h => { localStorage.setItem('layout.sidebarHidden', h ? '0' : '1'); return !h })
  useCommand('toggleLeftPanel', toggleSide)
  // Ctrl+`: shows the Console, or goes back to the view it replaced (kept per tab).
  const beforeConsole = useRef<Record<string, MainView>>({})
  useCommand('toggleConsole', () => {
    if (tab === 'console') setTab(beforeConsole.current[tabId] ?? 'history')
    else { beforeConsole.current[tabId] = tab; setTab('console') }
  })
  // "Show in history" (bisect banner): the History view reads the pending hash when it mounts.
  useHistoryJumpRequests(() => setTab('history'))
  // Activating a tab brings back its selected commit, quietly (a commit that is gone just stays unselected).
  // Deps are only [root, tabId]: a view change must not re-run it, or the saved selection would override a jump
  // requested meanwhile (e.g. "Show in history" from the Commit view).
  useEffect(() => {
    const target = restoreTarget(getTabs().tabs.find(x => x.id === tabId), tabId, root)
    if (target) requestHistoryJump(target, true)
  }, [root, tabId])
  // Ctrl+Space: Git Extensions opens the commit dialog; here, the Commit tab with the message focused.
  useCommand('commit', () => { setTab('commit'); setTimeout(() => runCommand('focusPane4'), 0) })
  // The command line's `rebase`: the Rebase dialog with no target chosen (only when no operation is in progress).
  const [rebaseOpen, setRebaseOpen] = useState(false)
  useCommand('rebaseDialog', status?.state === 'normal' ? () => setRebaseOpen(true) : null)
  // The command line's `blame` / `filehistory`.
  const [cliFile, setCliFile] = useState<{ path: string; tab: 'view' | 'blame' } | null>(null)
  // A forwarded command line opened this repository in a tab: run what it asked for, once the repository is shown.
  useCliFollowUp(root, statusReady, f => {
    switch (f.kind) {
      case 'view':
        if (f.view === 'commit') runCommand('commit') // switches to the Commit tab and focuses the message
        else setTab('history')
        return
      case 'command':
        if (!runCommand(f.command)) notify(t('cli.unavailable', { command: cliName(f.command) }), 'error')
        return
      case 'conflicts': openResolveConflicts(); return
      case 'fileHistory': setCliFile({ path: f.path, tab: f.tab })
    }
  })
  useCommand('focusPane0', () => {
    if (sideHidden) toggleSide()
    setTimeout(() => document.querySelector<HTMLElement>('.sidebar input, .sidebar [tabindex]')?.focus(), 0)
  })
  const changes = status ? status.staged.length + status.unstaged.length + status.conflicts.length : 0
  return (
    <div className="main">
      <header className={`toolbar drag-area${IS_MAC ? ' mac' : ''}`} onDoubleClick={onDragAreaDoubleClick}>
        <Tooltip content={t('app.closeRepository')} relationship="label">
          <Button appearance="subtle" icon={<HomeRegular />} onClick={closeRepo} />
        </Tooltip>
        <CloneButton compact />
        <RepoSwitcher />
        <SubmodulesButton />
        <BranchSwitcher />
        <RemoteToolbar />
        <HostingMenu />
        <MergeButton />
        <RepositoryMenu />
        <ToolsMenu />
        <ScriptsMenu />
        <span className="spacer" />
        <Tooltip content={t('app.refresh')} relationship="label">
          <Button appearance="subtle" icon={<ArrowClockwiseRegular />} onClick={refresh} />
        </Tooltip>
        <Tooltip content={t('app.settingsTooltip')} relationship="label">
          <Button appearance="subtle" icon={<SettingsRegular />} onClick={() => runCommand('settings')} />
        </Tooltip>
        <WindowControls />
      </header>
      {banner}
      <OperationBanner />
      <BisectBanner />
      <div className="body">
        {!sideHidden && <>
          <aside className="sidebar" style={{ width: sideW }}><BranchesSidebar /></aside>
          <Splitter dir="col" size={sideW} onChange={setSideW} initial={sideInit} min={160} minRest={400} />
        </>}
        <section className="content">
          <div className="main-tabs-row">
          <TabList className="main-tabs" size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as MainView)}>
            <Tab value="history" icon={<HistoryRegular />}>{t('app.history')}</Tab>
            <Tab value="commit" icon={<CheckmarkCircleRegular />}>
              {t('app.commit')} {changes > 0 && <CounterBadge size="small" count={changes} overflowCount={999} />}
            </Tab>
            <Tab value="console" icon={<WindowConsoleRegular />}>{t('app.console')}</Tab>
          </TabList>
            <StashMenu />
          </div>
          <div className="tab-body">{tab === 'history' ? <HistoryView /> : tab === 'commit' ? <WorktreeView /> : <ConsoleView />}</div>
        </section>
      </div>
      {rebaseOpen && <RebaseDialog initialTarget="" onClose={() => setRebaseOpen(false)} />}
      {cliFile && <FileHistoryDialog path={cliFile.path} isDir={false} rev="" initialTab={cliFile.tab}
                                     onSelectCommit={requestHistoryJump} onClose={() => setCliFile(null)} />}
      <ConflictsHost />
      <CheckoutHost />
      <SubmoduleAutoUpdateHost />
    </div>
  )
}

/** Loads the open repository's consen.json into the settings store (and clears it on every repository switch). */
function RepoSettingsLoader() {
  const { root, notify } = useRepo()
  useEffect(() => {
    setRepoLayer('', {}, '')
    if (!root) return
    let alive = true
    api.loadRepoSettings().then(r => {
      if (!alive) return
      setRepoLayer(root, normalizeRepoValues(r.values), r.path)
      if (r.warning) notify(r.warning, 'error')
    }).catch(e => { if (alive) notify(errorMessage(e), 'error') })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [root])
  return null
}

function Shell() {
  const { root, toasterId, refresh, openRepo, closeRepo, switchTab, newRepoTab, notify } = useRepo()
  const tabsState = useTabs()
  const showTabs = tabsState.tabs.length >= 2
  const s = useSettings()
  const [settings, setSettingsOpen] = useState<SettingsPage | null>(null)
  const openSettings = useCallback((page: SettingsPage) => setSettingsOpen(page), [])
  useEffect(() => { setSettingsPageSink(openSettings); return () => setSettingsPageSink(null) }, [openSettings])
  const [outputOpen, setOutputOpen] = useState(false)
  const [issues, setIssues] = useState<SetupIssue[]>([])
  const [dismissed, setDismissed] = useState<ReadonlySet<string>>(() => new Set())
  // The setup check runs at startup, after a repository is opened and after Settings closes (git config may have changed).
  const settingsClosed = settings === null
  useEffect(() => {
    if (!s.checkSetupAtStartup) { setIssues([]); return }
    if (!settingsClosed) return
    let alive = true
    api.checkSetup().then(r => { if (alive) setIssues(r) }).catch(e => { if (alive) notify(errorMessage(e), 'error') })
    return () => { alive = false }
  }, [s.checkSetupAtStartup, root, settingsClosed, notify])
  const banner = <SetupBanner issues={issues} dismissed={dismissed} onFix={() => openSettings('gitconfig')}
                              onDismiss={ids => setDismissed(d => new Set([...d, ...ids]))} />
  const banners = <>{banner}<UpdateBanner /></>
  // Only runs when the setting changes (and once on load): it restarts the scheduler.
  useEffect(() => {
    api.setBackgroundFetch(s.backgroundFetchMinutes, s.backgroundFetchPrune)
      .catch(e => notify(errorMessage(e), 'error'))
  }, [s.backgroundFetchMinutes, s.backgroundFetchPrune, notify])
  useEffect(() => {
    setSettingsErrorSink(m => notify(m, 'error'))
    const w = takeSettingsLoadWarning()
    if (w) notify(w, 'error')
  }, [notify])
  useEffect(() => { setHotkeyOverrides(s.hotkeys) }, [s.hotkeys])
  // Scripts: loaded at start and whenever Settings closes (the editor saves through the API, the store re-reads).
  // A read failure is reported once per distinct message.
  const scriptsError = useRef('')
  useEffect(() => {
    if (!settingsClosed) return
    void reloadScripts().then(m => {
      if (m !== '' && m !== scriptsError.current) notify(m, 'error') // once per distinct problem
      scriptsError.current = m
    })
  }, [settingsClosed, notify])
  // Integrations (self-hosted servers, accounts): loaded at start and whenever Settings closes; a failure is reported once per distinct message.
  const integrationsError = useRef('')
  useEffect(() => {
    if (!settingsClosed) return
    void reloadIntegrations().then(m => {
      if (m !== '' && m !== integrationsError.current) notify(m, 'error')
      integrationsError.current = m
    })
  }, [settingsClosed, notify])
  const scripts = useScripts()
  useEffect(() => {
    const map = new Map<string, () => void>()
    if (root) {
      for (const sc of scripts) {
        if (sc.enabled && sc.hotkey !== '') map.set(sc.hotkey, () => requestScriptRun(sc, getScriptSelection(root)))
      }
    }
    setScriptHotkeys(map)
    return () => setScriptHotkeys(new Map())
  }, [scripts, root])
  useEffect(() => onScriptFinished(e => {
    const t = finishedToast(e)
    notify(t.text, t.kind)
    dialogGate.request()
  }), [notify])
  useCommand('settings', () => openSettings('appearance'))
  useEffect(() => {
    window.addEventListener('keydown', handleGlobalKey)
    return () => window.removeEventListener('keydown', handleGlobalKey)
  }, [])
  useCommand('refresh', refresh)
  useCommand('openRepo', () => void pickAndOpenRepo(openRepo))
  useCommand('closeRepo', root || showTabs ? () => void closeRepo() : null)
  useCommand('newRepoTab', newRepoTab)
  const cycleTab = (dir: 1 | -1) => { void switchTab(cycle(getTabs(), dir).active) }
  useCommand('nextRepoTab', showTabs ? () => cycleTab(1) : null)
  useCommand('prevRepoTab', showTabs ? () => cycleTab(-1) : null)
  useCommand('shortcuts', () => openSettings('shortcuts'))
  useCommand('outputHistory', () => setOutputOpen(true))
  return <>
    {(!root || showTabs) && (
      <div className={`window-bar tabs-row drag-area${IS_MAC ? ' mac' : ''}`} onDoubleClick={onDragAreaDoubleClick}>
        {showTabs && <RepoTabs />}
        <span className="spacer" />{!root && <WindowControls />}
      </div>
    )}
    <RepoSettingsLoader />
    {root ? <Main banner={banners} /> : <>{banners}<Welcome /></>}
    <Toaster toasterId={toasterId} position="bottom-end" limit={5} />
    <AskpassHost />
    <MessagePromptHost />
    <ScriptRunHost />
    <ConsoleHost />
    <CliHost />
    {outputOpen && <OutputHistoryDialog onClose={() => setOutputOpen(false)} />}
    {settings && <SettingsDialog key={settings} initialPage={settings} onClose={() => setSettingsOpen(null)} />}
  </>
}

export default function App() {
  return <RepoProvider><SubmodulesProvider><BisectProvider><Shell /></BisectProvider></SubmodulesProvider></RepoProvider>
}
