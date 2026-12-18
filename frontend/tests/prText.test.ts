import { describe, expect, it } from 'vitest'
import type { PullRequest, RepoInfo } from '../src/api/types'
import { accumulate, accumulatePages, branchProblem, cloneUrlFor, defaultPrBranch, mergePages, nextPage, pick, prStateLabel, repoChoices, reviewLocation } from '../src/features/hosting/prText'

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

describe('accumulate and nextPage', () => {
  const p1 = { items: [pr(3), pr(2)], hasMore: true }
  const p2 = { items: [pr(2, { title: 'dup' }), pr(1)], hasMore: false }
  it('the first load of a list is page 1, then pages follow what was accumulated', () => {
    expect(nextPage(null, 'k')).toBe(1)
    const a = accumulate(null, 'k', 1, p1)
    expect(a.pages).toBe(1)
    expect(nextPage(a, 'k')).toBe(2)
    const b = accumulate(a, 'k', 2, p2)
    expect(b.items.map(p => p.number)).toEqual([3, 2, 1])
    expect(b.items[1].title).toBe('dup')
    expect(b.hasMore).toBe(false)
    expect(nextPage(b, 'k')).toBe(3)
  })
  it('after a key change the next load is page 1', () => {
    const a = accumulate(accumulate(null, 'open', 1, p1), 'open', 2, p2)
    expect(nextPage(a, 'closed')).toBe(1)
  })
  it('returning to an earlier key starts at page 1, never at the old page', () => {
    const open = accumulate(accumulate(null, 'open', 1, p1), 'open', 2, p2)
    const closed = accumulate(open, 'closed', 1, { items: [pr(9)], hasMore: false })
    expect(closed.items.map(p => p.number)).toEqual([9])
    expect(nextPage(closed, 'open')).toBe(1)
    const back = accumulate(closed, 'open', 1, p1)
    expect(back.pages).toBe(1)
    expect(back.items.map(p => p.number)).toEqual([3, 2])
  })
  it('a failed page leaves the count alone, so the next try is the same page', () => {
    const a = accumulate(null, 'k', 1, p1)
    // page 2 failed: nothing is accumulated
    expect(nextPage(a, 'k')).toBe(2)
  })
  it('ignores a page that is not the next one or belongs to another list', () => {
    const a = accumulate(null, 'k', 1, p1)
    expect(accumulate(a, 'k', 3, p2)).toBe(a)
    expect(accumulate(a, 'k', 1 + 0, p1).pages).toBe(1) // a fresh page 1 restarts
    expect(accumulate(a, 'other', 2, p2)).toBe(a)
    expect(accumulate(null, 'k', 2, p2).items).toEqual([])
    const done = accumulate(a, 'k', 2, p2)
    expect(accumulate(done, 'k', 2, p2)).toBe(done) // the same page twice (an effect re-run)
  })
})

describe('pick', () => {
  it('is loading while the result is not for the current key', () => {
    expect(pick<number>(null, 'a', true)).toEqual({ value: null, error: '', loading: true })
    expect(pick<number>({ key: 'old', value: 1, error: '' }, 'new', true)).toEqual({ value: null, error: '', loading: true })
  })
  it('gives the value or the error of the current key', () => {
    expect(pick<number>({ key: 'a', value: 1, error: '' }, 'a', true)).toEqual({ value: 1, error: '', loading: false })
    expect(pick<number>({ key: 'a', value: null, error: 'boom' }, 'a', true)).toEqual({ value: null, error: 'boom', loading: false })
  })
  it('a cancelled load (no value, no error) is neither loading nor an error', () => {
    expect(pick<number>({ key: 'a', value: null, error: '' }, 'a', true)).toEqual({ value: null, error: '', loading: false })
  })
  it('nothing to load shows nothing, even with an old result of that key', () => {
    expect(pick<number>({ key: 'a', value: 1, error: '' }, 'a', false)).toEqual({ value: null, error: '', loading: false })
  })
})

describe('defaultPrBranch', () => {
  it('is pr/<n>, then pr/<n>-2, -3', () => {
    expect(defaultPrBranch(7, [])).toBe('pr/7')
    expect(defaultPrBranch(7, ['pr/7'])).toBe('pr/7-2')
    expect(defaultPrBranch(7, ['pr/7', 'pr/7-2'])).toBe('pr/7-3')
    expect(defaultPrBranch(7, ['PR/7'])).toBe('pr/7-2')
  })
})

describe('branchProblem', () => {
  it('is empty for a free name and names the problem otherwise', () => {
    expect(branchProblem('pr/7', ['main'])).toBe('')
    expect(branchProblem('  ', [])).toBe('Enter a branch name')
    expect(branchProblem('main', ['main'])).toBe('A branch named "main" already exists')
    expect(branchProblem(' main ', ['main'])).toBe('A branch named "main" already exists')
    expect(branchProblem('PR/7', ['pr/7'])).toBe('A branch named "PR/7" already exists')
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

describe('accumulatePages', () => {
  const merge = (o: number[], i: number[]) => [...o, ...i.filter(x => !o.includes(x))]
  it('page 1 restarts, the next page appends, repeats and skips are ignored', () => {
    const p1 = accumulatePages(null, 'k', 1, { items: [1], hasMore: true }, merge)
    const p2 = accumulatePages(p1, 'k', 2, { items: [2, 1], hasMore: false }, merge)
    expect(p2).toEqual({ key: 'k', pages: 2, items: [1, 2], hasMore: false })
    expect(accumulatePages(p2, 'k', 2, { items: [9], hasMore: true }, merge)).toBe(p2)
    expect(accumulatePages(p1, 'k', 3, { items: [9], hasMore: true }, merge)).toBe(p1)
    expect(accumulatePages(p2, 'k', 1, { items: [7], hasMore: true }, merge).items).toEqual([7])
  })
})
