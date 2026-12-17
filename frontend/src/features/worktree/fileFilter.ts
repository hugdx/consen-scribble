import type { FileChange } from '../../api/types'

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
