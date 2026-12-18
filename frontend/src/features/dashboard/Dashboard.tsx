import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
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
  removeBlockedReason, renameCategory, renameCollapsed, toggleCollapsed, togglePin, type Section,
} from './dashboardModel'
import './dashboard.css'

const COLLAPSED_KEY = 'dashboard.collapsed'

type NameDialogState = { kind: 'new'; path?: string } | { kind: 'rename'; name: string }
interface MenuState { x: number; y: number; items: MenuItem[] }

/** The start page's repository list: pinned repositories, user categories and the rest of the recent list. */
export function Dashboard() {
  const { t } = useTranslation()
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

  const readOnly = data?.readOnly ?? false
  const dash: DashboardModel = data?.dashboard ?? { categories: [], pinned: [] }
  // Every change is built from the latest dashboard (a ref), never from a render that may be older.
  const latest = useRef(dash)
  latest.current = dash
  const saving = useRef(false)

  /**
   * Applies `build(latest)` locally, saves it, runs `after` (only when the save worked) and reloads. Another change
   * while one is in flight is refused (the menus are disabled then). A failed save reloads, so the screen never keeps
   * showing something that was not saved, and then throws.
   */
  const save = async (build: (d: DashboardModel) => DashboardModel, after?: () => Promise<void>) => {
    if (saving.current) throw new Error(t('dashboard.saving'))
    saving.current = true
    setBusy(true)
    const next = build(latest.current)
    latest.current = next
    setData(d => d && { ...d, dashboard: next })
    try {
      await api.saveDashboard(next)
      if (after) await after()
    } finally {
      await load()
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }
  /** `save` for the menus: a failure is notified. */
  const edit = async (build: (d: DashboardModel) => DashboardModel, after?: () => Promise<void>) => {
    try { await save(build, after) } catch (e) { notify(errorMessage(e), 'error') }
  }
  const locked = readOnly || busy

  const toggle = (id: string) => setCollapsed(c => {
    const next = toggleCollapsed(c, id)
    localStorage.setItem(COLLAPSED_KEY, JSON.stringify(next))
    return next
  })
  const rename = (from: string, to: string) => setCollapsed(c => {
    const next = renameCollapsed(c, from, to)
    localStorage.setItem(COLLAPSED_KEY, JSON.stringify(next))
    return next
  })
  const forget = async (path: string) => {
    const drop = () => api.removeRecentRepository(path)
    if (!readOnly) { await edit(d => forgetRepo(d, path), drop); return }
    // Read-only: only the recent list changes (the menu item is disabled for pinned or categorised repositories).
    try { await drop() } catch (e) { notify(errorMessage(e), 'error') }
    await load()
  }

  const repoItems = (r: RecentRepoInfo): MenuItem[] => {
    const pinned = dash.pinned.includes(r.path)
    const current = dash.categories.find(c => c.repos.includes(r.path))?.name ?? null
    const move: MenuItem[] = [
      ...dash.categories.map(c => ({ label: c.name, checked: c.name === current, disabled: locked, onClick: () => void edit(d => moveToCategory(d, r.path, c.name)) })),
      ...(dash.categories.length > 0 ? [SEP] : []),
      { label: t('dashboard.newCategory'), icon: <AddRegular />, disabled: locked, onClick: () => setNameDialog({ kind: 'new', path: r.path }) },
      ...(current !== null ? [SEP, { label: t('dashboard.removeFromCategory'), disabled: locked, onClick: () => void edit(d => moveToCategory(d, r.path, null)) }] : []),
    ]
    const blocked = removeBlockedReason(dash, r.path, readOnly)
    return [
      { label: t('dashboard.open'), bold: true, icon: <OpenRegular />, disabled: r.missing, onClick: () => void openRepo(r.path) },
      { label: pinned ? t('dashboard.unpin') : t('dashboard.pin'), icon: pinned ? <PinOffRegular /> : <PinRegular />, disabled: locked, onClick: () => void edit(d => togglePin(d, r.path)) },
      { label: t('dashboard.moveToCategory'), disabled: locked, onClick: () => {}, children: move },
      SEP,
      { label: t('dashboard.removeFromDashboard'), danger: true, disabled: busy || blocked !== null, shortcut: blocked ?? undefined, onClick: () => void forget(r.path) },
    ]
  }
  const categoryItems = (name: string): MenuItem[] => [
    { label: t('dashboard.rename'), disabled: locked, onClick: () => setNameDialog({ kind: 'rename', name }) },
    { label: t('dashboard.deleteCategory'), danger: true, disabled: locked, onClick: () => setDeleting(name) },
  ]
  const newCategory = (
    <Button size="small" icon={<AddRegular />} disabled={locked || !data} onClick={() => setNameDialog({ kind: 'new' })}>{t('dashboard.newCategory')}</Button>
  )

  const sections = data ? dashboardSections(dash, data.recent, data.infos) : []
  const hasRecent = sections.some(s => s.kind === 'recent')
  return (
    <div className="dash">
      {data?.warning && (
        <MessageBar intent="warning"><MessageBarBody className="remote-error">{data.warning}</MessageBarBody></MessageBar>
      )}
      {!hasRecent && <div className="dash-bar"><span className="dash-spacer" />{newCategory}</div>}
      {sections.map(s => (
        <SectionView key={s.id} section={s} collapsed={collapsed.includes(s.id)} onToggle={() => toggle(s.id)}
                     onOpen={r => { if (!r.missing) void openRepo(r.path) }}
                     onRepoMenu={(r, x, y) => setMenu({ x, y, items: repoItems(r) })}
                     onCategoryMenu={s.kind === 'category' ? (x, y) => setMenu({ x, y, items: categoryItems(s.title) }) : undefined}
                     extra={s.kind === 'recent' ? newCategory : undefined} />
      ))}
      {menu && <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />}
      {nameDialog && data && (
        <NameDialog
          title={nameDialog.kind === 'new' ? t('dashboard.newCategoryTitle') : t('dashboard.renameTitle')}
          okLabel={nameDialog.kind === 'new' ? t('dashboard.create') : t('dashboard.renameOk')}
          initial={nameDialog.kind === 'rename' ? nameDialog.name : ''}
          locked={locked}
          error={name => categoryNameError(dash, name, nameDialog.kind === 'rename' ? nameDialog.name : undefined)}
          onSubmit={async name => {
            await save(d => nameDialog.kind === 'rename' ? renameCategory(d, nameDialog.name, name)
              : nameDialog.path ? moveToCategory(addCategory(d, name), nameDialog.path, name.trim()) : addCategory(d, name))
            if (nameDialog.kind === 'rename') rename(nameDialog.name, name)
          }}
          onClose={() => setNameDialog(null)} />
      )}
      {deleting !== null && (
        <ConfirmDialog title={t('dashboard.deleteCategory')} okLabel={t('dashboard.deleteCategory')} danger disabled={locked}
                       text={t('dashboard.deleteText', { name: deleting })}
                       onOk={() => void edit(d => deleteCategory(d, deleting))} onClose={() => setDeleting(null)} />
      )}
    </div>
  )
}

function SectionView({ section, collapsed, onToggle, onOpen, onRepoMenu, onCategoryMenu, extra }: {
  section: Section; collapsed: boolean; onToggle: () => void; onOpen: (r: RecentRepoInfo) => void
  onRepoMenu: (r: RecentRepoInfo, x: number, y: number) => void; onCategoryMenu?: (x: number, y: number) => void
  extra?: ReactNode
}) {
  const { t } = useTranslation()
  const body = `dash-body-${section.id}`
  return (
    <section className="dash-section">
      <div className="dash-head" onContextMenu={e => { if (onCategoryMenu) { e.preventDefault(); onCategoryMenu(e.clientX, e.clientY) } }}>
        <button type="button" className="dash-toggle" aria-expanded={!collapsed} aria-controls={body} onClick={onToggle}>
          {collapsed ? <ChevronRightRegular /> : <ChevronDownRegular />}
          <Text weight="semibold" size={400}>{section.kind === 'category' ? section.title : section.kind === 'pinned' ? t('dashboard.pinned') : t('dashboard.recent')}</Text>
          <Caption1 className="muted">{section.repos.length}</Caption1>
        </button>
        {extra}
        {onCategoryMenu && (
          <Tooltip content={t('dashboard.categoryActions')} relationship="label">
            <Button appearance="subtle" size="small" icon={<MoreHorizontalRegular />}
                    onClick={e => { const b = e.currentTarget.getBoundingClientRect(); onCategoryMenu(b.left, b.bottom) }} />
          </Tooltip>
        )}
      </div>
      {!collapsed && (
        <div className="recent" id={body}>
          {section.repos.length === 0 && <Caption1 className="muted dash-empty">{t('dashboard.empty')}</Caption1>}
          {section.repos.map(r => (
            <Card key={r.path} size="small" appearance="subtle" className={r.missing ? 'recent-card missing' : 'recent-card'}
                  onClick={() => onOpen(r)} onContextMenu={e => { e.preventDefault(); onRepoMenu(r, e.clientX, e.clientY) }}
                  title={r.missing ? t('dashboard.missingTip') : r.path}>
              <CardHeader image={r.missing ? <WarningRegular fontSize={20} /> : <FolderRegular fontSize={20} />}
                          header={<Text weight="semibold">{r.path.split(/[\\/]/).pop()}
                            {r.missing ? <Caption1 className="recent-tag">{` ${t('dashboard.missingTag')}`}</Caption1>
                              : r.branch && <Caption1 className="muted"> · {r.branch}</Caption1>}</Text>}
                          description={<Caption1 className="recent-path">{r.path}</Caption1>}
                          action={
                            <Tooltip content={t('dashboard.actions')} relationship="label">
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
function NameDialog({ title, okLabel, initial, locked, error, onSubmit, onClose }: {
  title: string; okLabel: string; initial: string; locked: boolean; error: (name: string) => string | null
  onSubmit: (name: string) => Promise<void>; onClose: () => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState('')
  const problem = error(name)
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (problem !== null || busy || locked) return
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
      <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={problem !== null || busy || locked} onClick={() => void submit()}>{okLabel}</Button>
    </>}>
      <Field label={t('dashboard.name')} validationState={name !== '' && problem !== null ? 'error' : 'none'} validationMessage={name !== '' ? problem ?? undefined : undefined}>
        <Input autoFocus value={name} disabled={busy} onChange={(_, d) => setName(d.value)} onKeyDown={enterToSubmit(() => void submit())} />
      </Field>
      {failure && <MessageBar intent="error"><MessageBarBody className="remote-error">{failure}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}
