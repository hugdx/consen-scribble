import { describe, expect, it } from 'vitest'
import type { RepoInfo, RepoPage } from '../src/api/types'
import { accumulateRepos } from '../src/features/hosting/repoSearch'
import { nextPage } from '../src/features/hosting/prText'

const repo = (fullName: string, stars = 1): RepoInfo => ({
  fullName, owner: fullName.split('/')[0], name: fullName.split('/')[1], description: '', private: false, fork: false,
  defaultBranch: 'main', cloneUrl: '', sshUrl: '', htmlUrl: '', stars, parent: null,
})
const page = (names: string[], hasMore: boolean): RepoPage => ({ items: names.map(n => repo(n)), total: 9, hasMore })

describe('accumulateRepos', () => {
  it('page 1 starts a fresh list', () => {
    const old = accumulateRepos(null, 'k', 1, page(['a/x'], true))
    const fresh = accumulateRepos(old, 'k', 1, page(['b/y'], false))
    expect(fresh.items.map(r => r.fullName)).toEqual(['b/y'])
    expect(fresh).toMatchObject({ key: 'k', pages: 1, hasMore: false })
  })
  it('the next page is appended, a repeated repository once with the newer data', () => {
    const p1 = accumulateRepos(null, 'k', 1, page(['a/x', 'a/y'], true))
    const p2 = accumulateRepos(p1, 'k', 2, { items: [repo('a/y', 5), repo('a/z')], total: 9, hasMore: false })
    expect(p2.items.map(r => r.fullName)).toEqual(['a/x', 'a/y', 'a/z'])
    expect(p2.items[1].stars).toBe(5)
    expect(p2).toMatchObject({ pages: 2, hasMore: false })
  })
  it('a repeat of the latest page is ignored, page 1 again restarts', () => {
    const p1 = accumulateRepos(null, 'k', 1, page(['a/x'], true))
    const p2 = accumulateRepos(p1, 'k', 2, page(['a/y'], true))
    expect(accumulateRepos(p2, 'k', 2, page(['a/q'], false))).toBe(p2)
    const again = accumulateRepos(p2, 'k', 1, page(['b/z'], true))
    expect(again.items.map(r => r.fullName)).toEqual(['b/z'])
    expect(again.pages).toBe(1)
  })
  it('a skipped page or another list is ignored', () => {
    const p1 = accumulateRepos(null, 'k', 1, page(['a/x'], true))
    expect(accumulateRepos(p1, 'k', 3, page(['q/q'], false))).toBe(p1)
    expect(accumulateRepos(p1, 'other', 2, page(['q/q'], false))).toBe(p1)
  })
  it('works with nextPage', () => {
    const p1 = accumulateRepos(null, 'k', 1, page(['a/x'], true))
    expect(nextPage(p1, 'k')).toBe(2)
    expect(nextPage(p1, 'other')).toBe(1)
  })
})
