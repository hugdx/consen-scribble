import { describe, expect, it } from 'vitest'
import {
  MAX_TABS, activate, activeTab, clearTab, closeTab, cycle, emptyTabs, newTab, openRoot, clearSelectedIf, restoreTabs, restoreTarget,
  serializeTabs, setSelected, setView, tabLabels, type RepoTab, type TabsState,
} from '../src/features/tabs/tabsModel'

function counter() { let n = 0; return () => `t${++n}` }
const mk = (roots: string[], active = 0): TabsState => ({
  tabs: roots.map((root, i) => ({ id: `id${i}`, root, view: 'history' as const, selected: '' })),
  active: `id${active}`,
})
const roots = (s: TabsState) => s.tabs.map(t => t.root)

describe('emptyTabs', () => {
  it('is one empty history tab, active', () => {
    const s = emptyTabs(counter())
    expect(s.tabs).toEqual([{ id: 't1', root: '', view: 'history', selected: '' }])
    expect(s.active).toBe('t1')
  })
})

describe('openRoot', () => {
  it('fills the empty tab', () => {
    const s = emptyTabs(counter())
    const r = openRoot(s, '/a', 'current', counter())
    expect(r.refused).toBe(false)
    expect(r.state.tabs).toHaveLength(1)
    expect(activeTab(r.state).root).toBe('/a')
    expect(r.replaced).toBeNull()
  })
  it('activates an existing tab for the root', () => {
    const r = openRoot(mk(['/a', '/b']), '/b', 'current', counter())
    expect(roots(r.state)).toEqual(['/a', '/b'])
    expect(r.state.active).toBe('id1')
    expect(r.replaced).toBeNull()
  })
  it("'current' replaces the active tab's repository and reports the replaced tab", () => {
    const r = openRoot({ ...mk(['/a', '/b']), tabs: mk(['/a', '/b']).tabs.map(t => ({ ...t, view: 'console' as const, selected: 'abc' })) }, '/c', 'current', counter())
    expect(roots(r.state)).toEqual(['/c', '/b'])
    expect(r.state.active).toBe('id0')
    expect(r.replaced).toBe('id0')
    expect(r.state.tabs[0]).toMatchObject({ view: 'history', selected: '' })
  })
  it("'new' opens a third tab", () => {
    const r = openRoot(mk(['/a', '/b']), '/c', 'new', counter())
    expect(roots(r.state)).toEqual(['/a', '/b', '/c'])
    expect(activeTab(r.state).root).toBe('/c')
    expect(r.replaced).toBeNull()
  })
  it("'new' fills an empty active tab instead of leaving it behind", () => {
    const r = openRoot(emptyTabs(counter()), '/a', 'new', counter())
    expect(roots(r.state)).toEqual(['/a'])
  })
  it('refuses a 21st tab and leaves the state unchanged', () => {
    const s = mk(Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`))
    const r = openRoot(s, '/z', 'new', counter())
    expect(r.refused).toBe(true)
    expect(r.state).toBe(s)
    expect(r.replaced).toBeNull()
  })
  it('still activates an existing root at the limit', () => {
    const s = mk(Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`))
    const r = openRoot(s, '/r5', 'new', counter())
    expect(r.refused).toBe(false)
    expect(r.state.active).toBe('id5')
  })
})

describe('newTab', () => {
  it('appends an empty active tab', () => {
    const r = newTab(mk(['/a']), counter())
    expect(r.refused).toBe(false)
    expect(roots(r.state)).toEqual(['/a', ''])
    expect(activeTab(r.state).root).toBe('')
  })
  it('is refused at the limit', () => {
    const s = mk(Array.from({ length: MAX_TABS }, (_, i) => `/r${i}`))
    const r = newTab(s, counter())
    expect(r.refused).toBe(true)
    expect(r.state).toBe(s)
  })
})

describe('closeTab', () => {
  it('activates the right neighbour when the active middle tab closes', () => {
    const s = closeTab(mk(['/a', '/b', '/c'], 1), 'id1', counter())
    expect(roots(s)).toEqual(['/a', '/c'])
    expect(s.active).toBe('id2')
  })
  it('activates the left tab when the last one closes', () => {
    const s = closeTab(mk(['/a', '/b', '/c'], 2), 'id2', counter())
    expect(s.active).toBe('id1')
  })
  it('keeps the active tab when another one closes', () => {
    const s = closeTab(mk(['/a', '/b', '/c'], 2), 'id0', counter())
    expect(s.active).toBe('id2')
  })
  it('closing the only tab leaves one empty tab with a new id', () => {
    const s = closeTab(mk(['/a']), 'id0', counter())
    expect(s.tabs).toHaveLength(1)
    expect(s.tabs[0].root).toBe('')
    expect(s.tabs[0].id).toBe('t1')
    expect(s.active).toBe('t1')
  })
  it('ignores an unknown id', () => {
    const s = mk(['/a', '/b'])
    expect(closeTab(s, 'nope', counter())).toBe(s)
  })
})

describe('clearTab, activate, setView, setSelected', () => {
  it('clearTab empties the repository, view and selection', () => {
    let s = setSelected(setView(mk(['/a', '/b']), 'id0', 'commit'), 'id0', 'abc')
    s = clearTab(s, 'id0')
    expect(s.tabs[0]).toEqual({ id: 'id0', root: '', view: 'history', selected: '' })
  })
  it('activate ignores unknown ids', () => {
    const s = mk(['/a', '/b'])
    expect(activate(s, 'nope')).toBe(s)
    expect(activate(s, 'id1').active).toBe('id1')
  })
  it('setView and setSelected touch one tab', () => {
    const s = setSelected(setView(mk(['/a', '/b']), 'id1', 'console'), 'id1', 'h')
    expect(s.tabs[1]).toMatchObject({ view: 'console', selected: 'h' })
    expect(s.tabs[0]).toMatchObject({ view: 'history', selected: '' })
  })
})

describe('cycle', () => {
  it('wraps forward and backward', () => {
    expect(cycle(mk(['/a', '/b', '/c'], 2), 1).active).toBe('id0')
    expect(cycle(mk(['/a', '/b', '/c'], 0), -1).active).toBe('id2')
    expect(cycle(mk(['/a', '/b', '/c'], 0), 1).active).toBe('id1')
  })
})

describe('restoreTabs / serializeTabs', () => {
  it('round-trips roots, views and the active index', () => {
    let s = setView(mk(['/a', '/b', '/c'], 1), 'id2', 'commit')
    s = { ...s, active: 'id1' }
    const back = restoreTabs(serializeTabs(s), counter())
    expect(roots(back)).toEqual(['/a', '/b', '/c'])
    expect(back.tabs.map(t => t.view)).toEqual(['history', 'history', 'commit'])
    expect(back.tabs.findIndex(t => t.id === back.active)).toBe(1)
  })
  it('serialises as {tabs:[{root,view}],active:n}', () => {
    expect(JSON.parse(serializeTabs(mk(['/a', '/b'], 1)))).toEqual({
      tabs: [{ root: '/a', view: 'history' }, { root: '/b', view: 'history' }], active: 1,
    })
  })
  it('restores the console view as history', () => {
    const back = restoreTabs('{"tabs":[{"root":"/a","view":"console"}],"active":0}', counter())
    expect(back.tabs[0].view).toBe('history')
  })
  it.each([['{bad'], [null], [''], ['[]'], ['{"tabs":5}'], ['{"tabs":[]}']])('invalid %s gives one empty tab', saved => {
    const s = restoreTabs(saved, counter())
    expect(s.tabs).toHaveLength(1)
    expect(s.tabs[0].root).toBe('')
    expect(s.active).toBe(s.tabs[0].id)
  })
  it('clamps an out-of-range active index', () => {
    const s = restoreTabs('{"tabs":[{"root":"/a","view":"history"},{"root":"/b","view":"history"}],"active":9}', counter())
    expect(s.tabs.some(t => t.id === s.active)).toBe(true)
  })
  it('keeps at most 20 tabs and a valid active tab', () => {
    const tabs = Array.from({ length: 30 }, (_, i) => ({ root: `/r${i}`, view: 'history' }))
    const s = restoreTabs(JSON.stringify({ tabs, active: 25 }), counter())
    expect(s.tabs).toHaveLength(MAX_TABS)
    expect(s.tabs.some(t => t.id === s.active)).toBe(true)
  })
  it('ignores bad entries and unknown views', () => {
    const s = restoreTabs('{"tabs":[1,{"root":7},{"root":"/a","view":"zzz"}],"active":0}', counter())
    expect(roots(s)).toEqual(['/a'])
    expect(s.tabs[0].view).toBe('history')
  })
  it('drops empty tabs beyond the first', () => {
    const s = restoreTabs('{"tabs":[{"root":"/a","view":"history"},{"root":"","view":"history"},{"root":"/b","view":"history"},{"root":"","view":"history"}],"active":2}', counter())
    expect(roots(s)).toEqual(['/a', '/b'])
    expect(activeTab(s).root).toBe('/b')
  })
  it('keeps the first tab even when it is empty', () => {
    const s = restoreTabs('{"tabs":[{"root":"","view":"history"},{"root":"/a","view":"history"}],"active":1}', counter())
    expect(roots(s)).toEqual(['', '/a'])
    expect(activeTab(s).root).toBe('/a')
  })
})

describe('tabLabels', () => {
  const label = (roots_: string[]) => {
    const s = mk(roots_)
    const m = tabLabels(s.tabs)
    return s.tabs.map(t => m.get(t.id))
  }
  it('uses the folder name and adds the parent when names repeat', () => {
    expect(label(['/w/app', '/p/app', '/x/lib'])).toEqual(['app — w', 'app — p', 'lib'])
  })
  it('understands backslash separators', () => {
    expect(label(['C:\\w\\app', 'C:\\p\\app', 'C:\\x\\lib'])).toEqual(['app — w', 'app — p', 'lib'])
  })
  it('labels an empty tab with an empty string and ignores trailing separators', () => {
    expect(label(['', '/w/app/'])).toEqual(['', 'app'])
  })
  it('does not count empty tabs as duplicates', () => {
    expect(label(['', ''])).toEqual(['', ''])
  })
})

describe('restoreTabs duplicates', () => {
  it('drops an entry whose root is already kept', () => {
    const s = restoreTabs('{"tabs":[{"root":"/a","view":"history"},{"root":"/b","view":"commit"},{"root":"/a","view":"history"}],"active":2}', counter())
    expect(roots(s)).toEqual(['/a', '/b'])
    expect(s.tabs.some(t => t.id === s.active)).toBe(true)
  })
})

describe('restoreTarget', () => {
  const tab = (over: Partial<RepoTab> = {}): RepoTab => ({ id: 't1', root: '/a', view: 'history', selected: 'abc', ...over })
  it('gives the saved commit once the provider root is the tab\'s own', () => {
    expect(restoreTarget(tab(), 't1', '/a')).toBe('abc')
  })
  it('waits while the provider root is still the previous repository', () => {
    expect(restoreTarget(tab(), 't1', '/b')).toBeNull()
  })
  it('gives nothing while the tab shows the Commit view (so a restore never follows a view change)', () => {
    expect(restoreTarget(tab({ view: 'commit' }), 't1', '/a')).toBeNull()
  })
  it('gives nothing without a saved commit, for another tab, or for a missing tab', () => {
    expect(restoreTarget(tab({ selected: '' }), 't1', '/a')).toBeNull()
    expect(restoreTarget(tab(), 't2', '/a')).toBeNull()
    expect(restoreTarget(undefined, 't1', '/a')).toBeNull()
  })
})

describe('clearSelectedIf', () => {
  const st = (): TabsState => ({ tabs: [{ id: 'a', root: '/a', view: 'history', selected: 'abc' }, { id: 'b', root: '/b', view: 'history', selected: 'xyz' }], active: 'a' })
  it('clears only while the tab still holds that commit', () => {
    expect(clearSelectedIf(st(), 'a', 'abc').tabs[0].selected).toBe('')
    expect(clearSelectedIf(st(), 'a', 'abc').tabs[1].selected).toBe('xyz')
  })
  it('keeps a newer selection and ignores unknown tabs', () => {
    const s = st()
    expect(clearSelectedIf(s, 'a', 'other')).toBe(s)
    expect(clearSelectedIf(s, 'zz', 'abc')).toBe(s)
  })
})
