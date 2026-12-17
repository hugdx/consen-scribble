import type { LocalChangesMode, Status } from '../../api/types'

/** Staged or unstaged changes to tracked files (untracked files never block a checkout git allows). */
export function hasTrackedChanges(s: Pick<Status, 'staged' | 'unstaged' | 'conflicts'>): boolean {
  return s.staged.length > 0 || s.conflicts.length > 0 || s.unstaged.some(f => f.state !== 'untracked')
}

/** Only Reset discards work, so only it asks for a confirmation. */
export function needsCheckoutConfirm(mode: LocalChangesMode): boolean {
  return mode === 'reset'
}

export function checkoutWhat(ref: string): string {
  return `Checkout ${ref}`
}

const MODES: readonly LocalChangesMode[] = ['keep', 'merge', 'stash']

/** Validates a persisted choice; Reset is never remembered, anything unknown falls back to keep. */
export function parseSavedMode(v: unknown): LocalChangesMode {
  return MODES.includes(v as LocalChangesMode) ? (v as LocalChangesMode) : 'keep'
}
