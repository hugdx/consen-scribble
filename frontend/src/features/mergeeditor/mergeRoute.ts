// Where a conflict the built-in editor cannot show goes (Ruling 12 table, R26). The reasons are the
// exact English texts of backend MergeDocument.
export type UnsupportedRoute = 'binary' | 'deleted' | 'external'

export function unsupportedRoute(reason: string): UnsupportedRoute {
  if (reason === 'The file is binary.') return 'binary'
  if (reason === 'The file was deleted on one side.') return 'deleted'
  return 'external'
}
