import type { AddWorktreeOptions, Worktree } from '../../api/types'
import { baseName } from '../submodules/submoduleText'


export function worktreeLabel(w: Worktree): string {
  const name = baseName(w.path)
  if (w.bare) return `${name} (bare)`
  if (w.detached || w.branch === '') return `${name} (detached ${w.head.slice(0, 7)})`
  return `${name} [${w.branch}]`
}

export type WorktreeMenuId = 'open' | 'copyPath' | 'lock' | 'unlock' | 'move' | 'remove'

export function worktreeMenuModel(w: Worktree): { id: WorktreeMenuId; label: string; disabled: boolean }[] {
  const items: { id: WorktreeMenuId; label: string; disabled: boolean }[] = [
    { id: 'open', label: 'Open', disabled: w.current || w.prunable || w.bare },
    { id: 'copyPath', label: 'Copy path', disabled: false },
  ]
  if (!w.main) {
    items.push(w.locked ? { id: 'unlock', label: 'Unlock', disabled: false } : { id: 'lock', label: 'Lock…', disabled: false })
  }
  const fixed = w.main || w.current || w.locked || w.prunable
  items.push({ id: 'move', label: 'Move…', disabled: fixed }, { id: 'remove', label: 'Remove…', disabled: fixed })
  return items
}

export interface AddWorktreeForm {
  mode: 'existing' | 'new' | 'detach'
  branch: string; newBranch: string; startPoint: string; path: string; open: boolean
}

export function addWorktreeOptions(f: AddWorktreeForm): AddWorktreeOptions {
  const path = f.path.trim()
  switch (f.mode) {
    case 'existing': return { path, branch: f.branch.trim(), newBranch: false, startPoint: '', detach: false }
    case 'new': return { path, branch: f.newBranch.trim(), newBranch: true, startPoint: f.startPoint.trim(), detach: false }
    case 'detach': return { path, branch: '', newBranch: false, startPoint: f.startPoint.trim() || 'HEAD', detach: true }
  }
}

export function addWorktreeError(f: AddWorktreeForm): string | null {
  if (f.path.trim() === '') return 'Choose a folder for the worktree'
  if (f.mode === 'existing' && f.branch.trim() === '') return 'Choose a branch'
  if (f.mode === 'new' && f.newBranch.trim() === '') return 'Enter a name for the new branch'
  return null
}

/** `<main path>-<name>` next to the main worktree, with the separator of `mainPath`. */
export function defaultWorktreePath(mainPath: string, name: string): string {
  return `${mainPath.replace(/[/\\]+$/, '')}-${name.trim().replace(/[/\\:*?"<>|\s]/g, '-')}`
}

/** git's refusal to remove a dirty worktree (a locked one needs an unlock instead, so it does not match). */
export const needsForceRemove = (error: string): boolean => /use --force|modified or untracked files/.test(error)

/** git's refusal to remove a worktree that contains initialized submodules (only --force passes; a locked one does not match). */
export const needsForceRemoveSubmodules = (error: string): boolean => /working trees containing submodules cannot be moved or removed/.test(error)

export function pruneText(lines: string[]): string {
  return lines.length === 0 ? '' : 'These worktrees no longer exist on disk; their administrative files are removed:\n' + lines.join('\n')
}
