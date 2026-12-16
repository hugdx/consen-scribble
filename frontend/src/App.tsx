import { useEffect, useState } from 'react'
import {
  Button, Caption1, CounterBadge, Tab, TabList, Text, Title1, Toaster, Tooltip, Card, CardHeader,
} from '@fluentui/react-components'
import {
  ArrowClockwiseRegular, FolderOpenRegular, FolderAddRegular, HomeRegular, HistoryRegular,
  CheckmarkCircleRegular, FolderRegular,
} from '@fluentui/react-icons'
import { api } from './api'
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
import logo from './assets/logo.png'

type Tab = 'history' | 'commit'

function Welcome() {
  const { openRepo, notify } = useRepo()
  const [recent, setRecent] = useState<string[]>([])
  const [gitVersion, setGitVersion] = useState('')
  const info = useAppInfo()
  useEffect(() => {
    api.recentRepositories().then(r => setRecent(r ?? [])).catch(() => {})
    api.gitVersion().then(setGitVersion).catch(() => setGitVersion(''))
  }, [])
  const pick = async (init: boolean) => {
    const dir = await api.pickDirectory(init ? 'Choose folder for new repository' : 'Open repository').catch(() => '')
    if (!dir) return
    if (init) await api.initRepository(dir).then(() => openRepo(dir)).catch(e => notify(String(e), 'error'))
    else await openRepo(dir)
  }
  return (
    <div className="welcome">
      <div className="welcome-brand">
        <img src={logo} alt="" draggable={false} />
        <div>
          <Title1>{info?.name ?? 'Consen - Scribble'}</Title1>
          {info && <div className="about-version">Version {info.version}</div>}
        </div>
        <span className="welcome-about"><SavedPassphrasesButton /><AboutButton /></span>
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
            <Card key={r} size="small" appearance="subtle" onClick={() => openRepo(r)} className="recent-card">
              <CardHeader image={<FolderRegular fontSize={20} />}
                          header={<Text weight="semibold">{r.split(/[\\/]/).pop()}</Text>}
                          description={<Caption1 className="muted">{r}</Caption1>} />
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
        <StashMenu />
        <span className="spacer" />
        <Tooltip content="Refresh (F5)" relationship="label">
          <Button appearance="subtle" icon={<ArrowClockwiseRegular />} onClick={refresh} />
        </Tooltip>
        <SavedPassphrasesButton />
        <AboutButton />
      </header>
      <OperationBanner />
      <div className="body">
        <aside className="sidebar" style={{ width: sideW }}><BranchesSidebar /></aside>
        <Splitter dir="col" size={sideW} onChange={setSideW} initial={sideInit} min={160} minRest={400} />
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
    </div>
  )
}

function Shell() {
  const { root, toasterId, refresh, openRepo, closeRepo } = useRepo()
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const mod = (e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey
      if (e.key === 'F5') { e.preventDefault(); refresh() }
      else if (mod && e.key.toLowerCase() === 'o') { e.preventDefault(); void pickAndOpenRepo(openRepo) }
      else if (mod && e.key.toLowerCase() === 'w' && root) { e.preventDefault(); void closeRepo() }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [refresh, openRepo, closeRepo, root])
  return <>
    {root ? <Main /> : <Welcome />}
    <Toaster toasterId={toasterId} position="bottom-end" limit={5} />
    <AskpassHost />
  </>
}

export default function App() {
  return <RepoProvider><Shell /></RepoProvider>
}
