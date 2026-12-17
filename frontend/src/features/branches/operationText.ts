import type { OperationInfo, RepoState } from '../../api/types'

const commitLabel = (op: OperationInfo) => (op.hash ? `${op.hash.slice(0, 8)} ${op.subject}` : '')

export function operationTitle(op: OperationInfo): string {
  const left = op.remaining > 1 ? ` (${op.remaining} commits left)` : ''
  switch (op.kind) {
    case 'rebasing':
      return `Rebasing ${op.headName || 'detached HEAD'}` + (op.total > 0 ? ` (${op.step}/${op.total})` : '')
    case 'cherry-picking': return `Cherry-pick in progress${left}`
    case 'reverting': return `Revert in progress${left}`
    case 'merging': return 'Merge in progress'
    default: return 'Operation in progress'
  }
}

export function operationDetail(op: OperationInfo, conflicts: number): string {
  const c = commitLabel(op)
  if (conflicts > 0) return `${conflicts} conflicted file(s)` + (c ? ` while applying ${c}` : '')
  if (op.stopped === 'edit') return `Stopped to edit ${c}. Change and stage files, then Continue.`
  if (op.stopped === 'exec') return `Command failed: ${op.arg}. Fix the problem, then Continue.`
  if (op.stopped === 'break') return 'Paused at a break. Continue when ready.'
  return 'No conflicts — ready to continue'
}

export const isFixupSubject = (subject: string) => subject.startsWith('fixup! ')

/** Info shown after aborting a rebase that leaves a "fixup! ..." commit at HEAD (aborted "amend an older commit"). */
export function abortNote(kind: RepoState, headSubject: string): string {
  if (kind !== 'rebasing' || !isFixupSubject(headSubject)) return ''
  return 'Rebase aborted. Your changes are kept in the fixup! commit at HEAD; undo it with Reset soft to HEAD~1.'
}
