import type { CLIRequest } from '../../api/types'

export type CliFollowUp =
  | { kind: 'view'; view: 'history' | 'commit' }
  | { kind: 'command'; command: 'pull' | 'push' | 'merge' | 'manageStashes' | 'rebaseDialog' }
  | { kind: 'conflicts' }
  | { kind: 'fileHistory'; path: string; tab: 'view' | 'blame' }

export type CliAction =
  | { kind: 'none' }
  | { kind: 'refused'; command: string; reason: 'busy' | 'dialog' }
  | { kind: 'error'; message: string }
  | { kind: 'open'; root: string; followUp: CliFollowUp }
  | { kind: 'clone'; url: string; parentDir: string }
  | { kind: 'init'; dir: string }

const FOLLOW_UPS: Record<string, CliFollowUp> = {
  browse: { kind: 'view', view: 'history' },
  commit: { kind: 'view', view: 'commit' },
  pull: { kind: 'command', command: 'pull' },
  push: { kind: 'command', command: 'push' },
  merge: { kind: 'command', command: 'merge' },
  stash: { kind: 'command', command: 'manageStashes' },
  rebase: { kind: 'command', command: 'rebaseDialog' },
  mergeconflicts: { kind: 'conflicts' },
}

/**
 * What to do with one command line the backend resolved. An error is always reported first. A command is
 * refused while a git command runs or a dialog is open: swapping the repository under a dialog could aim it at the wrong one.
 */
export function planCli(req: CLIRequest, ctx: { busy: boolean; dialogOpen: boolean }): CliAction {
  if (req.error) return { kind: 'error', message: req.error }
  if (!req.command) return { kind: 'none' } // the window was only raised
  const action = ((): CliAction => {
    switch (req.command) {
      case 'clone': return { kind: 'clone', url: req.url, parentDir: req.dir }
      case 'init': return { kind: 'init', dir: req.dir }
      case 'blame': case 'filehistory':
        if (!req.root || !req.file) return { kind: 'none' }
        return { kind: 'open', root: req.root, followUp: { kind: 'fileHistory', path: req.file, tab: req.command === 'blame' ? 'blame' : 'view' } }
    }
    const followUp = FOLLOW_UPS[req.command]
    return followUp && req.root ? { kind: 'open', root: req.root, followUp } : { kind: 'none' }
  })()
  if (action.kind !== 'none' && (ctx.busy || ctx.dialogOpen)) return { kind: 'refused', command: req.command, reason: ctx.busy ? 'busy' : 'dialog' }
  return action
}

/** The command line name of a follow-up command (the internal ids manageStashes and rebaseDialog are `stash` and `rebase`). */
export function cliName(command: string): string {
  return command === 'manageStashes' ? 'stash' : command === 'rebaseDialog' ? 'rebase' : command
}
