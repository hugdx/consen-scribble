import { useEffect, useRef } from 'react'

/**
 * Keyboard shortcuts, with Git Extensions' default keys (its
 * HotkeySettingsManager.CreateDefaultSettings).
 *
 * Global shortcuts are listed in GLOBAL_HOTKEYS: <HotkeyListener/> turns a key
 * press into a command, and whichever mounted component registered that
 * command with useCommand() runs it (the History view handles "goToParent",
 * the Commit view "focusPane1", ...). Shortcuts that only make sense where the
 * focus is (a file list, a dialog) are handled by that component; they are
 * listed in LOCAL_HOTKEYS so the shortcuts dialog shows them too.
 */

export type Command =
  | 'refresh' | 'openRepo' | 'closeRepo' | 'shortcuts' | 'settings'
  | 'commit' | 'createBranch' | 'createTag' | 'checkoutBranch' | 'merge' | 'rebase'
  | 'pull' | 'push' | 'quickFetch' | 'quickPull' | 'quickPullOrFetch' | 'quickPush'
  | 'stash' | 'stashStaged' | 'stashPop'
  | 'focusPane0' | 'focusPane1' | 'focusPane2' | 'focusPane3' | 'focusPane4'
  | 'nextTab' | 'prevTab' | 'focusFilter' | 'toggleLeftPanel' | 'findFileInCommit'
  | 'goToParent' | 'goToChild' | 'goToCommit' | 'selectCurrentRevision' | 'navigateBack' | 'navigateForward'
  | 'showAllBranches' | 'showCurrentBranchOnly' | 'resetPathFilter' | 'resetRevisionFilter'
  // internal (no key of their own)
  | 'fileTreeFind' | 'fileTreeFocus'

export interface Hotkey { keys: string; command: Command; label: string; group: string }

export const GLOBAL_HOTKEYS: Hotkey[] = [
  // Repository
  { keys: 'Ctrl+O', command: 'openRepo', label: 'Open repository', group: 'Repository' },
  { keys: 'Ctrl+W', command: 'closeRepo', label: 'Close repository', group: 'Repository' },
  { keys: 'F5', command: 'refresh', label: 'Refresh', group: 'Repository' },
  { keys: 'Ctrl+,', command: 'settings', label: 'Settings', group: 'Repository' },
  { keys: 'F1', command: 'shortcuts', label: 'Keyboard shortcuts', group: 'Repository' },
  // Commands
  { keys: 'Ctrl+Space', command: 'commit', label: 'Commit', group: 'Commands' },
  { keys: 'Ctrl+B', command: 'createBranch', label: 'Create branch', group: 'Commands' },
  { keys: 'Ctrl+T', command: 'createTag', label: 'Create tag', group: 'Commands' },
  { keys: 'Ctrl+.', command: 'checkoutBranch', label: 'Checkout branch', group: 'Commands' },
  { keys: 'Ctrl+M', command: 'merge', label: 'Merge branches', group: 'Commands' },
  { keys: 'Ctrl+Shift+E', command: 'rebase', label: 'Rebase', group: 'Commands' },
  { keys: 'Ctrl+Down', command: 'pull', label: 'Pull (options)', group: 'Commands' },
  { keys: 'Ctrl+Up', command: 'push', label: 'Push (options)', group: 'Commands' },
  { keys: 'Ctrl+Shift+Down', command: 'quickFetch', label: 'Quick fetch', group: 'Commands' },
  { keys: 'Ctrl+Shift+P', command: 'quickPull', label: 'Quick pull', group: 'Commands' },
  { keys: 'F8', command: 'quickPullOrFetch', label: 'Quick pull or fetch', group: 'Commands' },
  { keys: 'Ctrl+Shift+Up', command: 'quickPush', label: 'Quick push', group: 'Commands' },
  { keys: 'Ctrl+Alt+Up', command: 'stash', label: 'Stash', group: 'Commands' },
  { keys: 'Ctrl+Shift+Alt+Up', command: 'stashStaged', label: 'Stash staged', group: 'Commands' },
  { keys: 'Ctrl+Alt+Down', command: 'stashPop', label: 'Stash pop', group: 'Commands' },
  // Navigation
  { keys: 'Ctrl+0', command: 'focusPane0', label: 'Focus left panel', group: 'Navigation' },
  { keys: 'Ctrl+1', command: 'focusPane1', label: 'Focus commit graph (Commit tab: unstaged files)', group: 'Navigation' },
  { keys: 'Ctrl+2', command: 'focusPane2', label: 'Focus Commit info (Commit tab: diff)', group: 'Navigation' },
  { keys: 'Ctrl+3', command: 'focusPane3', label: 'Focus Diff (Commit tab: staged files)', group: 'Navigation' },
  { keys: 'Ctrl+4', command: 'focusPane4', label: 'Focus File tree (Commit tab: commit message)', group: 'Navigation' },
  { keys: 'Ctrl+Tab', command: 'nextTab', label: 'Next commit details tab', group: 'Navigation' },
  { keys: 'Ctrl+Shift+Tab', command: 'prevTab', label: 'Previous commit details tab', group: 'Navigation' },
  { keys: 'Ctrl+E', command: 'focusFilter', label: 'Focus the history filter', group: 'Navigation' },
  { keys: 'Ctrl+I', command: 'focusFilter', label: 'Revision filter', group: 'Navigation' },
  { keys: 'Ctrl+Alt+C', command: 'toggleLeftPanel', label: 'Toggle left panel', group: 'Navigation' },
  { keys: 'Ctrl+Shift+F', command: 'findFileInCommit', label: 'Find file in selected commit', group: 'Navigation' },
  // Commit graph
  { keys: 'Ctrl+P', command: 'goToParent', label: 'Go to parent commit', group: 'Commit graph' },
  { keys: 'Ctrl+N', command: 'goToChild', label: 'Go to child commit', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+G', command: 'goToCommit', label: 'Go to commit…', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+C', command: 'selectCurrentRevision', label: 'Select current revision (HEAD)', group: 'Commit graph' },
  { keys: 'Alt+Left', command: 'navigateBack', label: 'Navigate backward', group: 'Commit graph' },
  { keys: 'Alt+Right', command: 'navigateForward', label: 'Navigate forward', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+A', command: 'showAllBranches', label: 'Show all branches', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+U', command: 'showCurrentBranchOnly', label: 'Show current branch only', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+H', command: 'resetPathFilter', label: 'Reset path filter', group: 'Commit graph' },
  { keys: 'Ctrl+Shift+I', command: 'resetRevisionFilter', label: 'Reset revision filter', group: 'Commit graph' },
]

/** Shortcuts handled where the focus is (shown in the shortcuts dialog). */
export const LOCAL_HOTKEYS: { group: string; items: [string, string][] }[] = [
  { group: 'Commit graph (focused)', items: [['Delete', 'Delete branch / tag of the selected commit'], ['Up / Down', 'Previous / next commit'],
      ['Type text', 'Quick search in loaded commits'], ['Alt+Down / Alt+Up', 'Next / previous quick search match'],
      ['Shift+Click', 'Select a range of commits (cherry-pick / revert several)']] },
  {
    group: 'Commit tab (file lists)', items: [
      ['S', 'Stage selected files'], ['U', 'Unstage selected files'], ['R', 'Reset (discard) selected files'],
      ['Ctrl+S', 'Stage all'], ['Ctrl+N / Alt+Down', 'Select next file'], ['Ctrl+P / Alt+Up', 'Select previous file'],
      ['H', 'File history'], ['B', 'Blame'], ['Shift+F4', 'Open file'], ['Delete', 'Delete file'], ['Ctrl+F', 'Find file'],
      ['Ctrl+C', 'Copy full path(s)'], ['Enter', 'Stage / unstage the file'], ['Ctrl+Enter', 'Commit (in the message)'],
      ['Ctrl+Shift+Enter', 'Commit and push (in the message)'],
      ['Ctrl+Up / Ctrl+Down', 'Previous / next recent commit message (in the message)'],
    ],
  },
  {
    group: 'Commit tab (diff)', items: [
      ['Click line number', 'Select a changed line (Shift: range, Ctrl: toggle)'], ['S', 'Stage selected lines'],
      ['U', 'Unstage selected lines'], ['R', 'Reset selected lines'], ['Esc', 'Clear line selection'],
    ],
  },
  { group: 'Diff view (focused)', items: [['Ctrl+F', 'Find in diff'], ['F3 / Shift+F3', 'Next / previous match'], ['Ctrl+G', 'Go to line'], ['Ctrl+A / Ctrl+C', 'Select / copy the whole diff']] },
  {
    group: 'Diff tab (file list)', items: [
      ['F', 'Filter file in grid'], ['H', 'File history'], ['D', 'Open with difftool'], ['Ctrl+F3', 'Open this revision (temp file)'],
    ],
  },
  {
    group: 'File tree', items: [
      ['F', 'Filter file in grid'], ['H', 'View history'], ['B', 'Blame'], ['Ctrl+F', 'Find file'],
      ['Ctrl+F3', 'Open this revision (temp file)'], ['Ctrl+C', 'Copy full path'], ['Enter', 'History (file) / open (submodule)'],
    ],
  },
  {
    group: 'Resolve merge conflicts', items: [
      ['L / Ctrl+1', 'Choose local'], ['R / Ctrl+2', 'Choose remote'], ['B / Ctrl+3', 'Choose base'],
      ['M / Enter', 'Open in mergetool'], ['F5', 'Rescan merge conflicts'], ['Ctrl+A', 'Select all'],
    ],
  },
  { group: 'Interactive rebase (focused)', items: [['P / R / E / S / F / D', 'Pick / reword / edit / squash / fixup / drop'], ['Alt+Up / Alt+Down', 'Move selected commits'], ['Delete', 'Remove exec / break line']] },
  { group: 'Manage stashes', items: [['Ctrl+N', 'Next stash'], ['Ctrl+P', 'Previous stash'], ['F5', 'Refresh']] },
]

/** "Ctrl+Shift+K" for a key event (Cmd counts as Ctrl on macOS). */
export function keyName(e: KeyboardEvent | React.KeyboardEvent): string {
  const parts: string[] = []
  if (e.ctrlKey || e.metaKey) parts.push('Ctrl')
  if (e.shiftKey) parts.push('Shift')
  if (e.altKey) parts.push('Alt')
  let k = e.key
  // With Shift/Alt held, e.key may be a different character: use the physical key.
  if (/^Digit\d$/.test(e.code)) k = e.code.slice(5)
  else if (/^Key[A-Z]$/.test(e.code)) k = e.code.slice(3)
  else if (e.code === 'Period') k = '.'
  else if (e.code === 'Comma') k = ','
  else if (e.code === 'Space') k = 'Space'
  else if (k.startsWith('Arrow')) k = k.slice(5)
  else if (k.length === 1) k = k.toUpperCase()
  parts.push(k)
  return parts.join('+')
}

const handlers = new Map<Command, (() => void)[]>()

/** Runs the most recently registered handler of a command; false if none. */
export function runCommand(c: Command): boolean {
  const list = handlers.get(c)
  if (!list?.length) return false
  list[list.length - 1]()
  return true
}

/** Registers a handler for a command while the component is mounted (pass null to skip). */
export function useCommand(c: Command, fn: (() => void) | null) {
  const ref = useRef(fn)
  ref.current = fn
  const enabled = fn !== null
  useEffect(() => {
    if (!enabled) return
    const h = () => ref.current?.()
    handlers.set(c, [...(handlers.get(c) ?? []), h])
    return () => { handlers.set(c, (handlers.get(c) ?? []).filter(x => x !== h)) }
  }, [c, enabled])
}

const BY_KEY = new Map(GLOBAL_HOTKEYS.map(h => [h.keys, h.command]))

function isEditable(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null
  if (!el) return false
  return el.isContentEditable || el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT'
}

/** Window keydown handler for the global shortcuts. */
export function handleGlobalKey(e: KeyboardEvent) {
  if (e.defaultPrevented) return // a focused component handled it
  const name = keyName(e)
  // F5 would reload the web view: always refresh the repository instead.
  if (name === 'F5') { e.preventDefault(); runCommand('refresh'); return }
  const cmd = BY_KEY.get(name)
  if (!cmd) return
  // Git Extensions' dialogs are modal: while one is open leave it its own keys.
  if (document.querySelector('.fui-DialogSurface')) return
  // In a text field, keys without Ctrl/Alt keep their meaning; so do Alt+Left/Right (word moves on macOS).
  if (isEditable(e.target) && (!/Ctrl|Alt/.test(name) || name === 'Alt+Left' || name === 'Alt+Right')) return
  if (runCommand(cmd)) e.preventDefault()
}
