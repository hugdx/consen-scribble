import type { Status } from '../api/types'

export type ConfirmKey = 'discardChanges' | 'cleanWorkingTree' | 'resetHard' | 'createEmptyBranch' | 'abortOperation' | 'dropCommits'
  | 'removeNote' | 'stopBisect' | 'undoCommit' | 'checkoutCommit' | 'deleteBranch' | 'forceDeleteBranch' | 'deleteRemoteBranch'
  | 'deleteObsoleteBranches' | 'forcePush' | 'removeRemote' | 'pruneRemote' | 'dropStash' | 'clearStashes' | 'removeWorktree'
  | 'pruneWorktrees' | 'removeSubmodule' | 'gcPruneNow' | 'deleteIndexLock' | 'killGitProcesses' | 'lfsForceUnlock'
  | 'disableSparse' | 'overwritePatchFiles' | 'closeRunningTerminal' | 'discardMergeEdits'

/** never: switchable; always: cannot be switched off; dirty: still asked while tracked changes exist. */
export type ConfirmLock = 'never' | 'always' | 'dirty'

export interface ConfirmSpec { key: ConfirmKey; group: string; label: string; lock: ConfirmLock }

const WD = 'Working directory'
const HIST = 'History'
const BR = 'Branches'
const WT = 'Worktrees and submodules'
const MAINT = 'Maintenance'

export const CONFIRMATIONS: readonly ConfirmSpec[] = [
  { key: 'discardChanges', group: WD, label: 'Discard uncommitted changes', lock: 'always' },
  { key: 'cleanWorkingTree', group: WD, label: 'Clean untracked files', lock: 'always' },
  { key: 'resetHard', group: HIST, label: 'Reset hard / merge', lock: 'dirty' },
  { key: 'createEmptyBranch', group: HIST, label: 'Create an empty (orphan) branch that clears files', lock: 'dirty' },
  { key: 'abortOperation', group: HIST, label: 'Abort merge / rebase / cherry-pick / revert', lock: 'dirty' },
  { key: 'dropCommits', group: HIST, label: 'Drop commits in interactive rebase', lock: 'never' },
  { key: 'removeNote', group: HIST, label: 'Remove a git note', lock: 'never' },
  { key: 'stopBisect', group: HIST, label: 'Stop bisecting', lock: 'never' },
  { key: 'undoCommit', group: HIST, label: 'Undo the last commit', lock: 'never' },
  { key: 'checkoutCommit', group: HIST, label: 'Check out a commit (detached HEAD)', lock: 'never' },
  { key: 'deleteBranch', group: BR, label: 'Delete a merged local branch', lock: 'never' },
  { key: 'forceDeleteBranch', group: BR, label: 'Force-delete an unmerged branch', lock: 'never' },
  { key: 'deleteRemoteBranch', group: BR, label: 'Delete a branch on the remote', lock: 'never' },
  { key: 'deleteObsoleteBranches', group: BR, label: 'Delete obsolete branches', lock: 'never' },
  { key: 'forcePush', group: 'Remote', label: 'Force push or delete remote refs', lock: 'never' },
  { key: 'removeRemote', group: 'Remote', label: 'Remove a remote', lock: 'never' },
  { key: 'pruneRemote', group: 'Remote', label: 'Prune remote-tracking branches', lock: 'never' },
  { key: 'dropStash', group: 'Stash', label: 'Drop a stash', lock: 'never' },
  { key: 'clearStashes', group: 'Stash', label: 'Clear all stashes', lock: 'never' },
  { key: 'removeWorktree', group: WT, label: 'Remove a worktree', lock: 'never' },
  { key: 'pruneWorktrees', group: WT, label: 'Prune worktrees', lock: 'never' },
  { key: 'removeSubmodule', group: WT, label: 'Remove a submodule', lock: 'never' },
  { key: 'gcPruneNow', group: MAINT, label: 'Compress with "prune now"', lock: 'never' },
  { key: 'deleteIndexLock', group: MAINT, label: 'Delete index.lock', lock: 'always' },
  { key: 'killGitProcesses', group: MAINT, label: 'Kill git processes', lock: 'always' },
  { key: 'lfsForceUnlock', group: MAINT, label: 'Force-unlock a Git LFS lock', lock: 'never' },
  { key: 'disableSparse', group: MAINT, label: 'Disable sparse checkout', lock: 'never' },
  { key: 'overwritePatchFiles', group: 'Files', label: 'Overwrite existing patch files', lock: 'never' },
  { key: 'discardMergeEdits', group: WD, label: 'Close the merge editor with unsaved resolutions', lock: 'never' },
  { key: 'closeRunningTerminal', group: 'Console', label: 'Close a tab or repository while its console is running', lock: 'never' },
]

const BY_KEY = new Map(CONFIRMATIONS.map(c => [c.key as string, c]))

export const isConfirmKey = (k: string): k is ConfirmKey => BY_KEY.has(k)

const lockOf = (key: ConfirmKey): ConfirmLock => BY_KEY.get(key)?.lock ?? 'never'

/** Whether the confirmation must be shown: locked keys always, dirty keys while tracked changes exist, else unless switched off. */
export function needsConfirm(key: ConfirmKey, prefs: Partial<Record<string, boolean>>, dirty = false): boolean {
  const lock = lockOf(key)
  if (lock === 'always') return true
  if (lock === 'dirty' && dirty) return true
  return prefs[key] !== false
}

/** Staged, conflicted or modified tracked files: content no git object holds yet. Untracked and ignored files do not count. */
export function hasTrackedChanges(s: Pick<Status, 'staged' | 'unstaged' | 'conflicts'> | null): boolean {
  if (!s) return false
  if (s.staged.length + s.conflicts.length > 0) return true
  return s.unstaged.some(f => f.state !== 'untracked' && f.state !== 'ignored')
}

/** The "Don't ask again" checkbox label, or null when the confirmation cannot be switched off. */
export function dontAskLabel(key: ConfirmKey): string | null {
  const lock = lockOf(key)
  if (lock === 'always') return null
  return lock === 'dirty' ? "Don't ask again when there are no uncommitted changes" : "Don't ask again"
}

/**
 * Where each confirmation is asked (paths relative to frontend/src). A test checks that the file names its key,
 * so a site that is never wired fails it.
 */
export const CONFIRM_SITES: readonly (readonly [file: string, key: ConfirmKey])[] = [
  ['features/sparse/SparseDialog.tsx', 'disableSparse'],
  ['features/patch/FormatPatchDialog.tsx', 'overwritePatchFiles'],
  ['features/worktrees/WorktreeDialogs.tsx', 'removeWorktree'],
  ['features/worktrees/WorktreeDialogs.tsx', 'discardChanges'],
  ['features/worktrees/WorktreeDialogs.tsx', 'pruneWorktrees'],
  ['features/bisect/BisectShared.tsx', 'stopBisect'],
  ['features/tools/ObsoleteBranchesDialog.tsx', 'deleteObsoleteBranches'],
  ['features/submodules/SubmodulesShared.tsx', 'removeSubmodule'],
  ['features/submodules/ManageSubmodulesDialog.tsx', 'discardChanges'],
  ['features/maintenance/GcDialog.tsx', 'gcPruneNow'],
  ['features/maintenance/IndexLockDialog.tsx', 'deleteIndexLock'],
  ['features/maintenance/KillProcessesDialog.tsx', 'killGitProcesses'],
  ['features/lfs/LfsDialog.tsx', 'lfsForceUnlock'],
  ['features/history/useFileTreeMenu.tsx', 'discardChanges'],
  ['features/worktree/useWorktreeMenu.tsx', 'discardChanges'],
  ['features/history/CommitActionDialogs.tsx', 'resetHard'],
  ['features/history/CommitActionDialogs.tsx', 'checkoutCommit'],
  ['features/conflicts/ResolveConflictsDialog.tsx', 'resetHard'],
  ['features/branches/CheckoutHost.tsx', 'discardChanges'],
  ['features/branches/CreateBranchDialog.tsx', 'createEmptyBranch'],
  ['features/branches/OperationBanner.tsx', 'abortOperation'],
  ['features/rebase/InteractiveRebaseDialog.tsx', 'dropCommits'],
  ['features/history/CommitDetails.tsx', 'removeNote'],
  ['features/branches/DeleteBranchDialog.tsx', 'deleteBranch'],
  ['features/branches/DeleteBranchDialog.tsx', 'deleteRemoteBranch'],
  ['features/branches/DeleteBranchDialog.tsx', 'forceDeleteBranch'],
  ['features/branches/DeleteBranchesDialog.tsx', 'forceDeleteBranch'],
  ['features/remote/PushDialog.tsx', 'forcePush'],
  ['features/remote/RemotesDialog.tsx', 'removeRemote'],
  ['features/remote/RemotesDialog.tsx', 'pruneRemote'],
  ['features/history/HistoryView.tsx', 'dropStash'],
  ['features/branches/BranchesSidebar.tsx', 'dropStash'],
  ['features/stash/StashMenu.tsx', 'dropStash'],
  ['features/stash/StashMenu.tsx', 'clearStashes'],
  ['features/worktree/WorktreeView.tsx', 'discardChanges'],
  ['features/worktree/WorktreeView.tsx', 'undoCommit'],
  ['features/worktree/CleanDialog.tsx', 'cleanWorkingTree'],
  ['features/console/ConsoleHost.tsx', 'closeRunningTerminal'],
  ['features/mergeeditor/MergeEditorDialog.tsx', 'discardMergeEdits'],
  ['features/console/terminalRegistry.ts', 'closeRunningTerminal'],
]
