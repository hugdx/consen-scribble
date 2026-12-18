import { useCallback, useEffect, useMemo, useRef, useState, type ReactElement, type ReactNode } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import {
  Button, Checkbox, CounterBadge, Field, Input, Textarea, Tooltip, Tree, TreeItem, TreeItemLayout,
} from '@fluentui/react-components'
import {
  AddRegular, ArchiveRegular, ArrowDownRegular, ArrowUpRegular, BoxMultipleRegular, BranchRegular, CheckmarkCircleFilled,
  CloudRegular, CopyRegular, FolderMultipleRegular, FolderRegular, LockClosedRegular, SearchRegular, TagRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type Branch, type Remote, type Stash, type Submodule, type Tag, type Worktree } from '../../api'
import { ContextMenu, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { PushDialog } from '../remote/PushDialog'
import { groupRemoteBranches } from './branchGroups'
import { DeleteBranchesDialog } from './DeleteBranchesDialog'
import { UpstreamDialog } from './UpstreamDialog'
import { VerifyTagDialog } from './VerifyTagDialog'
import { RenameBranchDialog } from './RenameBranchDialog'
import { RebaseDialog } from '../rebase/RebaseDialog'
import { MergeDialog } from '../../components/MergeDialog'
import { useOp } from './useOp'
import { mergeOutcome } from './opOutcome'
import { DeleteBranchDialog, useDeleteBranchOpener } from './DeleteBranchDialog'
import { CreateBranchDialog } from './CreateBranchDialog'
import { useCheckout } from './checkoutStore'
import { DeleteTagDialog } from './DeleteTagDialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { AddSubmoduleDialog } from '../submodules/AddSubmoduleDialog'
import { ManageSubmodulesDialog } from '../submodules/ManageSubmodulesDialog'
import { RemoveSubmoduleConfirm, useOpenSubmoduleParent, useRemoveSubmodule, useSubmodules, useUpdateSubmodules } from '../submodules/SubmodulesShared'
import { DEFAULT_UPDATE_FORM, nestingLevel, scopedValue, statusLabel, updateOptions, type Scoped } from '../submodules/submoduleText'
import { AddWorktreeDialog, LockWorktreeDialog, MoveWorktreeDialog, PruneWorktreesFlow, RemoveWorktreeFlow } from '../worktrees/WorktreeDialogs'
import { worktreeLabel, worktreeMenuModel } from '../worktrees/worktreeText'
import './branches.css'

interface TreeNode { name: string; path: string; children: Map<string, TreeNode>; item?: Branch | Tag }

function buildTree<T extends { name: string }>(items: T[], nameOf: (i: T) => string): TreeNode {
  const root: TreeNode = { name: '', path: '', children: new Map() }
  for (const it of items) {
    let node = root
    const parts = nameOf(it).split('/')
    parts.forEach((p, i) => {
      const path = parts.slice(0, i + 1).join('/')
      let c = node.children.get(p)
      if (!c) { c = { name: p, path, children: new Map() }; node.children.set(p, c) }
      node = c
    })
    node.item = it as unknown as Branch | Tag
  }
  return root
}

type DialogState =
  | { kind: 'create'; start: string }
  | { kind: 'rename'; branch: string }
  | { kind: 'merge'; branch: string }
  | { kind: 'rebase'; branch: string }
  | { kind: 'stash' }
  | { kind: 'delete'; branch: string; remote?: boolean; autoStart?: boolean }
  | { kind: 'dropStash'; stash: Stash }
  | { kind: 'deleteTag'; tag: string }
  | { kind: 'push'; branch: string }
  | { kind: 'upstream'; branch: string }
  | { kind: 'deleteMany'; initial: string[] }
  | { kind: 'verifyTag'; tag: string }
  | { kind: 'addSubmodule' }
  | { kind: 'manageSubmodules' }
  | { kind: 'removeSubmodule'; submodule: Submodule }
  | { kind: 'addWorktree' }
  | { kind: 'moveWorktree'; worktree: Worktree }
  | { kind: 'lockWorktree'; worktree: Worktree }
  | { kind: 'removeWorktree'; worktree: Worktree; skip: boolean }
  | { kind: 'pruneWorktrees' }

interface SidebarData { branches: Branch[]; tags: Tag[]; stashes: Stash[]; remotes: Remote[]; worktrees: Worktree[] }
const EMPTY_SIDEBAR: SidebarData = { branches: [], tags: [], stashes: [], remotes: [], worktrees: [] }

/** A leaf's visual content plus its row handlers; `renderTree` decides whether it becomes a leaf or a branch item. */
interface LeafSpec { key: string; layout: ReactNode; title?: string; onDoubleClick?: () => void; onContextMenu?: (e: React.MouseEvent) => void }

export function BranchesSidebar() {
  const { t } = useTranslation()
  const { root, revision, run, notify, openRepo } = useRepo()
  const askRemoveWorktree = useConfirm('removeWorktree')
  const askDropStash = useConfirm('dropStash')
  const openDeleteBranch = useDeleteBranchOpener((name, remote, autoStart) => setDlg({ kind: 'delete', branch: name, remote, autoStart }))
  const removeSub = useRemoveSubmodule()
  const { list: submodules } = useSubmodules()
  const updateSubmodules = useUpdateSubmodules()
  const openSubmoduleParent = useOpenSubmoduleParent()
  // One value tagged with the repository it was loaded for: after a switch nothing of the previous repository renders.
  const [sidebarData, setSidebarData] = useState<Scoped<SidebarData> | null>(null)
  const { branches, tags, stashes, remotes, worktrees } = scopedValue(sidebarData, root, EMPTY_SIDEBAR)
  const worktreeError = useRef<Scoped<string>>({ root: '', value: '' }) // the last load failure shown per repository, so a refresh does not repeat the toast
  const [filter, setFilter] = useState('')
  // Remotes, Tags, Submodules and Worktrees start closed; they open only when clicked.
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set(['remotes', 'tags', 'submodules', 'worktrees']))
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[] } | null>(null)
  const [dlg, setDlg] = useState<DialogState | null>(null)
  const dontAskDrop = useDontAskAgain('dropStash', dlg?.kind === 'dropStash')

  useEffect(() => {
    let alive = true
    let worktreesFailed = ''
    const loadedRoot = root
    // The worktree list is secondary: on failure the rest still loads and the error is reported once.
    const loadWorktrees = api.listWorktrees().catch(e => { worktreesFailed = errorMessage(e); return [] as Worktree[] })
    Promise.all([api.listBranches(), api.listTags(), api.listStashes(), api.listRemotes().catch(() => [] as Remote[]), loadWorktrees])
      .then(([b, tg, s, r, w]) => {
        if (!alive) return
        setSidebarData({ root: loadedRoot, value: { branches: b ?? [], tags: tg ?? [], stashes: s ?? [], remotes: r ?? [], worktrees: w ?? [] } })
        if (worktreesFailed !== '' && worktreesFailed !== scopedValue(worktreeError.current, loadedRoot, '')) notify(worktreesFailed, 'error')
        worktreeError.current = { root: loadedRoot, value: worktreesFailed }
      })
      .catch(e => notify(errorMessage(e), 'error'))
    return () => { alive = false }
  }, [root, revision, notify])

  const current = branches.find(b => b.isCurrent)?.name
  const q = filter.trim().toLowerCase()
  const match = (s: string) => !q || s.toLowerCase().includes(q)

  const setOpen = (key: string, open: boolean) => setCollapsed(c => {
    const n = new Set(c); if (open) n.delete(key); else n.add(key); return n
  })
  const openProps = (key: string) => ({
    open: !collapsed.has(key),
    onOpenChange: (_: unknown, d: { open: boolean }) => setOpen(key, d.open),
  })

  const op = useOp()

  const checkout = useCheckout()

  const openMenu = (e: React.MouseEvent, items: MenuItem[]) => {
    e.preventDefault(); e.stopPropagation()
    setMenu({ x: e.clientX, y: e.clientY, items })
  }

  const copyName = (name: string): MenuItem => ({
    label: t('branches.sidebar.copyName'), icon: <CopyRegular />,
    onClick: () => { navigator.clipboard?.writeText(name).then(() => notify(t('branches.sidebar.copied', { name })), () => notify(t('branches.sidebar.copyFailed'), 'error')) },
  })

  const localMenu = (b: Branch): MenuItem[] => [
    { label: t('branches.sidebar.checkout'), onClick: () => checkout(b.name) },
    { label: t('branches.sidebar.mergeInto'), onClick: () => setDlg({ kind: 'merge', branch: b.name }) },
    { label: t('branches.sidebar.rebaseOnto'), onClick: () => setDlg({ kind: 'rebase', branch: b.name }) },
    { label: t('branches.sidebar.createFrom'), onClick: () => setDlg({ kind: 'create', start: b.name }) },
    { label: t('branches.sidebar.push'), onClick: () => setDlg({ kind: 'push', branch: b.name }) },
    { label: t('branches.sidebar.setUpstream'), onClick: () => setDlg({ kind: 'upstream', branch: b.name }) },
    ...(b.upstream ? [{ label: t('branches.sidebar.unsetUpstream'), onClick: () => { void run(() => api.unsetUpstream(b.name)) } }] : []),
    { label: t('branches.sidebar.rename'), onClick: () => setDlg({ kind: 'rename', branch: b.name }) },
    { label: t('branches.sidebar.delete'), danger: true, onClick: () => setDlg({ kind: 'deleteMany', initial: [b.name] }) },
    { label: '', sep: true, onClick: () => {} },
    copyName(b.name),
  ]
  const remoteMenu = (b: Branch): MenuItem[] => [
    { label: t('branches.sidebar.checkoutTracking'), onClick: () => checkout(b.name) },
    { label: t('branches.sidebar.mergeInto'), onClick: () => setDlg({ kind: 'merge', branch: b.name }) },
    { label: t('branches.sidebar.rebaseOnto'), onClick: () => setDlg({ kind: 'rebase', branch: b.name }) },
    { label: t('branches.sidebar.createLocal'), onClick: () => setDlg({ kind: 'create', start: b.name }) },
    ...(b.name.endsWith('/HEAD') ? [] : [{ label: t('branches.sidebar.deleteOnRemote'), danger: true, onClick: () => openDeleteBranch(b.name, true) }]),
    { label: '', sep: true, onClick: () => {} },
    copyName(b.name),
  ]
  const tagMenu = (tg: Tag): MenuItem[] => [
    { label: t('branches.sidebar.checkoutDetached'), onClick: () => checkout(tg.name) },
    { label: t('branches.sidebar.verifySignature'), onClick: () => setDlg({ kind: 'verifyTag', tag: tg.name }) },
    { label: t('branches.sidebar.delete'), danger: true, onClick: () => setDlg({ kind: 'deleteTag', tag: tg.name }) },
    { label: '', sep: true, onClick: () => {} },
    copyName(tg.name),
  ]
  const stashMenu = (s: Stash): MenuItem[] => [
    { label: t('branches.sidebar.apply'), onClick: () => op(() => api.stashApply(s.index, false, false), 'Stash apply' /* English: opOutcome builds an English sentence */) },
    { label: t('branches.sidebar.pop'), onClick: () => op(() => api.stashApply(s.index, true, false), 'Stash pop' /* English: opOutcome builds an English sentence */) },
    { label: t('branches.sidebar.drop'), danger: true, onClick: () => askDropStash(() => setDlg({ kind: 'dropStash', stash: s }), () => { void run(() => api.stashDrop(s.index)) }) },
  ]

  const submoduleMenu = (s: Submodule): MenuItem[] => {
    const initialized = s.status !== 'uninitialized'
    const direct = s.parent === ''
    return [
      { label: t('branches.sidebar.open'), bold: true, disabled: !initialized, onClick: () => { void openRepo(s.fullPath) } },
      ...(direct ? [] : [{ label: t('branches.sidebar.openParent', { parent: s.parent }), onClick: () => openSubmoduleParent(s) }]),
      ...(direct ? [
        { label: t('branches.sidebar.update'), disabled: !initialized, onClick: () => updateSubmodules(updateOptions({ ...DEFAULT_UPDATE_FORM, init: false }, [s.path])) },
        ...(initialized ? [] : [{ label: t('branches.sidebar.initUpdate'), onClick: () => updateSubmodules(updateOptions(DEFAULT_UPDATE_FORM, [s.path])) }]),
        { label: t('branches.sidebar.remove'), danger: true, onClick: () => removeSub.ask(s, () => setDlg({ kind: 'removeSubmodule', submodule: s })) },
      ] : []),
      { label: '', sep: true, onClick: () => {} },
      { label: t('branches.sidebar.manageSubmodules'), onClick: () => setDlg({ kind: 'manageSubmodules' }) },
    ]
  }

  const worktreeMenu = (w: Worktree): MenuItem[] => worktreeMenuModel(w).map(m => ({
    label: t(`worktrees.menu.${m.id}`), disabled: m.disabled, bold: m.id === 'open', danger: m.id === 'remove',
    onClick: () => {
      switch (m.id) {
        case 'open': void openRepo(w.path); break
        case 'copyPath': navigator.clipboard?.writeText(w.path).then(() => notify(t('branches.sidebar.copiedPath')), () => notify(t('branches.sidebar.copyFailed'), 'error')); break
        case 'lock': setDlg({ kind: 'lockWorktree', worktree: w }); break
        case 'unlock': void run(() => api.unlockWorktree(w.path).then(() => true)).then(ok => { if (ok) notify(t('branches.sidebar.unlocked', { path: w.path })) }); break
        case 'move': setDlg({ kind: 'moveWorktree', worktree: w }); break
        case 'remove': askRemoveWorktree(() => setDlg({ kind: 'removeWorktree', worktree: w, skip: false }), () => setDlg({ kind: 'removeWorktree', worktree: w, skip: true })); break
      }
    },
  }))

  /** Renders the children of `node` as Fluent TreeItems (folders become collapsible branch items). */
  const renderTree = (node: TreeNode, keyPrefix: string, leafOf: (n: TreeNode) => LeafSpec): ReactNode[] => {
    const entries = [...node.children.values()].sort((a, b) => {
      const af = a.children.size > 0 && !a.item, bf = b.children.size > 0 && !b.item
      if (af !== bf) return af ? -1 : 1
      return a.name.localeCompare(b.name)
    })
    return entries.map(n => {
      const key = `${keyPrefix}/${n.path}`
      const hasKids = n.children.size > 0
      if (n.item) {
        const leaf = leafOf(n)
        return (
          <TreeItem key={leaf.key} value={leaf.key} itemType={hasKids ? 'branch' : 'leaf'} {...(hasKids ? openProps(key) : {})}
                    title={leaf.title} onContextMenu={leaf.onContextMenu}
                    onDoubleClick={leaf.onDoubleClick && (e => { e.stopPropagation(); leaf.onDoubleClick?.() })}>
            {leaf.layout}
            {hasKids && <Tree>{renderTree(n, keyPrefix, leafOf)}</Tree>}
          </TreeItem>)
      }
      return (
        <TreeItem key={key} value={key} itemType="branch" {...openProps(key)}>
          <TreeItemLayout className="branches-folder" iconBefore={<FolderRegular />}>{n.name}</TreeItemLayout>
          <Tree>{renderTree(n, keyPrefix, leafOf)}</Tree>
        </TreeItem>)
    })
  }

  const branchLeaf = (n: TreeNode): LeafSpec => {
    const b = n.item as Branch
    return {
      key: b.fullName,
      title: `${b.name}\n${b.subject}${b.upstreamGone ? `\n${t('branches.sidebar.upstreamGone', { upstream: b.upstream })}` : ''}`,
      onDoubleClick: () => checkout(b.name),
      onContextMenu: e => openMenu(e, b.isRemote ? remoteMenu(b) : localMenu(b)),
      layout: (
        <TreeItemLayout className={b.isCurrent ? 'branches-current' : undefined}
          iconBefore={b.isCurrent ? <CheckmarkCircleFilled /> : <BranchRegular />}
          aside={(b.ahead > 0 || b.behind > 0 || b.upstreamGone) ? (
            <span className="branches-aside">
              {b.upstreamGone && <span className="branches-gone">{t('branches.sidebar.gone')}</span>}
              {b.ahead > 0 && <span className="branches-ahead"><ArrowUpRegular />{b.ahead}</span>}
              {b.behind > 0 && <span className="branches-behind"><ArrowDownRegular />{b.behind}</span>}
            </span>) : undefined}>
          {n.name}
        </TreeItemLayout>),
    }
  }

  const local = useMemo(() => buildTree(branches.filter(b => !b.isRemote && match(b.name)), b => b.name), [branches, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const remoteGroups = useMemo(() => {
    const names = remotes.map(r => r.name)
    return groupRemoteBranches(branches.filter(b => b.isRemote && match(b.name)), names).map(g => {
      const shortOf = new Map(g.branches.map(x => [x.branch, x.short]))
      return { remote: g.remote, count: g.branches.length, tree: buildTree(g.branches.map(x => x.branch), b => shortOf.get(b) ?? b.name) }
    })
  }, [branches, remotes, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const tagTree = useMemo(() => buildTree(tags.filter(x => match(x.name)), x => x.name), [tags, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const shownStashes = stashes.filter(s => match(s.message) || match(s.ref))
  const shownSubmodules = submodules.filter(s => match(s.path))
  const shownWorktrees = worktrees.filter(w => match(worktreeLabel(w)) || match(w.path))

  const section = (key: string, title: string, icon: ReactElement, count: number, body: ReactNode, onContextMenu?: (e: React.MouseEvent) => void) => (
    <TreeItem key={key} value={key} itemType="branch" {...openProps(key)}>
      <TreeItemLayout className="branches-section-title" iconBefore={icon} onContextMenu={onContextMenu}
        aside={<CounterBadge count={count} showZero size="small" appearance="ghost" color="informative" />}>
        {title}
      </TreeItemLayout>
      <Tree>
        {count === 0
          ? <TreeItem value={`${key}:empty`} itemType="leaf"><TreeItemLayout className="branches-empty">{t('branches.sidebar.none')}</TreeItemLayout></TreeItem>
          : body}
      </Tree>
    </TreeItem>
  )

  const localCount = branches.filter(b => !b.isRemote && match(b.name)).length
  const remoteCount = remoteGroups.reduce((n, g) => n + g.count, 0)

  return (
    <div className="branches-root" onContextMenu={e => e.preventDefault()}>
      <div className="branches-head">
        <Input className="branches-filter" size="small" placeholder={t('branches.sidebar.filter')} contentBefore={<SearchRegular />}
               value={filter} onChange={(_, d) => setFilter(d.value)} />
        <Tooltip content={t('branches.sidebar.newBranch')} relationship="label">
          <Button size="small" appearance="subtle" icon={<AddRegular />} onClick={() => setDlg({ kind: 'create', start: '' })}>{t('branches.sidebar.branchButton')}</Button>
        </Tooltip>
        <Tooltip content={t('branches.sidebar.stashChanges')} relationship="label">
          <Button size="small" appearance="subtle" icon={<ArchiveRegular />} onClick={() => setDlg({ kind: 'stash' })}>{t('branches.sidebar.stashButton')}</Button>
        </Tooltip>
      </div>
      <div className="branches-scroll">
        <Tree size="small" aria-label={t('branches.sidebar.treeLabel')}>
          {section('local', t('branches.sidebar.localBranches'), <BranchRegular />, localCount, renderTree(local, 'local', branchLeaf),
            e => openMenu(e, [{ label: t('branches.sidebar.deleteBranches'), danger: true, onClick: () => setDlg({ kind: 'deleteMany', initial: [] }) }]))}
          {section('remotes', t('branches.sidebar.remotes'), <CloudRegular />, remoteCount, remoteGroups.map(g => {
            const key = `remote:${g.remote}`
            return (
              <TreeItem key={key} value={key} itemType="branch" {...openProps(key)}>
                <TreeItemLayout className="branches-folder" iconBefore={<CloudRegular />}>{g.remote}</TreeItemLayout>
                <Tree>{renderTree(g.tree, key, branchLeaf)}</Tree>
              </TreeItem>)
          }))}
          {section('tags', t('branches.sidebar.tags'), <TagRegular />, tags.filter(x => match(x.name)).length, renderTree(tagTree, 'tag', n => {
            const tag = n.item as Tag
            return {
              key: `tag-${tag.name}`,
              title: tag.subject,
              onDoubleClick: () => checkout(tag.name),
              onContextMenu: e => openMenu(e, tagMenu(tag)),
              layout: <TreeItemLayout iconBefore={<TagRegular />}>{n.name}</TreeItemLayout>,
            }
          }))}
          {section('stashes', t('branches.sidebar.stashes'), <ArchiveRegular />, shownStashes.length, shownStashes.map(s => (
            <TreeItem key={s.ref} value={`stash:${s.ref}`} itemType="leaf" title={`${s.ref}: ${s.message}`}
                      onContextMenu={e => openMenu(e, stashMenu(s))}>
              <TreeItemLayout iconBefore={<ArchiveRegular />}>{s.message || s.ref}</TreeItemLayout>
            </TreeItem>)))}
          {section('submodules', t('branches.sidebar.submodules'), <BoxMultipleRegular />, shownSubmodules.length, shownSubmodules.map(s => (
            <TreeItem key={s.fullPath} value={`submodule:${s.fullPath}`} itemType="leaf" title={`${s.path}\n${statusLabel(s)}`}
                      onDoubleClick={() => { if (s.status !== 'uninitialized') void openRepo(s.fullPath) }}
                      onContextMenu={e => openMenu(e, submoduleMenu(s))}>
              <TreeItemLayout iconBefore={<BoxMultipleRegular />} style={{ paddingLeft: `calc(var(--fluent-TreeItem--level, 1) * var(--spacingHorizontalXXL) + ${nestingLevel(s, submodules) * 12}px)` }}
                aside={<span className="branches-aside branches-submodule-status">{statusLabel(s)}</span>}>
                {s.path}
              </TreeItemLayout>
            </TreeItem>)),
            e => openMenu(e, [
              { label: t('branches.sidebar.addSubmodule'), onClick: () => setDlg({ kind: 'addSubmodule' }) },
              { label: t('branches.sidebar.manageSubmodules'), onClick: () => setDlg({ kind: 'manageSubmodules' }) },
              { label: t('branches.sidebar.updateAll'), disabled: submodules.length === 0, onClick: () => updateSubmodules(updateOptions({ ...DEFAULT_UPDATE_FORM, init: false }, [])) },
            ]))}
          {section('worktrees', t('branches.sidebar.worktrees'), <FolderMultipleRegular />, shownWorktrees.length, shownWorktrees.map(w => (
            <TreeItem key={w.path} value={`worktree:${w.path}`} itemType="leaf"
                      title={w.prunable ? w.prunableReason || t('branches.sidebar.folderMissing') : w.locked ? `${w.path}\n${w.lockReason ? t('branches.sidebar.lockedWithReason', { reason: w.lockReason }) : t('branches.sidebar.locked')}` : w.path}
                      onDoubleClick={() => { if (!worktreeMenuModel(w)[0].disabled) void openRepo(w.path) }}
                      onContextMenu={e => openMenu(e, worktreeMenu(w))}>
              <TreeItemLayout className={w.current ? 'branches-current' : w.prunable ? 'branches-dim' : undefined}
                iconBefore={w.current ? <CheckmarkCircleFilled /> : <FolderRegular />}
                aside={w.locked ? <LockClosedRegular aria-label={t('branches.sidebar.locked')} /> : undefined}>
                {worktreeLabel(w)}
              </TreeItemLayout>
            </TreeItem>)),
            e => openMenu(e, [
              { label: t('branches.sidebar.addWorktree'), onClick: () => setDlg({ kind: 'addWorktree' }) },
              { label: t('branches.sidebar.prune'), onClick: () => setDlg({ kind: 'pruneWorktrees' }) },
            ]))}
        </Tree>
      </div>

      {menu && <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />}

      {dlg?.kind === 'create' && <CreateBranchDialog start={dlg.start} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'rename' && <RenameBranchDialog branch={dlg.branch} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'merge' && <MergeDialog branch={dlg.branch} current={current} onClose={() => setDlg(null)}
        onSubmit={opts => { setDlg(null); void op(() => api.merge(opts), `Merge ${opts.branch}` /* English: opOutcome builds an English sentence */, res => mergeOutcome(res, opts.branch, opts.noCommit || opts.squash)) }} />}
      {dlg?.kind === 'rebase' && <RebaseDialog initialTarget={dlg.branch} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'stash' && <StashDialog onClose={() => setDlg(null)}
        onSubmit={async (msg, u) => { setDlg(null); if (await run(() => api.stashSave({ message: msg, includeUntracked: u, keepIndex: false, staged: false, paths: [] })) !== undefined) notify(t('branches.sidebar.stashed')) }} />}
      {dlg?.kind === 'delete' && <DeleteBranchDialog name={dlg.branch} remote={!!dlg.remote} autoStart={dlg.autoStart} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'dropStash' && (
        <Dialog title={t('branches.sidebar.dropTitle')} onClose={() => setDlg(null)}
          actions={<>
            <Button onClick={() => setDlg(null)}>{t('common.cancel')}</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={async () => { const i = dlg.stash.index; dontAskDrop.commit(); setDlg(null); await run(() => api.stashDrop(i)) }}>{t('branches.sidebar.dropButton')}</Button>
          </>}>
          <div><Trans i18nKey="branches.sidebar.dropConfirm" values={{ ref: dlg.stash.ref, message: dlg.stash.message }} components={[<b key="ref" />]} /></div>
          {dontAskDrop.checkbox && <div style={{ marginTop: 10 }}>{dontAskDrop.checkbox}</div>}
        </Dialog>)}
      {dlg?.kind === 'deleteTag' && <DeleteTagDialog tag={dlg.tag} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'push' && <PushDialog initial={{ branch: dlg.branch }} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'upstream' && <UpstreamDialog branch={dlg.branch} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'deleteMany' && <DeleteBranchesDialog initial={dlg.initial} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'verifyTag' && <VerifyTagDialog tag={dlg.tag} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'addSubmodule' && <AddSubmoduleDialog onClose={() => setDlg(null)} />}
      {dlg?.kind === 'manageSubmodules' && <ManageSubmodulesDialog onClose={() => setDlg(null)} />}
      {dlg?.kind === 'removeSubmodule' && <RemoveSubmoduleConfirm submodule={dlg.submodule} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'addWorktree' && <AddWorktreeDialog onClose={() => setDlg(null)} />}
      {dlg?.kind === 'moveWorktree' && <MoveWorktreeDialog worktree={dlg.worktree} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'lockWorktree' && <LockWorktreeDialog worktree={dlg.worktree} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'removeWorktree' && <RemoveWorktreeFlow worktree={dlg.worktree} skipConfirm={dlg.skip} onClose={() => setDlg(null)} />}
      {dlg?.kind === 'pruneWorktrees' && <PruneWorktreesFlow onClose={() => setDlg(null)} />}
    </div>
  )
}

function StashDialog({ onSubmit, onClose }: { onSubmit: (msg: string, untracked: boolean) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [msg, setMsg] = useState('')
  const [u, setU] = useState(true)
  return (
    <Dialog title={t('branches.sidebar.stashChanges')} onClose={onClose}
      actions={<><Button onClick={onClose}>{t('common.cancel')}</Button><Button appearance="primary" onClick={() => onSubmit(msg.trim(), u)}>{t('branches.sidebar.stashButton')}</Button></>}>
      <Field label={t('branches.sidebar.messageOptional')}>
        <Input autoFocus value={msg} onChange={(_, d) => setMsg(d.value)} onKeyDown={e => e.key === 'Enter' && onSubmit(msg.trim(), u)} />
      </Field>
      <Checkbox checked={u} onChange={(_, d) => setU(!!d.checked)} label={t('branches.sidebar.includeUntracked')} />
    </Dialog>
  )
}
