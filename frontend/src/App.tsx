import { useEffect, useState } from 'react'
import {
  Button, Caption1, CounterBadge, Tab, TabList, Text, Title1, Toaster, Tooltip, Card, CardHeader,
} from '@fluentui/react-components'
import {
  ArrowClockwiseRegular, FolderOpenRegular, FolderAddRegular, HomeRegular, HistoryRegular,
  CheckmarkCircleRegular, FolderRegular, DismissRegular, WarningRegular, KeyboardRegular, SettingsRegular,
} from '@fluentui/react-icons'
import { api, type RecentRepoInfo } from './api'
import { RepoProvider, useRepo } from './state/repo'
import { HistoryView } from './features/history/HistoryView'
import { WorktreeView } from './features/worktree/WorktreeView'
import { BranchesSidebar } from './features/branches/BranchesSidebar'
import { OperationBanner } from './features/branches/OperationBanner'
import { RemoteToolbar } from './features/remote/RemoteToolbar'
import { CloneButton } from './features/remote/CloneButton'
import { Splitter, useSplitSize } from './components/Splitter'
import { BranchSwitcher, RepoSwitcher, pickAndOpenRepo } from './features/switcher/Switchers'
import { StashMenu } from './features/stash/StashMenu'
import { AboutButton, useAppInfo } from './features/about/AboutDialog'
import { SavedPassphrasesButton } from './features/askpass/SavedPassphrases'
import { AskpassHost } from './features/askpass/AskpassHost'
import { ConflictsHost } from './features/conflicts/ConflictsHost'
import { MergeButton } from './features/branches/MergeButton'
import logo from './assets/logo.png'
import { handleGlobalKey, runCommand, useCommand } from './state/hotkeys'
import { ShortcutsDialog } from './features/settings/ShortcutsDialog'
import { SettingsDialog } from './features/settings/SettingsDialog'

type Tab = 'history' | 'commit'

function Welcome() {
  const { openRepo, notify } = useRepo()
  const [recent, setRecent] = useState<RecentRepoInfo[]>([])
  const [gitVersion, setGitVersion] = useState('')
  const info = useAppInfo()
  useEffect(() => {
    api.recentRepositoryInfos().then(r => setRecent(r ?? [])).catch(() => {})
    api.gitVersion().then(setGitVersion).catch(() => setGitVersion(''))
  }, [])
  const pick = async (init: boolean) => {
    const dir = await api.pickDirectory(init ? 'Choose folder for new repository' : 'Open repository').catch(() => '')
    if (!dir) return
    if (init) await api.initRepository(dir).then(() => openRepo(dir)).catch(e => notify(String(e), 'error'))
    else await openRepo(dir)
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
        <span className="welcome-about"><SavedPassphrasesButton /><Button appearance="subtle" icon={<SettingsRegular />} title="Settings (Ctrl+,)" onClick={() => runCommand('settings')} /><AboutButton /></span>
      </div>
      <Caption1 className="muted">{gitVersion || 'git was not found — install git and add it to PATH'}</Caption1>
      <div className="welcome-actions">
        <Button appearance="primary" icon={<FolderOpenRegular />} onClick={() => pick(false)}>Open repository…</Button>
        <Button icon={<FolderAddRegular />} onClick={() => pick(true)}>Create new repository…</Button>
        <CloneButton />
      </div>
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

function Main() {
  const { root, status, refresh, closeRepo } = useRepo()
  const [tab, setTab] = useState<Tab>('history')
  const [sideW, setSideW, sideInit] = useSplitSize('layout.sidebarWidth', 240)
  const [sideHidden, setSideHidden] = useState(() => localStorage.getItem('layout.sidebarHidden') === '1')
  const toggleSide = () => setSideHidden(h => { localStorage.setItem('layout.sidebarHidden', h ? '0' : '1'); return !h })
  useCommand('toggleLeftPanel', toggleSide)
  // Ctrl+Space: Git Extensions opens the commit dialog; here, the Commit tab with the message focused.
  useCommand('commit', () => { setTab('commit'); setTimeout(() => runCommand('focusPane4'), 0) })
  useCommand('focusPane0', () => {
    if (sideHidden) toggleSide()
    setTimeout(() => document.querySelector<HTMLElement>('.sidebar input, .sidebar [tabindex]')?.focus(), 0)
  })
  const changes = status ? status.staged.length + status.unstaged.length + status.conflicts.length : 0
  return (
    <div className="main">
      <header className="toolbar">
        <Tooltip content="Close repository" relationship="label">
          <Button appearance="subtle" icon={<HomeRegular />} onClick={closeRepo} />
        </Tooltip>
        <CloneButton compact />
        <RepoSwitcher />
        <BranchSwitcher />
        <RemoteToolbar />
        <MergeButton />
        <StashMenu />
        <span className="spacer" />
        <Tooltip content="Refresh (F5)" relationship="label">
          <Button appearance="subtle" icon={<ArrowClockwiseRegular />} onClick={refresh} />
        </Tooltip>
        <Tooltip content="Keyboard shortcuts (F1)" relationship="label">
          <Button appearance="subtle" icon={<KeyboardRegular />} onClick={() => runCommand('shortcuts')} />
        </Tooltip>
        <SavedPassphrasesButton />
        <Tooltip content="Settings (Ctrl+,)" relationship="label">
          <Button appearance="subtle" icon={<SettingsRegular />} onClick={() => runCommand('settings')} />
        </Tooltip>
        <AboutButton />
      </header>
      <OperationBanner />
      <div className="body">
        {!sideHidden && <>
          <aside className="sidebar" style={{ width: sideW }}><BranchesSidebar /></aside>
          <Splitter dir="col" size={sideW} onChange={setSideW} initial={sideInit} min={160} minRest={400} />
        </>}
        <section className="content">
          <TabList className="main-tabs" size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as Tab)}>
            <Tab value="history" icon={<HistoryRegular />}>History</Tab>
            <Tab value="commit" icon={<CheckmarkCircleRegular />}>
              Commit {changes > 0 && <CounterBadge size="small" count={changes} overflowCount={999} />}
            </Tab>
          </TabList>
          <div className="tab-body">{tab === 'history' ? <HistoryView /> : <WorktreeView />}</div>
        </section>
      </div>
      <ConflictsHost />
    </div>
  )
}

function Shell() {
  const { root, toasterId, refresh, openRepo, closeRepo } = useRepo()
  const [shortcuts, setShortcuts] = useState(false)
  const [settings, setSettingsOpen] = useState(false)
  useCommand('settings', () => setSettingsOpen(true))
  useEffect(() => {
    window.addEventListener('keydown', handleGlobalKey)
    return () => window.removeEventListener('keydown', handleGlobalKey)
  }, [])
  useCommand('refresh', refresh)
  useCommand('openRepo', () => void pickAndOpenRepo(openRepo))
  useCommand('closeRepo', root ? () => void closeRepo() : null)
  useCommand('shortcuts', () => setShortcuts(true))
  return <>
    {root ? <Main /> : <Welcome />}
    <Toaster toasterId={toasterId} position="bottom-end" limit={5} />
    <AskpassHost />
    {shortcuts && <ShortcutsDialog onClose={() => setShortcuts(false)} />}
    {settings && <SettingsDialog onClose={() => setSettingsOpen(false)} />}
  </>
}

export default function App() {
  return <RepoProvider><Shell /></RepoProvider>
}
