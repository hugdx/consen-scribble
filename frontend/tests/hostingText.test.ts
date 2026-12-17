import { describe, expect, it } from 'vitest'
import type { AccountView, Branch, HostedRemote } from '../src/api/types'
import {
  HOST_LABEL, TOKEN_KIND_LABEL, accountLabel, browserTargets, fetchSourceFor, forkRemoteName, pickHostedRemote, prHeadState,
} from '../src/features/hosting/hostingText'
import { scopedValue } from '../src/features/submodules/submoduleText'

const hosted = (remote: string, owner = 'o', name = 'r'): HostedRemote => ({
  remote, url: `https://github.com/${owner}/${name}.git`, api: true,
  repo: { kind: 'github', host: 'github.com', owner, project: '', name, webUrl: `https://github.com/${owner}/${name}`, apiUrl: 'https://api.github.com', enterprise: false },
})
const origin = hosted('origin')
const up = hosted('up', 'up', 'hello')

const branch = (name: string, o: Partial<Branch> = {}): Branch => ({
  name, fullName: name, isRemote: false, isCurrent: false, hash: 'a'.repeat(40), upstream: '', ahead: 0, behind: 0,
  upstreamGone: false, subject: '', commitDate: 0, ...o,
})

describe('labels', () => {
  it('names the host kinds and the token kinds', () => {
    expect(HOST_LABEL.azure).toBe('Azure DevOps')
    expect(TOKEN_KIND_LABEL.jenkins).toBe('Jenkins')
  })
  it('accountLabel shows kind, host and login or user', () => {
    const a: AccountView = { kind: 'github', origin: 'https://api.github.com', user: '', login: 'octo', hasToken: true, storage: { where: 'keyring', note: '' } }
    expect(accountLabel(a)).toBe('GitHub (api.github.com) · octo')
    expect(accountLabel({ ...a, kind: 'jenkins', origin: 'https://ci:8080', login: '', user: 'bob' })).toBe('Jenkins (ci:8080) · bob')
    expect(accountLabel({ ...a, login: '' })).toBe('GitHub (api.github.com)')
    expect(accountLabel({ ...a, origin: 'not a url' })).toBe('GitHub (not a url) · octo')
  })
})

describe('pickHostedRemote', () => {
  it('prefers the default remote when it is hosted', () => { expect(pickHostedRemote([origin, up], 'up')).toBe(up) })
  it('falls back to origin when the default is not hosted', () => { expect(pickHostedRemote([up, origin], 'local')).toBe(origin) })
  it('falls back to the first hosted remote without origin', () => { expect(pickHostedRemote([up], 'local')).toBe(up) })
  it('is null when nothing is hosted', () => { expect(pickHostedRemote([], 'origin')).toBeNull() })
})

describe('browserTargets', () => {
  const refs = [{ name: 'main', kind: 'branch' }, { name: 'up/feature/x', kind: 'remote' }, { name: 'v1', kind: 'tag' }]
  it('lists the commit, then each branch, remote branch and tag', () => {
    const t = browserTargets(refs, 'abc', [origin, up], 'origin')
    expect(t.map(x => [x.label, x.remote, x.target.kind, x.target.ref])).toEqual([
      ['Commit', 'origin', 'commit', 'abc'],
      ['Branch main', 'origin', 'branch', 'main'],
      ['Branch feature/x on up', 'up', 'branch', 'feature/x'],
      ['Tag v1', 'origin', 'tag', 'v1'],
    ])
  })
  it('omits a remote branch of an unhosted remote and HEAD pointers', () => {
    const t = browserTargets([{ name: 'other/x', kind: 'remote' }, { name: 'origin/HEAD', kind: 'remote' }, { name: 'HEAD', kind: 'head' }], 'abc', [origin], 'origin')
    expect(t.map(x => x.label)).toEqual(['Commit'])
  })
  it('is empty without a hosted remote', () => { expect(browserTargets(refs, 'abc', [], 'origin')).toEqual([]) })
})

describe('forkRemoteName', () => {
  it('uses the owner, then fork, then fork-N', () => {
    expect(forkRemoteName('octo', ['origin'])).toBe('octo')
    expect(forkRemoteName('octo', ['octo'])).toBe('fork')
    expect(forkRemoteName('octo', ['octo', 'fork'])).toBe('fork-2')
    expect(forkRemoteName('octo', ['octo', 'fork', 'fork-2'])).toBe('fork-3')
  })
})

describe('prHeadState', () => {
  it('is missing without the remote branch', () => {
    expect(prHeadState([branch('feat')], 'feat', 'up')).toEqual({ kind: 'missing', ahead: 0 })
  })
  it('is ahead when the local branch tracks the remote branch and has commits to push', () => {
    const bs = [branch('feat', { upstream: 'up/feat', ahead: 2 }), branch('up/feat', { isRemote: true })]
    expect(prHeadState(bs, 'feat', 'up')).toEqual({ kind: 'ahead', ahead: 2 })
  })
  it('is ok when equal', () => {
    const bs = [branch('feat', { upstream: 'up/feat' }), branch('up/feat', { isRemote: true })]
    expect(prHeadState(bs, 'feat', 'up')).toEqual({ kind: 'ok', ahead: 0 })
  })
  it('is ok when the local branch is ahead of another upstream', () => {
    const bs = [branch('feat', { upstream: 'origin/feat', ahead: 3 }), branch('up/feat', { isRemote: true })]
    expect(prHeadState(bs, 'feat', 'up')).toEqual({ kind: 'ok', ahead: 0 })
  })
})

describe('fetchSourceFor', () => {
  it('names the remote that holds the pull request repository', () => {
    expect(fetchSourceFor('up/hello', [origin, up])).toBe('up')
    expect(fetchSourceFor('x/y', [origin, up])).toBe('')
  })
})

describe('scoped hosted remotes', () => {
  it('never shows one repository\'s remotes for another', () => {
    expect(scopedValue({ root: '/a', value: [origin] }, '/b', [] as HostedRemote[])).toEqual([])
  })
})
