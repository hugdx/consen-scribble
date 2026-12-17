import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import {
  Button, Caption1, CounterBadge, Tab, TabList, Text, Title1, Toaster, Tooltip, Card, CardHeader,
} from '@fluentui/react-components'
import {
  ArrowClockwiseRegular, FolderOpenRegular, FolderAddRegular, HomeRegular, HistoryRegular,
  CheckmarkCircleRegular, FolderRegular, DismissRegular, WarningRegular, SettingsRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, onScriptFinished, type RecentRepoInfo } from './api'
import { setRepoLayer, setSettingsErrorSink, takeSettingsLoadWarning, useSettings } from './state/settings'
import { normalizeRepoValues } from './state/settingsModel'
import { RepoProvider, useRepo } from './state/repo'
import { HistoryView } from './features/history/HistoryView'
import { WorktreeView } from './features/worktree/WorktreeView'
import { BranchesSidebar } from './features/branches/BranchesSidebar'
import { OperationBanner } from './features/branches/OperationBanner'
import { RemoteToolbar } from './features/remote/RemoteToolbar'
import { CloneButton } from './features/remote/CloneButton'
import { InitRepoDialog } from './features/init/InitRepoDialog'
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
import { useHistoryJumpRequests } from './state/historyJump'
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
import type { SetupIssue } from './api/types'

type Tab = 'history' | 'commit'

function Welcome() {
  const { openRepo, notify } = useRepo()
  const [recent, setRecent] = useState<RecentRepoInfo[]>([])
  const [gitVersion, setGitVersion] = useState('')
  const [initOpen, setInitOpen] = useState(false)
  const info = useAppInfo()
  useEffect(() => {
    api.recentRepositoryInfos().then(r => setRecent(r ?? [])).catch(() => {})
    api.gitVersion().then(setGitVersion).catch(() => setGitVersion(''))
  }, [])
  const pick = async () => {
    const dir = await api.pickDirectory('Open repository').catch(() => '')
    if (dir) await openRepo(dir)
  }
  const remove = async (path: string) => {
    await api.removeRecentRepository(path).catch(e => notify(String(e), 'error'))
    setRecent(rs => rs.filter(r => r.path !== path))
  }
  return (
    <div className="welcome">
      <div className="welcome-brand">
        <img src={logo} alt="" draggable={false} />
        <div>
          <Title1>{info?.name ?? 'Consen - Scribble'}</Title1>
          {info && <div className="about-version">Version {info.version}</div>}
        </div>
        <span className="welcome-about"><Button appearance="subtle" icon={<SettingsRegular />} title="Settings (Ctrl+,)" onClick={() => runCommand('settings')} /></span>
      </div>
      <Caption1 className="muted">{gitVersion || 'git was not found — install git and add it to PATH'}</Caption1>
      <div className="welcome-actions">
        <Button appearance="primary" icon={<FolderOpenRegular />} onClick={pick}>Open repository…</Button>
        <Button icon={<FolderAddRegular />} onClick={() => setInitOpen(true)}>Create new repository…</Button>
        <CloneButton />
      </div>
      {initOpen && <InitRepoDialog onClose={() => setInitOpen(false)} />}
      {recent.length > 0 && <>
        <Text weight="semibold" size={400}>Recent repositories</Text>
        <div className="recent">
          {recent.map(r => (
            <Card key={r.path} size="small" appearance="subtle" className={r.missing ? 'recent-card missing' : 'recent-card'}
                  onClick={() => { if (!r.missing) void openRepo(r.path) }}
                  title={r.missing ? 'Folder not found — it was moved or deleted' : r.path}>
              <CardHeader image={r.missing ? <WarningRegular fontSize={20} /> : <FolderRegular fontSize={20} />}
                          header={<Text weight="semibold">{r.path.split(/[\\/]/).pop()}
                            {r.missing ? <Caption1 className="recent-tag"> — folder not found</Caption1>
                              : r.branch && <Caption1 className="muted"> · {r.branch}</Caption1>}</Text>}
                          description={<Caption1 className="recent-path">{r.path}</Caption1>}
                          action={
                            <Tooltip content="Remove from recent" relationship="label">
                              <Button appearance="subtle" size="small" icon={<DismissRegular />} className="recent-remove"
                                      onClick={e => { e.stopPropagation(); void remove(r.path) }} />
                            </Tooltip>
                          } />
            </Card>
          ))}
        </div>
      </>}
    </div>
  )
}

function Main({ banner }: { banner: ReactNode }) {
  const { root, status, refresh, closeRepo } = useRepo()
  const [tab, setTab] = useState<Tab>('history')
  const [sideW, setSideW, sideInit] = useSplitSize('layout.sidebarWidth', 240)
  const [sideHidden, setSideHidden] = useState(() => localStorage.getItem('layout.sidebarHidden') === '1')
  const toggleSide = () => setSideHidden(h => { localStorage.setItem('layout.sidebarHidden', h ? '0' : '1'); return !h })
  useCommand('toggleLeftPanel', toggleSide)
  // "Show in history" (bisect banner): the History view reads the pending hash when it mounts.
  useHistoryJumpRequests(() => setTab('history'))
  // Ctrl+Space: Git Extensions opens the commit dialog; here, the Commit tab with the message focused.
  useCommand('commit', () => { setTab('commit'); setTimeout(() => runCommand('focusPane4'), 0) })
  useCommand('focusPane0', () => {
    if (sideHidden) toggleSide()
    setTimeout(() => document.querySelector<HTMLElement>('.sidebar input, .sidebar [tabindex]')?.focus(), 0)
  })
  const changes = status ? status.staged.length + status.unstaged.length + status.conflicts.length : 0
  return (
    <div className="main">
      <header className={`toolbar drag-area${IS_MAC ? ' mac' : ''}`} onDoubleClick={onDragAreaDoubleClick}>
        <Tooltip content="Close repository" relationship="label">
          <Button appearance="subtle" icon={<HomeRegular />} onClick={closeRepo} />
        </Tooltip>
        <CloneButton compact />
        <RepoSwitcher />
        <SubmodulesButton />
        <BranchSwitcher />
        <RemoteToolbar />
        <MergeButton />
        <RepositoryMenu />
        <ToolsMenu />
        <ScriptsMenu />
        <span className="spacer" />
        <Tooltip content="Refresh (F5)" relationship="label">
          <Button appearance="subtle" icon={<ArrowClockwiseRegular />} onClick={refresh} />
        </Tooltip>
        <Tooltip content="Settings (Ctrl+,)" relationship="label">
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
          <TabList className="main-tabs" size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as Tab)}>
            <Tab value="history" icon={<HistoryRegular />}>History</Tab>
            <Tab value="commit" icon={<CheckmarkCircleRegular />}>
              Commit {changes > 0 && <CounterBadge size="small" count={changes} overflowCount={999} />}
            </Tab>
          </TabList>
            <StashMenu />
          </div>
          <div className="tab-body">{tab === 'history' ? <HistoryView /> : <WorktreeView />}</div>
        </section>
      </div>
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
  const { root, toasterId, refresh, openRepo, closeRepo, notify } = useRepo()
  const s = useSettings()
  const [settings, setSettingsOpen] = useState<SettingsPage | null>(null)
  const openSettings = useCallback((page: SettingsPage) => setSettingsOpen(page), [])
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
  useCommand('closeRepo', root ? () => void closeRepo() : null)
  useCommand('shortcuts', () => openSettings('shortcuts'))
  useCommand('outputHistory', () => setOutputOpen(true))
  return <>
    {!root && (
      <div className={`window-bar drag-area${IS_MAC ? ' mac' : ''}`} onDoubleClick={onDragAreaDoubleClick}>
        <span className="spacer" /><WindowControls />
      </div>
    )}
    <RepoSettingsLoader />
    {root ? <Main banner={banner} /> : <>{banner}<Welcome /></>}
    <Toaster toasterId={toasterId} position="bottom-end" limit={5} />
    <AskpassHost />
    <MessagePromptHost />
    <ScriptRunHost />
    {outputOpen && <OutputHistoryDialog onClose={() => setOutputOpen(false)} />}
    {settings && <SettingsDialog initialPage={settings} onClose={() => setSettingsOpen(null)} />}
  </>
}

export default function App() {
  return <RepoProvider><SubmodulesProvider><BisectProvider><Shell /></BisectProvider></SubmodulesProvider></RepoProvider>
}
