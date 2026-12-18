import { describe, expect, it } from 'vitest'
import { cliName, planCli } from '../src/features/cli/cliPlan'
import type { CLIRequest } from '../src/api/types'

const req = (over: Partial<CLIRequest>): CLIRequest => ({ command: '', root: '', file: '', url: '', dir: '', error: '', ...over })
const free = { busy: false, dialogOpen: false }

describe('planCli', () => {
  it.each([
    ['browse', { kind: 'view', view: 'history' }],
    ['commit', { kind: 'view', view: 'commit' }],
    ['pull', { kind: 'command', command: 'pull' }],
    ['push', { kind: 'command', command: 'push' }],
    ['merge', { kind: 'command', command: 'merge' }],
    ['stash', { kind: 'command', command: 'manageStashes' }],
    ['rebase', { kind: 'command', command: 'rebaseDialog' }],
    ['mergeconflicts', { kind: 'conflicts' }],
  ])('%s opens the repository and runs its follow-up', (command, followUp) => {
    expect(planCli(req({ command, root: '/r' }), free)).toEqual({ kind: 'open', root: '/r', followUp })
  })

  it('blame and filehistory open File history on the right tab', () => {
    expect(planCli(req({ command: 'blame', root: '/r', file: 'sub/a.txt' }), free))
      .toEqual({ kind: 'open', root: '/r', followUp: { kind: 'fileHistory', path: 'sub/a.txt', tab: 'blame' } })
    expect(planCli(req({ command: 'filehistory', root: '/r', file: 'sub/a.txt' }), free))
      .toEqual({ kind: 'open', root: '/r', followUp: { kind: 'fileHistory', path: 'sub/a.txt', tab: 'view' } })
  })

  it('clone and init open their dialogs', () => {
    expect(planCli(req({ command: 'clone', url: 'https://h/x.git', dir: '/w' }), free)).toEqual({ kind: 'clone', url: 'https://h/x.git', parentDir: '/w' })
    expect(planCli(req({ command: 'init', dir: '/w/new' }), free)).toEqual({ kind: 'init', dir: '/w/new' })
  })

  it('an error is reported', () => {
    expect(planCli(req({ error: 'not a git repository: /x' }), free)).toEqual({ kind: 'error', message: 'not a git repository: /x' })
  })

  it('an error wins over an empty command and is not refused', () => {
    const e = req({ command: '', error: 'bad' })
    expect(planCli(e, { busy: true, dialogOpen: true })).toEqual({ kind: 'error', message: 'bad' })
    expect(planCli(req({ command: 'pull', root: '/r', error: 'bad' }), { busy: true, dialogOpen: false })).toEqual({ kind: 'error', message: 'bad' })
  })

  it('is refused while busy or a dialog is open', () => {
    const r = req({ command: 'pull', root: '/r' })
    expect(planCli(r, { busy: true, dialogOpen: false })).toEqual({ kind: 'refused', command: 'pull', reason: 'busy' })
    expect(planCli(r, { busy: false, dialogOpen: true })).toEqual({ kind: 'refused', command: 'pull', reason: 'dialog' })
    expect(planCli(r, { busy: true, dialogOpen: true })).toEqual({ kind: 'refused', command: 'pull', reason: 'busy' })
    expect(planCli(req({ command: 'clone', url: 'u', dir: '/w' }), { busy: false, dialogOpen: true })).toEqual({ kind: 'refused', command: 'clone', reason: 'dialog' })
  })

  it('an empty command only raises the window', () => {
    expect(planCli(req({}), free)).toEqual({ kind: 'none' })
    expect(planCli(req({}), { busy: true, dialogOpen: true })).toEqual({ kind: 'none' })
  })

  it('a repository command without a root does nothing', () => {
    expect(planCli(req({ command: 'pull' }), free)).toEqual({ kind: 'none' })
  })
})

describe('cliName', () => {
  it('maps internal command ids back to the command line names', () => {
    expect(cliName('manageStashes')).toBe('stash')
    expect(cliName('rebaseDialog')).toBe('rebase')
    expect(cliName('pull')).toBe('pull')
  })
})
