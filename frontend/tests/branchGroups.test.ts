import { describe, expect, it } from 'vitest'
import type { Branch } from '../src/api/types'
import { groupRemoteBranches } from '../src/features/branches/branchGroups'

const br = (name: string, isRemote = true): Branch => ({
  name, fullName: name, isRemote, isCurrent: false, hash: '', upstream: '', ahead: 0, behind: 0,
  upstreamGone: false, subject: '', commitDate: 0,
})

describe('groupRemoteBranches', () => {
  it('groups by the longest configured remote name and falls back to the first segment', () => {
    const branches = [br('my/fork/x'), br('my/y'), br('ü-origin/main'), br('origin/feat/a'), br('lost/z'), br('master', false)]
    const groups = groupRemoteBranches(branches, ['my', 'my/fork', 'origin', 'ü-origin'])
    expect(groups.map(g => [g.remote, g.branches.map(b => b.short)])).toEqual([
      ['lost', ['z']], ['my', ['y']], ['my/fork', ['x']], ['origin', ['feat/a']], ['ü-origin', ['main']],
    ])
    expect(groups[2].branches[0].branch.name).toBe('my/fork/x')
  })

  it('handles remote names with spaces and dots, and ignores local branches', () => {
    const groups = groupRemoteBranches([br('my remote/a'), br('v1.0/b'), br('x', false)], ['my remote', 'v1.0'])
    expect(groups.map(g => g.remote)).toEqual(['my remote', 'v1.0'])
  })

  it('prefers the longer remote when one name prefixes another', () => {
    const groups = groupRemoteBranches([br('a/b/x'), br('a/y')], ['a', 'a/b'])
    expect(groups.map(g => [g.remote, g.branches.map(b => b.short)])).toEqual([['a', ['y']], ['a/b', ['x']]])
  })
})
