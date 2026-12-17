import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Button, Caption1, Card, CardHeader, Field, Input, MessageBar, MessageBarBody, Text, Tooltip,
} from '@fluentui/react-components'
import {
  AddRegular, ChevronDownRegular, ChevronRightRegular, FolderRegular, MoreHorizontalRegular, OpenRegular, PinOffRegular,
  PinRegular, WarningRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type Dashboard as DashboardModel, type DashboardData, type RecentRepoInfo } from '../../api'
import { ContextMenu, SEP, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import {
  addCategory, categoryNameError, dashboardSections, deleteCategory, forgetRepo, moveToCategory, parseCollapsed,
  renameCategory, toggleCollapsed, togglePin, type Section,
} from './dashboardModel'
import './dashboard.css'

const COLLAPSED_KEY = 'dashboard.collapsed'

type NameDialogState = { kind: 'new'; path?: string } | { kind: 'rename'; name: string }
interface MenuState { x: number; y: number; items: MenuItem[] }

/** The start page's repository list: pinned repositories, user categories and the rest of the recent list. */
export function Dashboard() {
  const { openRepo, notify } = useRepo()
  const [data, setData] = useState<DashboardData | null>(null)
  const [busy, setBusy] = useState(false)
  const [collapsed, setCollapsed] = useState<string[]>(() => parseCollapsed(localStorage.getItem(COLLAPSED_KEY)))
  const [menu, setMenu] = useState<MenuState | null>(null)
  const [nameDialog, setNameDialog] = useState<NameDialogState | null>(null)
  const [deleting, setDeleting] = useState<string | null>(null)
  const alive = useRef(true)
  const seq = useRef(0)

  // The newest request wins and nothing lands after unmount (no stale infos after a quick reopen).
  const load = useCallback(async () => {
    const mine = ++seq.current
    try {
      const d = await api.dashboardData()
      if (alive.current && mine === seq.current) setData(d)
    } catch (e) {
      if (alive.current && mine === seq.current) notify(errorMessage(e), 'error')
    }
  }, [notify])
  useEffect(() => {
    alive.current = true
    void load()
    return () => { alive.current = false }
  }, [load])

  /** Runs a change, tells the user if it failed, and reloads either way. */
  const act = async (fn: () => Promise<void>) => {
    setBusy(true)
    try { await fn() } catch (e) { notify(errorMessage(e), 'error') }
    await load()
    if (alive.current) setBusy(false)
  }
  const readOnly = data?.readOnly ?? false
  const dash: DashboardModel = data?.dashboard ?? { categories: [], pinned: [] }
  const save = (next: DashboardModel) => act(() => api.saveDashboard(next))

  const toggle = (id: string) => setCollapsed(c => {
    const next = toggleCollapsed(c, id)
    localStorage.setItem(COLLAPSED_KEY, JSON.stringify(next))
    return next
  })
  const forget = (path: string) => act(async () => {
    await api.removeRecentRepository(path)
    if (!readOnly) await api.saveDashboard(forgetRepo(dash, path))
  })

  const repoItems = (r: RecentRepoInfo): MenuItem[] => {
    const pinned = dash.pinned.includes(r.path)
    const current = dash.categories.find(c => c.repos.includes(r.path))?.name ?? null
    const move: MenuItem[] = [
      ...dash.categories.map(c => ({ label: c.name, checked: c.name === current, onClick: () => void save(moveToCategory(dash, r.path, c.name)) })),
      ...(dash.categories.length > 0 ? [SEP] : []),
      { label: 'New category…', icon: <AddRegular />, onClick: () => setNameDialog({ kind: 'new', path: r.path }) },
      ...(current !== null ? [SEP, { label: 'Remove from its category', onClick: () => void save(moveToCategory(dash, r.path, null)) }] : []),
    ]
    return [
      { label: 'Open', bold: true, icon: <OpenRegular />, disabled: r.missing, onClick: () => void openRepo(r.path) },
      { label: pinned ? 'Unpin' : 'Pin', icon: pinned ? <PinOffRegular /> : <PinRegular />, disabled: readOnly, onClick: () => void save(togglePin(dash, r.path)) },
      { label: 'Move to category', disabled: readOnly, onClick: () => {}, children: move },
      SEP,
      { label: 'Remove from list', danger: true, onClick: () => void forget(r.path) },
    ]
  }
  const categoryItems = (name: string): MenuItem[] => [
    { label: 'Rename…', disabled: readOnly, onClick: () => setNameDialog({ kind: 'rename', name }) },
    { label: 'Delete…', danger: true, disabled: readOnly, onClick: () => setDeleting(name) },
  ]

  const sections = data ? dashboardSections(dash, data.recent, data.infos) : []
  return (
    <div className="dash">
      {data?.warning && (
        <MessageBar intent="warning"><MessageBarBody className="remote-error">{data.warning}</MessageBarBody></MessageBar>
      )}
      <div className="dash-bar">
        <span className="dash-spacer" />
        <Button size="small" icon={<AddRegular />} disabled={readOnly || busy || !data} onClick={() => setNameDialog({ kind: 'new' })}>New category…</Button>
      </div>
      {sections.map(s => (
        <SectionView key={s.id} section={s} collapsed={collapsed.includes(s.id)} onToggle={() => toggle(s.id)}
                     onOpen={r => { if (!r.missing) void openRepo(r.path) }}
                     onRepoMenu={(r, x, y) => setMenu({ x, y, items: repoItems(r) })}
                     onCategoryMenu={s.kind === 'category' ? (x, y) => setMenu({ x, y, items: categoryItems(s.title) }) : undefined} />
      ))}
      {menu && <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />}
      {nameDialog && data && (
        <NameDialog
          title={nameDialog.kind === 'new' ? 'New category' : 'Rename category'}
          okLabel={nameDialog.kind === 'new' ? 'Create' : 'Rename'}
          initial={nameDialog.kind === 'rename' ? nameDialog.name : ''}
          error={name => categoryNameError(dash, name, nameDialog.kind === 'rename' ? nameDialog.name : undefined)}
          onSubmit={async name => {
            const next = nameDialog.kind === 'rename' ? renameCategory(dash, nameDialog.name, name)
              : nameDialog.path ? moveToCategory(addCategory(dash, name), nameDialog.path, name.trim()) : addCategory(dash, name)
            await api.saveDashboard(next)
            await load()
          }}
          onClose={() => setNameDialog(null)} />
      )}
      {deleting !== null && (
        <ConfirmDialog title="Delete category" okLabel="Delete" danger
                       text={`Delete the category "${deleting}"? The repositories in it are not deleted; they go back to the recent list if they are in it.`}
                       onOk={() => void save(deleteCategory(dash, deleting))} onClose={() => setDeleting(null)} />
      )}
    </div>
  )
}

function SectionView({ section, collapsed, onToggle, onOpen, onRepoMenu, onCategoryMenu }: {
  section: Section; collapsed: boolean; onToggle: () => void; onOpen: (r: RecentRepoInfo) => void
  onRepoMenu: (r: RecentRepoInfo, x: number, y: number) => void; onCategoryMenu?: (x: number, y: number) => void
}) {
  const body = `dash-body-${section.id}`
  return (
    <section className="dash-section">
      <div className="dash-head" onContextMenu={e => { if (onCategoryMenu) { e.preventDefault(); onCategoryMenu(e.clientX, e.clientY) } }}>
        <button type="button" className="dash-toggle" aria-expanded={!collapsed} aria-controls={body} onClick={onToggle}>
          {collapsed ? <ChevronRightRegular /> : <ChevronDownRegular />}
          <Text weight="semibold" size={400}>{section.title}</Text>
          <Caption1 className="muted">{section.repos.length}</Caption1>
        </button>
        {onCategoryMenu && (
          <Tooltip content="Category actions" relationship="label">
            <Button appearance="subtle" size="small" icon={<MoreHorizontalRegular />}
                    onClick={e => { const b = e.currentTarget.getBoundingClientRect(); onCategoryMenu(b.left, b.bottom) }} />
          </Tooltip>
        )}
      </div>
      {!collapsed && (
        <div className="recent" id={body}>
          {section.repos.length === 0 && <Caption1 className="muted dash-empty">No repositories. Use a repository's … menu to move it here.</Caption1>}
          {section.repos.map(r => (
            <Card key={r.path} size="small" appearance="subtle" className={r.missing ? 'recent-card missing' : 'recent-card'}
                  onClick={() => onOpen(r)} onContextMenu={e => { e.preventDefault(); onRepoMenu(r, e.clientX, e.clientY) }}
                  title={r.missing ? 'Folder not found — it was moved or deleted' : r.path}>
              <CardHeader image={r.missing ? <WarningRegular fontSize={20} /> : <FolderRegular fontSize={20} />}
                          header={<Text weight="semibold">{r.path.split(/[\\/]/).pop()}
                            {r.missing ? <Caption1 className="recent-tag"> — folder not found</Caption1>
                              : r.branch && <Caption1 className="muted"> · {r.branch}</Caption1>}</Text>}
                          description={<Caption1 className="recent-path">{r.path}</Caption1>}
                          action={
                            <Tooltip content="Actions" relationship="label">
                              <Button appearance="subtle" size="small" icon={<MoreHorizontalRegular />} className="recent-remove"
                                      onClick={e => { e.stopPropagation(); const b = e.currentTarget.getBoundingClientRect(); onRepoMenu(r, b.left, b.bottom) }} />
                            </Tooltip>
                          } />
            </Card>
          ))}
        </div>
      )}
    </section>
  )
}

/** Asks for a category name. A close while saving does nothing; a failed save stays open with the error. */
function NameDialog({ title, okLabel, initial, error, onSubmit, onClose }: {
  title: string; okLabel: string; initial: string; error: (name: string) => string | null
  onSubmit: (name: string) => Promise<void>; onClose: () => void
}) {
  const [name, setName] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState('')
  const problem = error(name)
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (problem !== null || busy) return
    setBusy(true); setFailure('')
    try {
      await onSubmit(name)
      onClose()
    } catch (e) {
      setFailure(errorMessage(e))
      setBusy(false)
    }
  }
  return (
    <Dialog title={title} ignoreBackdropClick onClose={close} actions={<>
      <Button disabled={busy} onClick={close}>Cancel</Button>
      <Button appearance="primary" disabled={problem !== null || busy} onClick={() => void submit()}>{okLabel}</Button>
    </>}>
      <Field label="Name" validationState={name !== '' && problem !== null ? 'error' : 'none'} validationMessage={name !== '' ? problem ?? undefined : undefined}>
        <Input autoFocus value={name} disabled={busy} onChange={(_, d) => setName(d.value)} onKeyDown={enterToSubmit(() => void submit())} />
      </Field>
      {failure && <MessageBar intent="error"><MessageBarBody className="remote-error">{failure}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}
