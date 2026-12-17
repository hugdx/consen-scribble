import { api, type DiffOptions, type FileChange, type FileDiff } from '../../api'

export type DiffSource =
  | { kind: 'commit'; hash: string; parents: string[]; parent: number } // parent as DiffOptions.parent
  | { kind: 'worktree'; staged: boolean }

export function loadFileDiff(src: DiffSource, file: FileChange, opts: DiffOptions): Promise<FileDiff> {
  return src.kind === 'commit'
    ? api.getCommitFileDiff(src.hash, file.path, opts)
    : api.getWorkingDiff(file.path, src.staged, { ...opts, parent: 0 })
}
