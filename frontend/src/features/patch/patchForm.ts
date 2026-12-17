import type { ApplyPatchOptions, RepoState } from '../../api/types'

export interface ApplyForm { files: string[]; am: boolean; signOff: boolean; threeWay: boolean; ignoreWhitespace: boolean }

export const DEFAULT_APPLY_FORM: ApplyForm = { files: [], am: true, signOff: false, threeWay: false, ignoreWhitespace: false }

/** Options for ApplyPatches; sign-off only exists for git am. */
export function applyOptions(f: ApplyForm): ApplyPatchOptions {
  return { am: f.am, signOff: f.am && f.signOff, threeWay: f.threeWay, ignoreWhitespace: f.ignoreWhitespace }
}

export function applyFormError(f: ApplyForm, state: RepoState): string | null {
  if (f.files.length === 0) return 'Add at least one patch file'
  if (f.am && state !== 'normal') return 'Finish or abort the operation in progress first'
  return null
}

/** Appends `added` to `current`, dropping duplicates and keeping the order. */
export function mergeFiles(current: string[], added: string[]): string[] {
  const seen = new Set(current)
  const out = [...current]
  for (const p of added) if (!seen.has(p)) { seen.add(p); out.push(p) }
  return out
}

const CRLF_HINT = '\nTip: patches saved with Windows line endings (CRLF) apply with git am, or with "Ignore whitespace" (added lines then keep CRLF endings).'

export function applyErrorHint(error: string, f: ApplyForm): string {
  return !f.am && !f.ignoreWhitespace && /patch does not apply|corrupt patch/.test(error) ? error + CRLF_HINT : error
}

/** Last path segment ('/' or '\'). */
export function fileName(path: string): string {
  return path.slice(Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1)
}

/** `format-patch --cover-letter` writes 0000-cover-letter.patch, which has no diff and would stop git am. */
export function dropCoverLetters(paths: string[]): { files: string[]; dropped: number } {
  const files = paths.filter(p => !/^0000-cover-letter\.patch$/i.test(fileName(p)))
  return { files, dropped: paths.length - files.length }
}
