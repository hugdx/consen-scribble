import type { FileChange } from '../../api/types'

/**
 * What "Stage all" does. `fast` (git add -A) is only right when every
 * non-ignored unstaged file is visible; otherwise stage just the visible
 * non-ignored paths. Ignored entries are never force-added by Stage all.
 */
export function stageAllPlan(
  visible: FileChange[], allNonIgnored: FileChange[],
): { fast: boolean; paths: string[] } {
  const paths = visible.filter(f => f.state !== 'ignored').map(f => f.path)
  return { fast: paths.length === allNonIgnored.length, paths }
}

/** Commit needs staged files (or amend) and a message that is not just the untouched template. */
export function canCommitState(o: {
  busy: boolean; message: string; template: string; stagedCount: number; amend: boolean
}): boolean {
  if (o.busy) return false
  const msg = o.message.trim()
  if (msg === '') return false
  if (o.template.trim() !== '' && msg === o.template.trim()) return false
  return o.stagedCount > 0 || o.amend
}

/** After Undo last commit, refill the message box only when empty or still the untouched template. */
export function shouldRefillAfterUndo(message: string, template: string): boolean {
  return message.trim() === '' || message === template
}
