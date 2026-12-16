import { useCallback, useEffect, useMemo, useState, type ReactElement, type ReactNode } from 'react'
import {
  Button, Checkbox, CounterBadge, Field, Input, Textarea, Tooltip, Tree, TreeItem, TreeItemLayout,
} from '@fluentui/react-components'
import {
  AddRegular, ArchiveRegular, ArrowDownRegular, ArrowUpRegular, BranchRegular, CheckmarkCircleFilled,
  CloudRegular, CopyRegular, FolderRegular, SearchRegular, TagRegular,
} from '@fluentui/react-icons'
import { api, errorMessage, type Branch, type OpResult, type Stash, type Tag } from '../../api'
import { ContextMenu, type MenuItem } from '../../components/ContextMenu'
import { Dialog } from '../../components/Dialog'
import { MergeDialog } from '../../components/MergeDialog'
import { useRepo } from '../../state/repo'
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
  | { kind: 'stash' }
  | { kind: 'delete'; branch: string; error?: string }
  | { kind: 'dropStash'; stash: Stash }
  | { kind: 'deleteTag'; tag: string }

/** A leaf's visual content plus its row handlers; `renderTree` decides whether it becomes a leaf or a branch item. */
interface LeafSpec { key: string; layout: ReactNode; title?: string; onDoubleClick?: () => void; onContextMenu?: (e: React.MouseEvent) => void }

export function BranchesSidebar() {
  const { revision, run, notify } = useRepo()
  const [branches, setBranches] = useState<Branch[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const [stashes, setStashes] = useState<Stash[]>([])
  const [filter, setFilter] = useState('')
  // Remotes and Tags start closed; they open only when clicked.
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set(['remotes', 'tags']))
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[] } | null>(null)
  const [dlg, setDlg] = useState<DialogState | null>(null)

  useEffect(() => {
    let alive = true
    Promise.all([api.listBranches(), api.listTags(), api.listStashes()])
      .then(([b, t, s]) => { if (alive) { setBranches(b ?? []); setTags(t ?? []); setStashes(s ?? []) } })
      .catch(e => notify(errorMessage(e), 'error'))
    return () => { alive = false }
  }, [revision, notify])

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

  const reportOp = useCallback((res: OpResult | undefined, okText: string) => {
    if (!res) return
    if (res.success) notify(okText)
    else if (res.conflicts.length > 0) notify(`${res.conflicts.length} conflicted file(s). Resolve them, stage, then Continue.`, 'error')
    else notify(res.output || 'Operation failed', 'error')
  }, [notify])

  const checkout = (ref: string) => run(() => api.checkout(ref))
  const doRebase = async (onto: string) => reportOp(await run(() => api.rebase(onto)), `Rebased onto ${onto}`)

  const openMenu = (e: React.MouseEvent, items: MenuItem[]) => {
    e.preventDefault(); e.stopPropagation()
    setMenu({ x: e.clientX, y: e.clientY, items })
  }

  const copyName = (name: string): MenuItem => ({
    label: 'Copy name', icon: <CopyRegular />,
    onClick: () => { navigator.clipboard?.writeText(name).then(() => notify(`Copied "${name}"`), () => notify('Copy failed', 'error')) },
  })

  const localMenu = (b: Branch): MenuItem[] => [
    { label: 'Checkout', onClick: () => checkout(b.name) },
    { label: 'Merge into current…', onClick: () => setDlg({ kind: 'merge', branch: b.name }) },
    { label: 'Rebase current onto…', onClick: () => doRebase(b.name) },
    { label: 'Create branch from…', onClick: () => setDlg({ kind: 'create', start: b.name }) },
    { label: 'Rename…', onClick: () => setDlg({ kind: 'rename', branch: b.name }) },
    { label: 'Delete…', danger: true, onClick: () => setDlg({ kind: 'delete', branch: b.name }) },
    { label: '', sep: true, onClick: () => {} },
    copyName(b.name),
  ]
  const remoteMenu = (b: Branch): MenuItem[] => [
    { label: 'Checkout (tracking)', onClick: () => checkout(b.name) },
    { label: 'Merge into current…', onClick: () => setDlg({ kind: 'merge', branch: b.name }) },
    { label: 'Rebase current onto…', onClick: () => doRebase(b.name) },
    { label: 'Create local branch…', onClick: () => setDlg({ kind: 'create', start: b.name }) },
    { label: '', sep: true, onClick: () => {} },
    copyName(b.name),
  ]
  const tagMenu = (t: Tag): MenuItem[] => [
    { label: 'Checkout (detached)', onClick: () => checkout(t.name) },
    { label: 'Delete', danger: true, onClick: () => setDlg({ kind: 'deleteTag', tag: t.name }) },
    { label: '', sep: true, onClick: () => {} },
    copyName(t.name),
  ]
  const stashMenu = (s: Stash): MenuItem[] => [
    { label: 'Apply', onClick: async () => reportOp(await run(() => api.stashApply(s.index, false)), 'Stash applied') },
    { label: 'Pop', onClick: async () => reportOp(await run(() => api.stashApply(s.index, true)), 'Stash popped') },
    { label: 'Drop…', danger: true, onClick: () => setDlg({ kind: 'dropStash', stash: s }) },
  ]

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
      title: `${b.name}\n${b.subject}`,
      onDoubleClick: () => checkout(b.name),
      onContextMenu: e => openMenu(e, b.isRemote ? remoteMenu(b) : localMenu(b)),
      layout: (
        <TreeItemLayout className={b.isCurrent ? 'branches-current' : undefined}
          iconBefore={b.isCurrent ? <CheckmarkCircleFilled /> : <BranchRegular />}
          aside={(b.ahead > 0 || b.behind > 0) ? (
            <span className="branches-aside">
              {b.ahead > 0 && <span className="branches-ahead"><ArrowUpRegular />{b.ahead}</span>}
              {b.behind > 0 && <span className="branches-behind"><ArrowDownRegular />{b.behind}</span>}
            </span>) : undefined}>
          {n.name}
        </TreeItemLayout>),
    }
  }

  const local = useMemo(() => buildTree(branches.filter(b => !b.isRemote && match(b.name)), b => b.name), [branches, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const remoteGroups = useMemo(() => {
    const groups = new Map<string, Branch[]>()
    for (const b of branches) {
      if (!b.isRemote || !match(b.name)) continue
      const remote = b.name.split('/')[0]
      groups.set(remote, [...(groups.get(remote) ?? []), b])
    }
    return [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))
      .map(([remote, list]) => ({ remote, tree: buildTree(list, b => b.name.slice(remote.length + 1)) }))
  }, [branches, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const tagTree = useMemo(() => buildTree(tags.filter(t => match(t.name)), t => t.name), [tags, q]) // eslint-disable-line react-hooks/exhaustive-deps
  const shownStashes = stashes.filter(s => match(s.message) || match(s.ref))

  const section = (key: string, title: string, icon: ReactElement, count: number, body: ReactNode) => (
    <TreeItem key={key} value={key} itemType="branch" {...openProps(key)}>
      <TreeItemLayout className="branches-section-title" iconBefore={icon}
        aside={<CounterBadge count={count} showZero size="small" appearance="ghost" color="informative" />}>
        {title}
      </TreeItemLayout>
      <Tree>
        {count === 0
          ? <TreeItem value={`${key}:empty`} itemType="leaf"><TreeItemLayout className="branches-empty">none</TreeItemLayout></TreeItem>
          : body}
      </Tree>
    </TreeItem>
  )

  const localCount = branches.filter(b => !b.isRemote && match(b.name)).length
  const remoteCount = remoteGroups.reduce((n, g) => n + g.tree.children.size, 0)

  return (
    <div className="branches-root" onContextMenu={e => e.preventDefault()}>
      <div className="branches-head">
        <Input className="branches-filter" size="small" placeholder="Filter…" contentBefore={<SearchRegular />}
               value={filter} onChange={(_, d) => setFilter(d.value)} />
        <Tooltip content="New branch…" relationship="label">
          <Button size="small" appearance="subtle" icon={<AddRegular />} onClick={() => setDlg({ kind: 'create', start: '' })}>Branch</Button>
        </Tooltip>
        <Tooltip content="Stash changes…" relationship="label">
          <Button size="small" appearance="subtle" icon={<ArchiveRegular />} onClick={() => setDlg({ kind: 'stash' })}>Stash</Button>
        </Tooltip>
      </div>
      <div className="branches-scroll">
        <Tree size="small" aria-label="Branches">
          {section('local', 'Local branches', <BranchRegular />, localCount, renderTree(local, 'local', branchLeaf))}
          {section('remotes', 'Remotes', <CloudRegular />, remoteCount, remoteGroups.map(g => {
            const key = `remote:${g.remote}`
            return (
              <TreeItem key={key} value={key} itemType="branch" {...openProps(key)}>
                <TreeItemLayout className="branches-folder" iconBefore={<CloudRegular />}>{g.remote}</TreeItemLayout>
                <Tree>{renderTree(g.tree, key, branchLeaf)}</Tree>
              </TreeItem>)
          }))}
          {section('tags', 'Tags', <TagRegular />, tags.filter(t => match(t.name)).length, renderTree(tagTree, 'tag', n => {
            const t = n.item as Tag
            return {
              key: `tag-${t.name}`,
              title: t.subject,
              onDoubleClick: () => checkout(t.name),
              onContextMenu: e => openMenu(e, tagMenu(t)),
              layout: <TreeItemLayout iconBefore={<TagRegular />}>{n.name}</TreeItemLayout>,
            }
          }))}
          {section('stashes', 'Stashes', <ArchiveRegular />, shownStashes.length, shownStashes.map(s => (
            <TreeItem key={s.ref} value={`stash:${s.ref}`} itemType="leaf" title={`${s.ref}: ${s.message}`}
                      onContextMenu={e => openMenu(e, stashMenu(s))}>
              <TreeItemLayout iconBefore={<ArchiveRegular />}>{s.message || s.ref}</TreeItemLayout>
            </TreeItem>)))}
        </Tree>
      </div>

      {menu && <ContextMenu x={menu.x} y={menu.y} items={menu.items} onClose={() => setMenu(null)} />}

      {dlg?.kind === 'create' && <CreateBranchDialog start={dlg.start} current={current} onClose={() => setDlg(null)}
        onSubmit={async (name, start, co) => { setDlg(null); await run(() => api.createBranch(name, start, co)) }} />}
      {dlg?.kind === 'rename' && <PromptDialog title={`Rename ${dlg.branch}`} label="New name" initial={dlg.branch} okLabel="Rename"
        onClose={() => setDlg(null)}
        onSubmit={async v => { const old = dlg.branch; setDlg(null); await run(() => api.renameBranch(old, v)) }} />}
      {dlg?.kind === 'merge' && <MergeDialog branch={dlg.branch} current={current} onClose={() => setDlg(null)}
        onSubmit={async opts => { setDlg(null); reportOp(await run(() => api.merge(opts)), `Merged ${opts.branch}`) }} />}
      {dlg?.kind === 'stash' && <StashDialog onClose={() => setDlg(null)}
        onSubmit={async (msg, u) => { setDlg(null); if (await run(() => api.stashSave(msg, u)) !== undefined) notify('Changes stashed') }} />}
      {dlg?.kind === 'delete' && (
        <Dialog title="Delete branch" onClose={() => setDlg(null)}
          actions={<>
            <Button onClick={() => setDlg(null)}>Cancel</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={async () => {
              const name = dlg.branch, force = !!dlg.error
              try { await api.deleteBranch(name, force); setDlg(null) }
              catch (e) {
                const msg = errorMessage(e)
                if (!force && /not fully merged/i.test(msg)) setDlg({ kind: 'delete', branch: name, error: msg })
                else { setDlg(null); notify(msg, 'error') }
              }
              run(async () => undefined)
            }}>{dlg.error ? 'Force delete' : 'Delete'}</Button>
          </>}>
          <div>Delete branch <b>{dlg.branch}</b>?</div>
          {dlg.error && <div className="muted">The branch is not fully merged. Force delete will lose its unmerged commits.</div>}
        </Dialog>)}
      {dlg?.kind === 'dropStash' && (
        <Dialog title="Drop stash" onClose={() => setDlg(null)}
          actions={<>
            <Button onClick={() => setDlg(null)}>Cancel</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={async () => { const i = dlg.stash.index; setDlg(null); await run(() => api.stashDrop(i)) }}>Drop</Button>
          </>}>
          <div>Drop <b>{dlg.stash.ref}</b>: {dlg.stash.message}? This cannot be undone.</div>
        </Dialog>)}
      {dlg?.kind === 'deleteTag' && (
        <Dialog title="Delete tag" onClose={() => setDlg(null)}
          actions={<>
            <Button onClick={() => setDlg(null)}>Cancel</Button>
            <Button appearance="primary" className="branches-danger-btn" onClick={async () => { const t = dlg.tag; setDlg(null); await run(() => api.deleteTag(t)) }}>Delete</Button>
          </>}>
          <div>Delete tag <b>{dlg.tag}</b>?</div>
        </Dialog>)}
    </div>
  )
}

function PromptDialog({ title, label, initial, okLabel, onSubmit, onClose }: {
  title: string; label: string; initial: string; okLabel: string; onSubmit: (v: string) => void; onClose: () => void
}) {
  const [v, setV] = useState(initial)
  const ok = v.trim() !== '' && v.trim() !== initial
  return (
    <Dialog title={title} onClose={onClose}
      actions={<><Button onClick={onClose}>Cancel</Button><Button appearance="primary" disabled={!ok} onClick={() => onSubmit(v.trim())}>{okLabel}</Button></>}>
      <Field label={label}>
        <Input autoFocus value={v} onChange={(_, d) => setV(d.value)} onKeyDown={e => e.key === 'Enter' && ok && onSubmit(v.trim())} />
      </Field>
    </Dialog>
  )
}

function CreateBranchDialog({ start: initialStart, current, onSubmit, onClose }: {
  start: string; current?: string; onSubmit: (name: string, start: string, checkout: boolean) => void; onClose: () => void
}) {
  const [name, setName] = useState('')
  const [start, setStart] = useState(initialStart)
  const [co, setCo] = useState(true)
  const ok = name.trim() !== ''
  return (
    <Dialog title="Create branch" onClose={onClose}
      actions={<><Button onClick={onClose}>Cancel</Button><Button appearance="primary" disabled={!ok} onClick={() => onSubmit(name.trim(), start.trim(), co)}>Create</Button></>}>
      <Field label="Name">
        <Input autoFocus value={name} onChange={(_, d) => setName(d.value)} onKeyDown={e => e.key === 'Enter' && ok && onSubmit(name.trim(), start.trim(), co)} />
      </Field>
      <Field label="Start point">
        <Input value={start} placeholder={current ? `HEAD (${current})` : 'HEAD'} onChange={(_, d) => setStart(d.value)} />
      </Field>
      <Checkbox checked={co} onChange={(_, d) => setCo(!!d.checked)} label="Checkout after create" />
    </Dialog>
  )
}

function StashDialog({ onSubmit, onClose }: { onSubmit: (msg: string, untracked: boolean) => void; onClose: () => void }) {
  const [msg, setMsg] = useState('')
  const [u, setU] = useState(true)
  return (
    <Dialog title="Stash changes" onClose={onClose}
      actions={<><Button onClick={onClose}>Cancel</Button><Button appearance="primary" onClick={() => onSubmit(msg.trim(), u)}>Stash</Button></>}>
      <Field label="Message (optional)">
        <Input autoFocus value={msg} onChange={(_, d) => setMsg(d.value)} onKeyDown={e => e.key === 'Enter' && onSubmit(msg.trim(), u)} />
      </Field>
      <Checkbox checked={u} onChange={(_, d) => setU(!!d.checked)} label="Include untracked files" />
    </Dialog>
  )
}
