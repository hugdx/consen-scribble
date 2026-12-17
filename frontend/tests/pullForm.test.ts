import { describe, expect, it } from 'vitest'
import { DEFAULT_PULL_FORM, pullFormError, pullOptions, pullTitle } from '../src/features/remote/pullForm'

describe('pullOptions', () => {
  it('trims and clears url for the remote source', () => {
    expect(pullOptions({ ...DEFAULT_PULL_FORM, remote: ' origin ', branch: ' main ', mode: 'ff-only' }))
      .toEqual({ remote: 'origin', url: '', branch: 'main', mode: 'ff-only', autostash: false, prune: false })
  })
  it('clears remote for the url source', () => {
    const o = pullOptions({ ...DEFAULT_PULL_FORM, source: 'url', remote: 'origin', url: ' /x.git ' })
    expect(o.remote).toBe('')
    expect(o.url).toBe('/x.git')
  })
})

describe('pullFormError', () => {
  it('requires a url for the url source', () =>
    expect(pullFormError({ ...DEFAULT_PULL_FORM, source: 'url', url: '  ' })).toBe('Enter the URL to pull from'))
  it('default form is valid', () => expect(pullFormError(DEFAULT_PULL_FORM)).toBeNull())
})

describe('pullTitle', () => {
  it('names fetch-only mode Fetch, everything else Pull', () => {
    expect(pullTitle('fetch')).toBe('Fetch')
    for (const m of ['', 'merge', 'rebase', 'ff-only'] as const) expect(pullTitle(m)).toBe('Pull')
  })
})
