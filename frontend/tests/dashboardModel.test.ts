import { describe, expect, it } from 'vitest'
import {
  addCategory, categoryNameError, deleteCategory, dashboardSections, forgetRepo, moveToCategory, parseCollapsed,
  removeBlockedReason, renameCategory, renameCollapsed, toggleCollapsed, togglePin,
} from '../src/features/dashboard/dashboardModel'
import type { Dashboard, RecentRepoInfo } from '../src/api/types'

const info = (path: string, branch = 'main'): RecentRepoInfo => ({ path, branch, missing: false })
const infos = ['/a', '/b', '/c', '/d'].map(p => info(p))
const paths = (rs: RecentRepoInfo[]) => rs.map(r => r.path)
const base = (): Dashboard => ({ categories: [{ name: 'Work', repos: ['/b', '/c'] }], pinned: ['/c'] })

describe('dashboardSections', () => {
  it('shows each repository once, pinned first', () => {
    const s = dashboardSections(base(), ['/a', '/b', '/c', '/d'], infos)
    expect(s.map(x => x.title)).toEqual(['Pinned', 'Work', 'Recent repositories'])
    expect(s.map(x => x.kind)).toEqual(['pinned', 'category', 'recent'])
    expect(s.map(x => paths(x.repos))).toEqual([['/c'], ['/b'], ['/a', '/d']])
  })
  it('keeps the branch of each repository', () => {
    const s = dashboardSections(base(), [], [info('/c', 'dev')])
    expect(s[0].repos[0].branch).toBe('dev')
  })
  it('uses a missing placeholder for a path with no info', () => {
    const s = dashboardSections({ categories: [{ name: 'Work', repos: ['/gone'] }], pinned: ['/lost'] }, [], [])
    expect(s[0].repos).toEqual([{ path: '/lost', branch: '', missing: true }])
    expect(s[1].repos).toEqual([{ path: '/gone', branch: '', missing: true }])
  })
  it('keeps an empty category and omits empty pinned and recent sections', () => {
    const s = dashboardSections({ categories: [{ name: 'Empty', repos: [] }], pinned: [] }, [], [])
    expect(s.map(x => x.title)).toEqual(['Empty'])
    expect(s[0].repos).toEqual([])
  })
  it('gives sections distinct ids even for a category named like a kind', () => {
    const s = dashboardSections({ categories: [{ name: 'Pinned', repos: [] }, { name: 'Recent repositories', repos: [] }], pinned: ['/a'] }, ['/b'], infos)
    expect(new Set(s.map(x => x.id)).size).toBe(s.length)
  })
})

describe('categoryNameError', () => {
  it('rejects an empty name', () => {
    expect(categoryNameError(base(), '')).toBe('Enter a name')
    expect(categoryNameError(base(), '   ')).toBe('Enter a name')
  })
  it('rejects a duplicate ignoring case and spaces', () => {
    expect(categoryNameError(base(), ' work ')).toBe('A category named "work" exists')
  })
  it('lets a category keep its own name in another case', () => {
    expect(categoryNameError(base(), 'WORK', 'Work')).toBeNull()
    expect(categoryNameError({ categories: [{ name: 'Work', repos: [] }, { name: 'Home', repos: [] }], pinned: [] }, 'home', 'Work')).toBe('A category named "home" exists')
  })
  it('limits the length in characters, not bytes', () => {
    expect(categoryNameError(base(), 'ố'.repeat(100))).toBeNull()
    expect(categoryNameError(base(), 'ố'.repeat(101))).toBe('The name is too long (at most 100 characters)')
  })
  it('accepts a new name', () => { expect(categoryNameError(base(), 'Home')).toBeNull() })
})

describe('editing', () => {
  it('adds a trimmed category at the end and does not mutate the input', () => {
    const d = base()
    const n = addCategory(d, ' Home ')
    expect(n.categories.map(c => c.name)).toEqual(['Work', 'Home'])
    expect(n.categories[1].repos).toEqual([])
    expect(d.categories).toHaveLength(1)
  })
  it('renames in place, keeping the repositories and the order', () => {
    const d = addCategory(base(), 'Home')
    const n = renameCategory(d, 'Work', ' Job ')
    expect(n.categories).toEqual([{ name: 'Job', repos: ['/b', '/c'] }, { name: 'Home', repos: [] }])
  })
  it('deletes a category and keeps the order of the others', () => {
    const d: Dashboard = { categories: [{ name: 'A', repos: [] }, { name: 'B', repos: ['/x'] }, { name: 'C', repos: [] }], pinned: ['/x'] }
    const n = deleteCategory(d, 'B')
    expect(n.categories.map(c => c.name)).toEqual(['A', 'C'])
    expect(n.pinned).toEqual(['/x'])
  })
  it('moves a path from one category to another', () => {
    const d = addCategory(base(), 'Home')
    const n = moveToCategory(d, '/b', 'Home')
    expect(n.categories).toEqual([{ name: 'Work', repos: ['/c'] }, { name: 'Home', repos: ['/b'] }])
  })
  it('does not list a path twice when moving to the category it is in', () => {
    expect(moveToCategory(base(), '/b', 'Work').categories[0].repos).toEqual(['/c', '/b'])
  })
  it('removes a path from its category with null', () => {
    const n = moveToCategory(base(), '/b', null)
    expect(n.categories[0].repos).toEqual(['/c'])
  })
  it('toggles a pin; twice gives the original', () => {
    const d = base()
    expect(togglePin(d, '/a').pinned).toEqual(['/c', '/a'])
    expect(togglePin(togglePin(d, '/a'), '/a')).toEqual(d)
    expect(togglePin(d, '/c').pinned).toEqual([])
  })
  it('forgets a repository everywhere', () => {
    const n = forgetRepo(base(), '/c')
    expect(n.pinned).toEqual([])
    expect(n.categories[0].repos).toEqual(['/b'])
  })
})

describe('collapsed sections', () => {
  it('reads the stored list', () => {
    expect(parseCollapsed('["pinned","cat:Work"]')).toEqual(['pinned', 'cat:Work'])
    expect(parseCollapsed(null)).toEqual([])
  })
  it('ignores a stored value that is not a list of strings', () => {
    expect(parseCollapsed('{not json')).toEqual([])
    expect(parseCollapsed('{"a":1}')).toEqual([])
    expect(parseCollapsed('["a",1]')).toEqual(['a'])
  })
  it('toggles an id', () => {
    expect(toggleCollapsed(['a'], 'b')).toEqual(['a', 'b'])
    expect(toggleCollapsed(['a', 'b'], 'a')).toEqual(['b'])
  })
})

describe('renameCollapsed', () => {
  it('moves the key of a renamed category', () => {
    expect(renameCollapsed(['pinned', 'cat:Work'], 'Work', ' Job ')).toEqual(['pinned', 'cat:Job'])
  })
  it('leaves the list alone when the category was not collapsed', () => {
    expect(renameCollapsed(['pinned'], 'Work', 'Job')).toEqual(['pinned'])
  })
  it('does not touch another category with a similar name', () => {
    expect(renameCollapsed(['cat:Work2'], 'Work', 'Job')).toEqual(['cat:Work2'])
  })
})

describe('removeBlockedReason', () => {
  const d = base()
  it('allows everything when editable', () => {
    expect(removeBlockedReason(d, '/c', false)).toBeNull()
  })
  it('blocks a pinned or categorised repository when read-only', () => {
    expect(removeBlockedReason(d, '/c', true)).toMatch(/read-only/)
    expect(removeBlockedReason(d, '/b', true)).toMatch(/read-only/)
  })
  it('lets a recent-only repository go when read-only', () => {
    expect(removeBlockedReason(d, '/a', true)).toBeNull()
  })
})
