/**
 * The global shortcut table and the pure logic around it (effective keys, validation, conflicts).
 * No React, no DOM and no store imports: it is unit-tested on its own.
 *
 * Default keys are Git Extensions' (its HotkeySettingsManager.CreateDefaultSettings). Each entry has
 * an id (the command, except the second "focus filter" key, which is revisionFilter): the user's
 * overrides are stored by id in Settings.hotkeys, where '' means unassigned.
 */

import type { EntryTarget } from '../components/textEntry'

export type Command =
  | 'newRepoTab' | 'nextRepoTab' | 'prevRepoTab' | 'toggleConsole'
  | 'refresh' | 'openRepo' | 'closeRepo' | 'shortcuts' | 'settings' | 'outputHistory'
  | 'commit' | 'createBranch' | 'createTag' | 'checkoutBranch' | 'merge' | 'rebase'
  | 'pull' | 'push' | 'quickFetch' | 'quickPull' | 'quickPullOrFetch' | 'quickPush'
  | 'stash' | 'stashStaged' | 'stashPop'
  | 'focusPane0' | 'focusPane1' | 'focusPane2' | 'focusPane3' | 'focusPane4'
  | 'nextTab' | 'prevTab' | 'focusFilter' | 'toggleLeftPanel' | 'findFileInCommit'
  | 'goToParent' | 'goToChild' | 'goToCommit' | 'selectCurrentRevision' | 'navigateBack' | 'navigateForward'
  | 'showAllBranches' | 'showCurrentBranchOnly' | 'resetPathFilter' | 'resetRevisionFilter'
  // internal (no key of their own)
  | 'fileTreeFind' | 'fileTreeFocus' | 'manageStashes' | 'rebaseDialog'

export interface Hotkey { id: string; keys: string; command: Command; label: string; group: string }

export const GLOBAL_HOTKEYS: Hotkey[] = [
  // Repository
  { id: 'openRepo', keys: 'Ctrl+O', command: 'openRepo', label: 'Open repository', group: 'Repository' },
  { id: 'closeRepo', keys: 'Ctrl+W', command: 'closeRepo', label: 'Close repository', group: 'Repository' },
  { id: 'newRepoTab', keys: 'Ctrl+Shift+T', command: 'newRepoTab', label: 'New tab', group: 'Repository' },
  { id: 'nextRepoTab', keys: 'Ctrl+PageDown', command: 'nextRepoTab', label: 'Next tab', group: 'Repository' },
  { id: 'prevRepoTab', keys: 'Ctrl+PageUp', command: 'prevRepoTab', label: 'Previous tab', group: 'Repository' },
  { id: 'refresh', keys: 'F5', command: 'refresh', label: 'Refresh', group: 'Repository' },
  { id: 'settings', keys: 'Ctrl+,', command: 'settings', label: 'Settings', group: 'Repository' },
  { id: 'outputHistory', keys: 'Ctrl+Shift+O', command: 'outputHistory', label: 'Output history', group: 'Repository' },
  { id: 'shortcuts', keys: 'F1', command: 'shortcuts', label: 'Keyboard shortcuts', group: 'Repository' },
  // Commands
  { id: 'commit', keys: 'Ctrl+Space', command: 'commit', label: 'Commit', group: 'Commands' },
  { id: 'createBranch', keys: 'Ctrl+B', command: 'createBranch', label: 'Create branch', group: 'Commands' },
  { id: 'createTag', keys: 'Ctrl+T', command: 'createTag', label: 'Create tag', group: 'Commands' },
  { id: 'checkoutBranch', keys: 'Ctrl+.', command: 'checkoutBranch', label: 'Checkout branch', group: 'Commands' },
  { id: 'merge', keys: 'Ctrl+M', command: 'merge', label: 'Merge branches', group: 'Commands' },
  { id: 'rebase', keys: 'Ctrl+Shift+E', command: 'rebase', label: 'Rebase', group: 'Commands' },
  { id: 'pull', keys: 'Ctrl+Down', command: 'pull', label: 'Pull (options)', group: 'Commands' },
  { id: 'push', keys: 'Ctrl+Up', command: 'push', label: 'Push (options)', group: 'Commands' },
  { id: 'quickFetch', keys: 'Ctrl+Shift+Down', command: 'quickFetch', label: 'Quick fetch', group: 'Commands' },
  { id: 'quickPull', keys: 'Ctrl+Shift+P', command: 'quickPull', label: 'Quick pull', group: 'Commands' },
  { id: 'quickPullOrFetch', keys: 'F8', command: 'quickPullOrFetch', label: 'Quick pull or fetch', group: 'Commands' },
  { id: 'quickPush', keys: 'Ctrl+Shift+Up', command: 'quickPush', label: 'Quick push', group: 'Commands' },
  { id: 'stash', keys: 'Ctrl+Alt+Up', command: 'stash', label: 'Stash', group: 'Commands' },
  { id: 'stashStaged', keys: 'Ctrl+Shift+Alt+Up', command: 'stashStaged', label: 'Stash staged', group: 'Commands' },
  { id: 'stashPop', keys: 'Ctrl+Alt+Down', command: 'stashPop', label: 'Stash pop', group: 'Commands' },
  // Navigation
  { id: 'focusPane0', keys: 'Ctrl+0', command: 'focusPane0', label: 'Focus left panel', group: 'Navigation' },
  { id: 'focusPane1', keys: 'Ctrl+1', command: 'focusPane1', label: 'Focus commit graph (Commit tab: unstaged files)', group: 'Navigation' },
  { id: 'focusPane2', keys: 'Ctrl+2', command: 'focusPane2', label: 'Focus Commit info (Commit tab: diff)', group: 'Navigation' },
  { id: 'focusPane3', keys: 'Ctrl+3', command: 'focusPane3', label: 'Focus Diff (Commit tab: staged files)', group: 'Navigation' },
  { id: 'focusPane4', keys: 'Ctrl+4', command: 'focusPane4', label: 'Focus File tree (Commit tab: commit message)', group: 'Navigation' },
  { id: 'nextTab', keys: 'Ctrl+Tab', command: 'nextTab', label: 'Next commit details tab', group: 'Navigation' },
  { id: 'prevTab', keys: 'Ctrl+Shift+Tab', command: 'prevTab', label: 'Previous commit details tab', group: 'Navigation' },
  { id: 'focusFilter', keys: 'Ctrl+E', command: 'focusFilter', label: 'Focus the history filter', group: 'Navigation' },
  { id: 'revisionFilter', keys: 'Ctrl+I', command: 'focusFilter', label: 'Revision filter', group: 'Navigation' },
  { id: 'toggleConsole', keys: 'Ctrl+`', command: 'toggleConsole', label: 'Console', group: 'Navigation' },
  { id: 'toggleLeftPanel', keys: 'Ctrl+Alt+C', command: 'toggleLeftPanel', label: 'Toggle left panel', group: 'Navigation' },
  { id: 'findFileInCommit', keys: 'Ctrl+Shift+F', command: 'findFileInCommit', label: 'Find file in selected commit', group: 'Navigation' },
  // Commit graph
  { id: 'goToParent', keys: 'Ctrl+P', command: 'goToParent', label: 'Go to parent commit', group: 'Commit graph' },
  { id: 'goToChild', keys: 'Ctrl+N', command: 'goToChild', label: 'Go to child commit', group: 'Commit graph' },
  { id: 'goToCommit', keys: 'Ctrl+Shift+G', command: 'goToCommit', label: 'Go to commit…', group: 'Commit graph' },
  { id: 'selectCurrentRevision', keys: 'Ctrl+Shift+C', command: 'selectCurrentRevision', label: 'Select current revision (HEAD)', group: 'Commit graph' },
  { id: 'navigateBack', keys: 'Alt+Left', command: 'navigateBack', label: 'Navigate backward', group: 'Commit graph' },
  { id: 'navigateForward', keys: 'Alt+Right', command: 'navigateForward', label: 'Navigate forward', group: 'Commit graph' },
  { id: 'showAllBranches', keys: 'Ctrl+Shift+A', command: 'showAllBranches', label: 'Show all branches', group: 'Commit graph' },
  { id: 'showCurrentBranchOnly', keys: 'Ctrl+Shift+U', command: 'showCurrentBranchOnly', label: 'Show current branch only', group: 'Commit graph' },
  { id: 'resetPathFilter', keys: 'Ctrl+Shift+H', command: 'resetPathFilter', label: 'Reset path filter', group: 'Commit graph' },
  { id: 'resetRevisionFilter', keys: 'Ctrl+Shift+I', command: 'resetRevisionFilter', label: 'Reset revision filter', group: 'Commit graph' },
]

/** A script's shortcut, as far as conflict detection is concerned. */
export interface ScriptKey { id: string; name: string; hotkey: string }

/** The table with the user's overrides applied; unassigned entries stay in the list with keys ''. */
export function effectiveHotkeys(defs: Hotkey[], overrides: Record<string, string>): Hotkey[] {
  return defs.map(d => (Object.prototype.hasOwnProperty.call(overrides, d.id) ? { ...d, keys: overrides[d.id] } : d))
}

const MODIFIERS = ['Ctrl', 'Shift', 'Alt', 'Control', 'Meta', 'OS']

/** Why a key string cannot be a global shortcut, or null when it can. */
export function validateHotkey(keys: string): string | null {
  const parts = keys.split('+')
  const last = parts[parts.length - 1]
  if (keys === '' || MODIFIERS.includes(last)) return 'Press a key with the modifier'
  if (keys === 'F5') return 'F5 always refreshes'
  if (/^F([1-9]|1[0-2])$/.test(last)) return null
  if (parts.includes('Ctrl') || parts.includes('Alt')) return null
  return 'Use Ctrl or Alt with a letter, digit or navigation key'
}

/** Who already uses these keys (script ids are 'script:<id>'); null when free or when it is selfId. */
export function hotkeyOwner(keys: string, selfId: string, effective: Hotkey[], scripts: ScriptKey[]): { id: string; label: string } | null {
  if (keys === '') return null
  const h = effective.find(x => x.keys === keys && x.id !== selfId)
  if (h) return { id: h.id, label: h.label }
  const s = scripts.find(x => x.hotkey === keys && `script:${x.id}` !== selfId)
  return s ? { id: `script:${s.id}`, label: s.name } : null
}

/**
 * New overrides with `keys` assigned to `id`: another global hotkey holding the same keys becomes
 * unassigned, and an override equal to the default is dropped. keys '' unassigns `id`.
 */
export function assignHotkey(overrides: Record<string, string>, defs: Hotkey[], id: string, keys: string): Record<string, string> {
  const next = { ...overrides }
  const set = (hid: string, k: string) => {
    if (defs.find(d => d.id === hid)?.keys === k) delete next[hid]
    else next[hid] = k
  }
  const owner = hotkeyOwner(keys, id, effectiveHotkeys(defs, overrides), [])
  if (owner) set(owner.id, '')
  set(id, keys)
  return next
}

/** Shortcuts that change which repository is shown; they never act from a field or a terminal. */
const TAB_COMMANDS: readonly Command[] = ['newRepoTab', 'nextRepoTab', 'prevRepoTab']
/** The only shortcuts that act while a terminal has the focus (they match consoleKeyAction's 'app' keys). */
const TERMINAL_COMMANDS: readonly Command[] = [...TAB_COMMANDS, 'toggleConsole']

/** What a key press came from: the focused element, and whether a modal dialog is open. */
export interface KeyContext {
  dialogOpen: boolean
  /** The key came from inside an xterm terminal: the shell owns every key except the app keys. */
  terminal?: boolean
  target: (EntryTarget & { isContentEditable?: boolean }) | null
}

function isEditableTarget(t: KeyContext['target']): boolean {
  if (!t) return false
  const tag = t.tagName?.toUpperCase()
  return !!t.isContentEditable || tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT'
}

/**
 * True when a global shortcut must be left alone. `cmd` is undefined for a script's key.
 * - A modal dialog is open: it keeps its own keys. The busy gate does not cover long operations shown in a
 *   progress dialog or the scan dialogs, so the open dialog is the signal.
 * - A text field (a terminal's input is a textarea): keys without Ctrl/Alt keep their meaning, and so do
 *   Alt+Left/Right (word moves on macOS). The tab shortcuts never act there.
 */
export function globalKeyBlocked(name: string, cmd: Command | undefined, ctx: KeyContext): boolean {
  if (ctx.dialogOpen) return true
  if (ctx.terminal) return cmd === undefined || !TERMINAL_COMMANDS.includes(cmd)
  if (!isEditableTarget(ctx.target)) return false
  if (cmd !== undefined && TAB_COMMANDS.includes(cmd)) return true
  return !/Ctrl|Alt/.test(name) || name === 'Alt+Left' || name === 'Alt+Right'
}
