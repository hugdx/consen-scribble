// Where a conflict the built-in editor cannot show goes (Ruling 12 table, R26). The reasons are the
// exact English texts of backend MergeDocument.
export type UnsupportedRoute = 'binary' | 'deleted' | 'external'

export function unsupportedRoute(reason: string): UnsupportedRoute {
  if (reason === 'The file is binary.') return 'binary'
  if (reason === 'The file was deleted on one side.') return 'deleted'
  return 'external'
}

/** Alt+Up / Alt+Down jump between conflicts, but never while typing (macOS uses Option+Arrow in text fields). */
export function altNavDirection(e: { key: string; altKey: boolean; inEditable: boolean }, editing: boolean, confirmOpen: boolean): 1 | -1 | null {
  if (!e.altKey || e.inEditable || editing || confirmOpen) return null
  return e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : null
}

/** Closing asks before discarding: saved-nowhere resolutions or a hunk edit still being typed. */
export function needsDiscardConfirm(hasResolutions: boolean, editing: boolean): boolean {
  return hasResolutions || editing
}

/** How many lines of a long chunk are drawn: `cap` per page, one more page for each "show more" click. */
export function shownLines(total: number, cap: number, pages: number): number {
  return Math.min(total, cap * Math.max(1, pages))
}
