import { describe, expect, it } from 'vitest'
import { parseRefspecs, planRemoteSave } from '../src/features/remote/remoteForm'
import type { Remote } from '../src/api/types'

const remote: Remote = {
  name: 'o.r i/g', fetchUrl: 'https://x/a.git', pushUrl: 'https://x/a.git', pushUrlSet: false,
  fetchRefspecs: ['+refs/heads/*:refs/remotes/o/*'],
}
const same = { url: remote.fetchUrl, separatePush: false, pushUrl: '', refspecs: remote.fetchRefspecs.join('\n') }

describe('parseRefspecs', () => {
  it('splits lines, trims, drops blanks', () => {
    expect(parseRefspecs(' a \r\n\n b\n  \n')).toEqual(['a', 'b'])
    expect(parseRefspecs('')).toEqual([])
  })
})

describe('planRemoteSave', () => {
  it('is empty when nothing changed', () => {
    expect(planRemoteSave(remote, same)).toEqual([])
  })
  it('orders URL, push URL, refspecs', () => {
    const plan = planRemoteSave(remote, { url: 'u2', separatePush: true, pushUrl: 'p2', refspecs: 'x\ny' })
    expect(plan).toEqual([
      { kind: 'url', value: 'u2' }, { kind: 'pushUrl', value: 'p2' }, { kind: 'refspecs', value: ['x', 'y'] },
    ])
  })
  it('unsets a configured push URL when the checkbox is cleared', () => {
    const r = { ...remote, pushUrlSet: true, pushUrl: 'p' }
    expect(planRemoteSave(r, { ...same, separatePush: false, pushUrl: 'p' })).toEqual([{ kind: 'pushUrl', value: '' }])
  })
  it('does nothing for an unchanged separate push URL', () => {
    const r = { ...remote, pushUrlSet: true, pushUrl: 'p' }
    expect(planRemoteSave(r, { ...same, separatePush: true, pushUrl: 'p' })).toEqual([])
  })
  it('sets a push URL when newly enabled, even if equal to the fetch URL', () => {
    expect(planRemoteSave(remote, { ...same, separatePush: true, pushUrl: remote.fetchUrl }))
      .toEqual([{ kind: 'pushUrl', value: remote.fetchUrl }])
  })
  it('ignores an empty separate push URL (cannot set empty)', () => {
    expect(planRemoteSave(remote, { ...same, separatePush: true, pushUrl: '  ' })).toEqual([])
  })
  it('clears refspecs when the text is emptied', () => {
    expect(planRemoteSave(remote, { ...same, refspecs: '' })).toEqual([{ kind: 'refspecs', value: [] }])
  })
})
