import { api, type DiffOptions, type FileChange, type FileDiff } from '../../api'

export type DiffSource =
  | { kind: 'commit'; hash: string; parents: string[]; parent: number } // parent as DiffOptions.parent
  | { kind: 'worktree'; staged: boolean }
  | { kind: 'compare'; base: string; target: string } // target '' = working tree (tracked files)

export function loadFileDiff(src: DiffSource, file: FileChange, opts: DiffOptions): Promise<FileDiff> {
  if (src.kind === 'commit') return api.getCommitFileDiff(src.hash, file.path, opts)
  if (src.kind === 'compare') return api.compareFileDiff(src.base, src.target, file.path, file.oldPath ?? '', { ...opts, parent: 0 })
  return api.getWorkingDiff(file.path, src.staged, { ...opts, parent: 0 })
}
