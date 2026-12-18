import { describe, expect, it } from 'vitest'
import { createTabOrchestrator, type TabOrchestratorDeps } from '../src/features/tabs/tabsOrchestrator'
import { MAX_TABS, activeTab, emptyTabs, restoreTabs, type TabsState } from '../src/features/tabs/tabsModel'

const sleep = (ms: number) => new Promise(r => setTimeout(r, ms))

interface Rig {
  orch: ReturnType<typeof createTabOrchestrator>
  go: { root: string; closeCalls: number; opened: string[] }
  ui: { root: string }
  tabs: () => TabsState
  closed: string[]
  errors: string[]
  notes: string[]
  flags: { busy: boolean; allowLeave: boolean }
  leaveAsked: string[]
  /** Go's root at the moment the guard was asked, per question. */
  goRootWhenAsked: string[]
  /** The state after a settled session: Go and the provider both on `root`. */
  at(root: string): void
}

function rig(opts: {
  roots?: string[]; active?: number; missing?: string[]; delay?: Record<string, number>
  failOpenOnCall?: Record<string, number> // path -> number of the call (1-based) that fails
  canon?: Record<string, string> // path -> canonical root git reports (a symlink, a moved folder)
} = {}): Rig {
  let n = 0
  const newId = () => `n${++n}`
  const roots = opts.roots ?? ['']
  let tabs: TabsState = {
    tabs: roots.map((root, i) => ({ id: `id${i}`, root, view: 'history', selected: '' })),
    active: `id${opts.active ?? 0}`,
  }
  const go = { root: '', closeCalls: 0, opened: [] as string[] }
  const ui = { root: '' }
  const calls: Record<string, number> = {}
  const closed: string[] = []
  const errors: string[] = []
  const notes: string[] = []
  const flags = { busy: false, allowLeave: true }
  const leaveAsked: string[] = []
  const goRootWhenAsked: string[] = []
  const deps: TabOrchestratorDeps = {
    api: {
      async openRepository(path) {
        calls[path] = (calls[path] ?? 0) + 1
        await sleep(opts.delay?.[path] ?? 0)
        if (opts.missing?.includes(path) || opts.failOpenOnCall?.[path] === calls[path]) throw new Error(`folder not found: ${path}`)
        const root = opts.canon?.[path] ?? path
        go.root = root
        go.opened.push(path)
        return root
      },
      async closeRepository() { go.closeCalls++; go.root = '' },
    },
    getTabs: () => tabs,
    updateTabs: fn => { tabs = fn(tabs) },
    setRoot: root => { ui.root = root },
    flush: async () => {},
    askTabLeave: async id => { leaveAsked.push(id); goRootWhenAsked.push(go.root); return flags.allowLeave },
    fireTabClosed: id => { closed.push(id) },
    busy: () => flags.busy,
    notifyError: e => { errors.push(e instanceof Error ? e.message : String(e)) },
    notifyLimit: () => { notes.push('limit') },
    notifyBusy: () => { notes.push('busy') },
    newId,
  }
  const orch = createTabOrchestrator(() => deps)
  return { orch, go, ui, tabs: () => tabs, closed, errors, notes, flags, leaveAsked, goRootWhenAsked, at: root => { go.root = root; ui.root = root } }
}

/** The R2 invariant once the queue is idle. */
function expectInSync(r: Rig) {
  const root = activeTab(r.tabs()).root
  expect(r.go.root).toBe(root)
  expect(r.ui.root).toBe(root)
}

describe('tab orchestrator: startup', () => {
  it('opens the active tab', async () => {
    const r = rig({ roots: ['/a', '/b'], active: 1 })
    await r.orch.startup()
    expect(r.go.root).toBe('/b')
    expectInSync(r)
  })
  it('empties the tab when its folder is missing, shows the error and leaves Go closed', async () => {
    const r = rig({ roots: ['/gone', '/b'], active: 0, missing: ['/gone'] })
    r.go.root = '/stale' // e.g. a reloaded web view while Go kept a repository
    await r.orch.startup()
    expect(r.errors).toEqual(['folder not found: /gone'])
    expect(r.tabs().tabs[0].root).toBe('')
    expect(r.go.root).toBe('')
    expect(r.closed).toContain('id0')
    expectInSync(r)
  })
  it('an empty tab closes whatever Go still has open', async () => {
    const r = rig({ roots: [''] })
    r.go.root = '/stale'
    await r.orch.startup()
    expectInSync(r)
  })
})

describe('tab orchestrator: switching', () => {
  it('concurrent switches end on the last requested tab', async () => {
    const r = rig({ roots: ['/a', '/b', '/c'], delay: { '/b': 30, '/c': 1 } })
    r.at('/a')
    await Promise.all([r.orch.switchTab('id1'), r.orch.switchTab('id2')])
    expect(r.go.opened).toEqual(['/b', '/c'])
    expect(activeTab(r.tabs()).id).toBe('id2')
    expectInSync(r)
  })
  it('a failed switch empties that tab, closes Go and shows the error', async () => {
    const r = rig({ roots: ['/a', '/gone'], missing: ['/gone'] })
    r.at('/a')
    await r.orch.switchTab('id1')
    expect(r.errors).toEqual(['folder not found: /gone'])
    expect(r.go.closeCalls).toBeGreaterThan(0)
    expect(activeTab(r.tabs())).toMatchObject({ id: 'id1', root: '' })
    expectInSync(r)
  })
  it('is refused while busy', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.busy = true
    await r.orch.switchTab('id1')
    expect(r.notes).toEqual(['busy'])
    expectInSync(r)
  })
})

describe('tab orchestrator: openRepo', () => {
  it("'current' replaces the active tab and reports it closed", async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    await r.orch.openRepo('/c', 'current')
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/c', '/b'])
    expect(r.closed).toEqual(['id0'])
    expectInSync(r)
  })
  it('the 21st tab is refused and Go goes back to the active tab', async () => {
    const r = rig({ roots: Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`) })
    r.at('/r0')
    await r.orch.openRepo('/z', 'new')
    expect(r.notes).toEqual(['limit'])
    expect(r.tabs().tabs).toHaveLength(MAX_TABS)
    expect(r.go.opened).toContain('/z')
    expect(r.go.root).toBe('/r0')
    expectInSync(r)
  })
  it('when the restore fails too, the active tab is cleared and Go is closed', async () => {
    const r = rig({ roots: Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`), failOpenOnCall: { '/r0': 1 } })
    r.at('/r0')
    await r.orch.openRepo('/z', 'new')
    expect(r.notes).toEqual(['limit'])
    expect(activeTab(r.tabs()).root).toBe('')
    expect(r.go.root).toBe('')
    expectInSync(r)
  })
  it('a declined leave guard after Go already moved puts Go back on the active tab', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.go.root = '/c' // api.initRepository already moved Go to the new repository, outside the queue
    r.flags.allowLeave = false
    await r.orch.openRepo('/c', 'current')
    expect(r.leaveAsked).toEqual(['id0'])
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a', '/b'])
    expect(r.closed).toEqual([])
    expectInSync(r)
  })
  it('opening a root that another tab holds is a switch, refused while busy', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.busy = true
    await r.orch.openRepo('/b', 'current')
    expect(r.notes).toEqual(['busy'])
    expect(r.go.opened).toEqual([]) // refused up front: Go never flips
    expect(activeTab(r.tabs()).id).toBe('id0')
    expectInSync(r)
  })
  it('a new tab or a replace is refused up front while busy, with Go untouched', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.busy = true
    await r.orch.openRepo('/c', 'new')
    await r.orch.openRepo('/d', 'current')
    expect(r.notes).toEqual(['busy', 'busy'])
    expect(r.go.opened).toEqual([])
    expect(r.leaveAsked).toEqual([])
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a', '/b'])
    expectInSync(r)
  })
  it('reopening the active root while busy is allowed and changes nothing', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.busy = true
    await r.orch.openRepo('/a', 'current')
    expect(r.notes).toEqual([])
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a', '/b'])
    expectInSync(r)
  })
  it('asks the guard before Go moves when the path plainly replaces the active tab', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    await r.orch.openRepo('/c', 'current')
    expect(r.leaveAsked).toEqual(['id0'])
    expect(r.goRootWhenAsked).toEqual(['/a']) // Go is still on the repository the tab shows
    expectInSync(r)
  })
  it('a declined pre-check never opens the new repository', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.allowLeave = false
    await r.orch.openRepo('/c', 'current')
    expect(r.go.opened).not.toContain('/c')
    expectInSync(r)
  })
  it('asks again after the open when the canonical root reveals a replacement, and resyncs if declined', async () => {
    // '/b' is held by tab 1, so the raw path looks like a switch, but git says it is now '/b2'.
    const r = rig({ roots: ['/a', '/b'], canon: { '/b': '/b2' } })
    r.at('/a')
    r.flags.allowLeave = false
    await r.orch.openRepo('/b', 'current')
    expect(r.leaveAsked).toEqual(['id0'])
    expect(r.goRootWhenAsked).toEqual(['/b2'])
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a', '/b'])
    expectInSync(r)
  })
  it('a failed open changes nothing', async () => {
    const r = rig({ roots: ['/a'], missing: ['/x'] })
    r.at('/a')
    await r.orch.openRepo('/x', 'current')
    expect(r.errors).toHaveLength(1)
    expectInSync(r)
  })
})

describe('tab orchestrator: closing and new tabs', () => {
  it('closing the active tab of several opens the neighbour', async () => {
    const r = rig({ roots: ['/a', '/b', '/c'], active: 1 })
    r.at('/b')
    await r.orch.closeTabById('id1')
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a', '/c'])
    expect(r.closed).toEqual(['id1'])
    expect(r.go.root).toBe('/c')
    expectInSync(r)
  })
  it('closing another tab keeps Go where it is', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    await r.orch.closeTabById('id1')
    expect(r.go.opened).toEqual([])
    expectInSync(r)
  })
  it('closing the last tab empties it and closes Go', async () => {
    const r = rig({ roots: ['/a'] })
    r.at('/a')
    await r.orch.closeTabById('id0')
    expect(r.tabs().tabs).toHaveLength(1)
    expect(r.closed).toEqual(['id0'])
    expectInSync(r)
  })
  it('closing the only tab is refused while busy', async () => {
    const r = rig({ roots: ['/a'] })
    r.at('/a')
    r.flags.busy = true
    await r.orch.closeTabById('id0')
    expect(r.notes).toEqual(['busy'])
    expect(r.closed).toEqual([])
    expectInSync(r)
  })
  it('a declined guard keeps the tab', async () => {
    const r = rig({ roots: ['/a', '/b'] })
    r.at('/a')
    r.flags.allowLeave = false
    await r.orch.closeTabById('id0')
    expect(r.tabs().tabs).toHaveLength(2)
    expectInSync(r)
  })
  it('a new tab is empty and closes Go; the 21st is refused', async () => {
    const r = rig({ roots: ['/a'] })
    r.at('/a')
    await r.orch.newRepoTab()
    expect(r.tabs().tabs).toHaveLength(2)
    expectInSync(r)
    const full = rig({ roots: Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`) })
    full.at('/r0')
    await full.orch.newRepoTab()
    expect(full.notes).toEqual(['limit'])
    expectInSync(full)
  })
  it('restoreTabs and startup agree on an empty session', async () => {
    const r = rig({ roots: [''] })
    expect(restoreTabs(null, () => 'x').tabs).toHaveLength(1)
    expect(emptyTabs(() => 'y').tabs[0].root).toBe('')
    await r.orch.startup()
    expectInSync(r)
  })
})

describe('tab orchestrator: canonical roots', () => {
  it('switching to a tab saved under a link records the canonical root', async () => {
    const r = rig({ roots: ['/x', '/link'], canon: { '/link': '/a' } })
    r.at('/x')
    await r.orch.switchTab('id1')
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/x', '/a'])
    expect(activeTab(r.tabs()).id).toBe('id1')
    expectInSync(r)
  })
  it('when the canonical root belongs to another tab, that tab becomes the active one', async () => {
    const r = rig({ roots: ['/x', '/link', '/a'], canon: { '/link': '/a' } })
    r.at('/x')
    await r.orch.switchTab('id1')
    expect(activeTab(r.tabs()).id).toBe('id2')
    expectInSync(r)
  })
  it('startup reconciles a saved link the same way', async () => {
    const r = rig({ roots: ['/link'], canon: { '/link': '/a' } })
    await r.orch.startup()
    expect(r.tabs().tabs.map(t => t.root)).toEqual(['/a'])
    expectInSync(r)
  })
})
