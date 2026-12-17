import type { GitFeatures, RebaseOptions } from '../../api/types'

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

/** The backend rejects a leading "-" and ".." ranges in a single revision field; say so before submit. */
function revError(v: string): string | null {
  if (v.startsWith('-')) return 'A revision cannot start with "-"'
  if (v.includes('..')) return 'Enter a single revision, not a range (a..b)'
  return null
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
