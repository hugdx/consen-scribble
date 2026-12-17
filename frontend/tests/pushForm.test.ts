import { describe, expect, it } from 'vitest'
import type { Branch, PushOptions } from '../src/api/types'
import {
  applyHeads, dangerLines, initialRows, pushFormError, pushOptions, refreshRows, rowsToRefspecs, type PushForm, type PushRow,
} from '../src/features/remote/pushForm'

const br = (name: string, o: Partial<Branch> = {}): Branch => ({
  name, fullName: name, isRemote: false, isCurrent: false, hash: '', upstream: '', ahead: 0, behind: 0,
  upstreamGone: false, subject: '', commitDate: 0, ...o,
})
const bs: Branch[] = [
  br('wip'), br('main', { isCurrent: true, upstream: 'origin/main' }), br('feat', { upstream: 'origin/feature-x' }),
  br('origin/main', { isRemote: true }), br('origin/feature-x', { isRemote: true }),
]
const base: PushOptions = {
  remote: 'origin', branch: '', refspecs: [], allBranches: false, allTags: false, tagName: '',
  setUpstream: false, force: false, forceIfIncludes: false, tags: false, recurseSubmodules: '',
}
const row = (local: string, remote: string, o: Partial<PushRow> = {}): PushRow =>
  ({ local, remote, push: false, force: false, del: false, isNew: false, ...o })

describe('initialRows', () => {
  it('uses the upstream name, sorts by local name, pushes the current branch', () => {
    expect(initialRows(bs, 'origin', null)).toEqual([
      row('feat', 'feature-x'), row('main', 'main', { push: true }), row('wip', 'wip', { isNew: true }),
    ])
  })
  it('marks rows missing from the remote heads as new', () => {
    const rows = initialRows(bs, 'origin', ['main'])
    expect(rows.find(r => r.local === 'feat')!.isNew).toBe(true)
    expect(rows.find(r => r.local === 'main')!.isNew).toBe(false)
  })
  it('falls back to the local name for another remote', () => {
    const rows = initialRows(bs, 'ü-fork', null)
    expect(rows.find(r => r.local === 'feat')!.remote).toBe('feat')
    expect(rows.every(r => r.isNew)).toBe(true)
  })
})

describe('refreshRows / applyHeads', () => {
  it('keeps flags of existing rows by local name', () => {
    const old = [row('feat', 'x', { push: true, force: true })]
    const fresh = initialRows(bs, 'origin', null)
    const r = refreshRows(old, fresh)
    expect(r.find(x => x.local === 'feat')).toMatchObject({ remote: 'feature-x', push: true, force: true })
    expect(r.find(x => x.local === 'main')!.push).toBe(true) // not in old: fresh default
  })
  it('keeps a remote name the user edited, refreshes the others', () => {
    const old = [row('feat', 'mine', { edited: true }), row('main', 'stale')]
    const r = refreshRows(old, initialRows(bs, 'origin', null))
    expect(r.find(x => x.local === 'feat')!.remote).toBe('mine')
    expect(r.find(x => x.local === 'main')!.remote).toBe('main')
  })
  it('applyHeads recomputes isNew and keeps edits', () => {
    const r = applyHeads([row('a', 'a', { push: true }), row('b', 'refs/heads/b'), row('c', '')], ['b'])
    expect(r.map(x => x.isNew)).toEqual([true, false, false])
    expect(r[0].push).toBe(true)
  })
})

describe('rowsToRefspecs', () => {
  it('keeps pushed and deleted rows only', () => {
    expect(rowsToRefspecs([
      row('main', 'main', { push: true, force: true }), row('wip', 'wip', { push: true }),
      row('feat', 'feature-x', { del: true }), row('skip', 'skip'),
    ])).toEqual([
      { local: 'main', remote: 'main', force: true, delete: false },
      { local: 'wip', remote: 'wip', force: false, delete: false },
      { local: '', remote: 'feature-x', force: false, delete: true },
    ])
  })
})

describe('rowsToRefspecs force + delete', () => {
  it('a row with force and delete is a plain delete', () =>
    expect(rowsToRefspecs([row('a', 'a', { push: true, force: true, del: true })]))
      .toEqual([{ local: '', remote: 'a', force: false, delete: true }]))
})

describe('dangerLines', () => {
  const refspecs = rowsToRefspecs([
    row('main', 'main', { push: true, force: true }), row('wip', 'wip', { push: true }), row('feat', 'feature-x', { del: true }),
  ])
  it('lists forced rows and deletions', () =>
    expect(dangerLines({ ...base, refspecs }, 'origin')).toEqual(['Force push main → main', 'Delete origin/feature-x']))
  it('global force lists every pushed ref', () => {
    expect(dangerLines({ ...base, branch: 'main', force: true }, 'origin')).toEqual(['Force push main → main'])
    expect(dangerLines({ ...base, force: true, refspecs }, 'origin'))
      .toEqual(['Force push main → main', 'Force push wip → wip', 'Delete origin/feature-x'])
    expect(dangerLines({ ...base, force: true, allBranches: true }, 'origin')).toEqual(['Force push all branches'])
  })
  it('global force with also-push-tags says the tags are forced', () =>
    expect(dangerLines({ ...base, branch: 'main', force: true, tags: true }, 'origin'))
      .toEqual(['Force push main → main', 'Force push all tags']))
  it('plain push has none', () => expect(dangerLines({ ...base, branch: 'main' }, 'origin')).toEqual([]))
})

describe('pushFormError', () => {
  const heads = ['main']
  const several = (refspecs: PushOptions['refspecs']) => ({ ...base, refspecs })
  it('needs a remote', () => expect(pushFormError({ ...base, remote: ' ' }, 'current', heads)).toBe('Choose a remote'))
  it('several with none selected', () =>
    expect(pushFormError(several([]), 'several', heads)).toBe('Select at least one branch to push or delete'))
  it('delete needs a remote branch', () =>
    expect(pushFormError(several([{ local: '', remote: ' ', force: false, delete: true }]), 'several', heads))
      .toBe('Enter the remote branch to delete'))
  it('a commit needs a remote branch name; branch, HEAD and refs/ do not', () => {
    const r = (local: string) => several([{ local, remote: '', force: false, delete: false }])
    expect(pushFormError(r('1234abc'), 'several', heads)).toBe('Enter the remote branch name for 1234abc')
    expect(pushFormError(r('main'), 'several', heads)).toBeNull()
    expect(pushFormError(r('HEAD'), 'several', heads)).toBeNull()
    expect(pushFormError(r('refs/tags/v1'), 'several', heads)).toBeNull()
    expect(pushFormError(several([{ local: '1234abc', remote: 'x', force: false, delete: false }]), 'several', heads)).toBeNull()
  })
  it('one tag needs a name', () => {
    expect(pushFormError(base, 'tag', heads)).toBe('Choose a tag')
    expect(pushFormError({ ...base, tagName: 'v1' }, 'tag', heads)).toBeNull()
  })
  it('current branch needs a name; all branches cannot go with tags', () => {
    expect(pushFormError(base, 'current', heads)).toBe('Check out a branch to push')
    expect(pushFormError({ ...base, branch: 'main' }, 'current', heads)).toBeNull()
    expect(pushFormError({ ...base, allBranches: true, tags: true }, 'all', heads)).toBe('All branches cannot be pushed together with tags')
    expect(pushFormError({ ...base, allBranches: true }, 'all', heads)).toBeNull()
    expect(pushFormError(base, 'tags', heads)).toBeNull()
  })
})

describe('pushOptions', () => {
  const form: PushForm = {
    remote: ' origin ', mode: 'current', branch: 'main', remoteBranch: 'main', rows: [], tagName: '',
    setUpstream: true, tags: true, force: false, forceIfIncludes: true, recurseSubmodules: '',
  }
  it('same remote name sends branch', () =>
    expect(pushOptions(form)).toMatchObject({ remote: 'origin', branch: 'main', refspecs: [], setUpstream: true, tags: true, forceIfIncludes: false }))
  it('different remote name sends one refspec', () =>
    expect(pushOptions({ ...form, remoteBranch: 'other' })).toMatchObject({
      branch: '', refspecs: [{ local: 'main', remote: 'other', force: false, delete: false }] }))
  it('several sends rows, no set-upstream; if-includes only with a force', () => {
    const f = { ...form, mode: 'several' as const, rows: [row('a', 'a', { push: true, force: true })] }
    expect(pushOptions(f)).toMatchObject({ branch: '', setUpstream: false, forceIfIncludes: true,
      refspecs: [{ local: 'a', remote: 'a', force: true, delete: false }] })
  })
  it('all branches never carries tags; tag modes send an explicit remote', () => {
    expect(pushOptions({ ...form, mode: 'all' })).toMatchObject({ allBranches: true, tags: false, setUpstream: false, remote: 'origin' })
    expect(pushOptions({ ...form, mode: 'tags' })).toMatchObject({ allTags: true, tags: false, setUpstream: false, remote: 'origin' })
    expect(pushOptions({ ...form, mode: 'tag', tagName: 'v1' })).toMatchObject({ tagName: 'v1', allTags: false, remote: 'origin' })
  })
})
