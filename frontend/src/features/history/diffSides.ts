// Pure helpers (no runtime api import) so they can be unit-tested.
import type { DifftoolOptions, FileChange } from '../../api/types'

export type DiffSource =
  | { kind: 'commit'; hash: string; parents: string[]; parent: number } // parent as DiffOptions.parent
  | { kind: 'worktree'; staged: boolean }
  | { kind: 'compare'; base: string; target: string } // target '' = working tree (tracked files)

export interface BlobRef { rev: string; path: string }

// commitBase is the parent a commit source compares against (undefined for a root commit).
function commitBase(src: Extract<DiffSource, { kind: 'commit' }>): string | undefined {
  return src.parents[src.parent >= 2 ? src.parent - 1 : 0]
}

/** The two file versions a diff row compares; null = the file does not exist on that side. */
export function blobSides(src: DiffSource, file: FileChange): { old: BlobRef | null; new: BlobRef | null } {
  const oldPath = file.oldPath || file.path
  let oldRev: string | undefined
  let newRev: string
  if (src.kind === 'commit') {
    oldRev = commitBase(src)
    newRev = src.hash
  } else if (src.kind === 'compare') {
    oldRev = src.base
    newRev = src.target
  } else if (src.staged) {
    oldRev = 'HEAD'
    newRev = ':'
  } else {
    oldRev = ':'
    newRev = ''
  }
  const noOld = oldRev === undefined || file.state === 'added' || file.state === 'untracked'
  return {
    old: noOld ? null : { rev: oldRev as string, path: oldPath },
    new: file.state === 'deleted' ? null : { rev: newRev, path: file.path },
  }
}

/** Options for the external difftool; null when it is not available (root commit). file null = whole diff. */
export function difftoolOptions(src: DiffSource, file: FileChange | null, tool: string): DifftoolOptions | null {
  const o: DifftoolOptions = { base: '', target: '', cached: false, path: file?.path ?? '', oldPath: file?.oldPath ?? '', tool }
  if (src.kind === 'commit') {
    const base = commitBase(src)
    if (base === undefined) return null
    return { ...o, base, target: src.hash }
  }
  if (src.kind === 'compare') return { ...o, base: src.base, target: src.target }
  return { ...o, cached: src.staged }
}

const IMAGE_EXT = /\.(png|jpe?g|gif|bmp|webp|ico|avif)$/i

export function isImagePath(path: string): boolean {
  return IMAGE_EXT.test(path)
}
