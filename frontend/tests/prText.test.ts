import { describe, expect, it } from 'vitest'
import type { PullRequest, RepoInfo } from '../src/api/types'
import { accumulate, branchProblem, cloneUrlFor, defaultPrBranch, mergePages, prStateLabel, repoChoices, reviewLocation } from '../src/features/hosting/prText'

const pr = (number: number, o: Partial<PullRequest> = {}): PullRequest => ({
  number, title: `t${number}`, state: 'open', draft: false, author: 'a', head: 'h', headRepo: 'o/r', base: 'main',
  url: '', created: 0, updated: 0, comments: 0, ...o,
})
const info = (full: string, clone: string, parent: RepoInfo | null = null): RepoInfo => {
  const [owner, name] = full.split('/')
  return { fullName: full, owner, name, description: '', private: false, fork: parent !== null, defaultBranch: 'main', cloneUrl: clone, sshUrl: '', htmlUrl: '', stars: 0, parent }
}

describe('prStateLabel', () => {
  it('names open, draft, closed and merged', () => {
    expect(prStateLabel(pr(1))).toBe('Open')
    expect(prStateLabel(pr(1, { draft: true }))).toBe('Draft')
    expect(prStateLabel(pr(1, { state: 'closed' }))).toBe('Closed')
    expect(prStateLabel(pr(1, { state: 'merged' }))).toBe('Merged')
  })
  it('a closed draft is Closed, not Draft', () => {
    expect(prStateLabel(pr(1, { state: 'closed', draft: true }))).toBe('Closed')
  })
})

describe('mergePages', () => {
  it('de-duplicates by number and keeps the order of first appearance', () => {
    const merged = mergePages([pr(3), pr(2)], { items: [pr(2, { title: 'newer' }), pr(1)], hasMore: false })
    expect(merged.map(p => p.number)).toEqual([3, 2, 1])
    expect(merged[1].title).toBe('newer')
  })
})

describe('accumulate', () => {
  it('appends a page of the same list and takes its hasMore', () => {
    const a = accumulate(null, 'k', { items: [pr(2)], hasMore: true })
    const b = accumulate(a, 'k', { items: [pr(1)], hasMore: false })
    expect(b.items.map(p => p.number)).toEqual([2, 1])
    expect(b.hasMore).toBe(false)
  })
  it('starts over when the list key changed', () => {
    const a = accumulate(null, 'k1', { items: [pr(2)], hasMore: true })
    expect(accumulate(a, 'k2', { items: [pr(9)], hasMore: false }).items.map(p => p.number)).toEqual([9])
  })
})

describe('defaultPrBranch', () => {
  it('is pr/<n>, then pr/<n>-2, -3', () => {
    expect(defaultPrBranch(7, [])).toBe('pr/7')
    expect(defaultPrBranch(7, ['pr/7'])).toBe('pr/7-2')
    expect(defaultPrBranch(7, ['pr/7', 'pr/7-2'])).toBe('pr/7-3')
  })
})

describe('branchProblem', () => {
  it('is empty for a free name and names the problem otherwise', () => {
    expect(branchProblem('pr/7', ['main'])).toBe('')
    expect(branchProblem('  ', [])).toBe('Enter a branch name')
    expect(branchProblem('main', ['main'])).toBe('A branch named "main" already exists')
    expect(branchProblem(' main ', ['main'])).toBe('A branch named "main" already exists')
    expect(branchProblem('-x', [])).toBe('A branch name cannot start with "-"')
  })
})

describe('repoChoices', () => {
  it('is the own repository, then the parent of a fork', () => {
    expect(repoChoices('o/r', null)).toEqual(['o/r'])
    expect(repoChoices('o/r', info('o/r', '', info('up/r', '')))).toEqual(['o/r', 'up/r'])
  })
})

describe('cloneUrlFor', () => {
  const parent = info('up/r', 'https://github.com/up/r.git')
  const fork = info('o/r', 'https://github.com/o/r.git', parent)
  it('finds the clone address of the chosen repository, case-insensitively', () => {
    expect(cloneUrlFor('o/r', fork)).toBe('https://github.com/o/r.git')
    expect(cloneUrlFor('UP/r', fork)).toBe('https://github.com/up/r.git')
  })
  it('is empty for an unknown repository or no info', () => {
    expect(cloneUrlFor('x/y', fork)).toBe('')
    expect(cloneUrlFor('o/r', null)).toBe('')
  })
})

describe('reviewLocation', () => {
  it('is path:line for a review comment and empty for a conversation comment', () => {
    expect(reviewLocation({ path: 'a/b.go', line: 12 })).toBe('a/b.go:12')
    expect(reviewLocation({ path: 'a/b.go', line: 0 })).toBe('a/b.go')
    expect(reviewLocation({ path: '', line: 0 })).toBe('')
  })
})
