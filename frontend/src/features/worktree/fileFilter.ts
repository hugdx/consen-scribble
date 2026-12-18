import type { FileChange } from '../../api/types'

/** An ignored directory entry such as `node_modules/` (listed collapsed, view-only for destructive actions). */
export const isIgnoredFolder = (f: FileChange): boolean => f.state === 'ignored' && f.path.endsWith('/')

/** Discard, reset to HEAD/Index and delete cannot act on ignored folder entries. */
export const canDestroy = (files: FileChange[]): boolean => !files.some(isIgnoredFolder)

/** Stash selected files would need --all for ignored files, which is not offered. */
export const canStashFiles = (files: FileChange[]): boolean => !files.some(f => f.state === 'ignored')

/**
 * Filters the commit-tab file lists. `query` is a case-insensitive substring
 * of the path; `showUntracked=false` hides untracked files (ignored files are
 * controlled by whether they were loaded at all).
 */
export function filterChanges(
  list: FileChange[],
  opts: { query: string; showUntracked: boolean },
): FileChange[] {
  const q = opts.query.trim().toLowerCase()
  return list.filter(f =>
    (opts.showUntracked || f.state !== 'untracked') &&
    (q === '' || f.path.toLowerCase().includes(q)))
}
