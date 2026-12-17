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
    case 'applying': return 'Applying patches' + (op.total > 0 ? ` (${op.step}/${op.total})` : '')
    default: return 'Operation in progress'
  }
}

export function operationDetail(op: OperationInfo, conflicts: number): string {
  const c = commitLabel(op)
  if (op.kind === 'applying') {
    if (conflicts > 0) return `${conflicts} conflicted file(s) while applying ${op.subject}`
    if (op.stopped === 'patch') return `Patch "${op.subject}" did not apply. Fix the files and stage them, then Continue, or Skip this patch.`
    return `Conflicts resolved. Continue to commit "${op.subject}", or Skip this patch.`
  }
  if (conflicts > 0) return `${conflicts} conflicted file(s)` + (c ? ` while applying ${c}` : '')
  if (op.stopped === 'edit') return `Stopped to edit ${c}. Change and stage files, then Continue.`
  if (op.stopped === 'exec') return `Command failed: ${op.arg}. Fix the problem, then Continue.`
  if (op.stopped === 'break') return 'Paused at a break. Continue when ready.'
  return 'No conflicts — ready to continue'
}

export const isFixupSubject = (subject: string) => subject.startsWith('fixup! ')

/** Shown after (and, as a hint, before) aborting a rebase that leaves a "fixup! ..." commit at HEAD (aborted "amend an older commit"). */
export const FIXUP_KEPT_NOTE =
  'If you started this rebase to amend an older commit, your staged changes are kept in the "fixup! …" commit at the top of the branch. ' +
  'To get them back as staged changes, right-click the commit below it → Reset current branch to here… → soft.'

export function abortNote(kind: RepoState, headSubject: string): string {
  if (kind !== 'rebasing' || !isFixupSubject(headSubject)) return ''
  return FIXUP_KEPT_NOTE
}

/** Body of the Abort confirmation. */
export function abortText(kind: RepoState): string {
  return kind === 'applying'
    ? 'Aborting restores the branch as it was before applying the patches; changes made by the patches are discarded.'
    : 'Aborting discards the work done so far by this operation.'
}
