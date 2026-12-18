import type { Commit, GitFeatures, RebaseOptions } from '../../api/types'

export interface RebaseForm {
  target: string; interactive: boolean; autosquash: boolean; autostash: boolean
  range: boolean; from: string; onto: string
  ignoreDate: boolean; committerDateIsAuthorDate: boolean; updateRefs: boolean
}

export const DEFAULT_REBASE_FORM: RebaseForm = {
  target: '', interactive: false, autosquash: false, autostash: false,
  range: false, from: '', onto: '',
  ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
}

export function rebaseOptions(f: RebaseForm): RebaseOptions {
  return {
    upstream: (f.range ? f.from : f.target).trim(),
    onto: f.range ? f.onto.trim() : '',
    root: false,
    autosquash: f.autosquash, autostash: f.autostash,
    ignoreDate: f.ignoreDate, committerDateIsAuthorDate: f.committerDateIsAuthorDate,
    updateRefs: f.updateRefs,
  }
}

/** The backend rejects a leading "-" in a revision; say so before submit. ("a...b" is valid for --onto.) */
function revError(v: string): string | null {
  return v.startsWith('-') ? 'A revision cannot start with "-"' : null
}

export function rebaseFormError(f: RebaseForm, features: GitFeatures): string | null {
  const from = f.from.trim(), onto = f.onto.trim(), target = f.target.trim()
  if (f.range) {
    if (!from) return 'Enter the first commit of the range (exclusive)'
    if (!onto) return 'Enter the commit to rebase onto'
    const e = revError(from) ?? revError(onto)
    if (e) return e
  } else {
    if (!target) return 'Choose a branch or commit to rebase on'
    const e = revError(target)
    if (e) return e
  }
  if (f.updateRefs && !features.updateRefs) return 'Update refs needs git 2.38 or newer'
  return null
}

/** Options for an interactive rebase that starts at `commit` itself (its parent is the upstream; a root commit uses --root). */
export function rewriteBase(commit: Pick<Commit, 'hash' | 'parents'>): RebaseOptions {
  const root = commit.parents.length === 0
  return {
    upstream: root ? '' : commit.hash + '^', onto: '', root,
    autosquash: false, autostash: false,
    ignoreDate: false, committerDateIsAuthorDate: false, updateRefs: false,
  }
}
