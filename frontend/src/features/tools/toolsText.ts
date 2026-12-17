import type { ObsoleteBranch } from '../../api/types'

export const DEFAULT_PROTECTED = '^(main|master|develop|dev|trunk)$'

const MB = 1024 * 1024

/** "1.5" megabytes → bytes; null for anything that is not a positive size. */
export function parseMegabytes(s: string): number | null {
  const t = s.trim()
  if (t === '') return null
  const n = Number(t)
  if (!Number.isFinite(n)) return null
  const bytes = Math.round(n * MB)
  return bytes >= 1 && bytes <= Number.MAX_SAFE_INTEGER ? bytes : null
}

/** "2 local and 1 remote branch(es)" */
export function obsoleteSummary(list: ObsoleteBranch[]): string {
  const remote = list.filter(b => b.remote).length
  return `${list.length - remote} local and ${remote} remote branch(es)`
}

/** Splits chosen names by the list's remote flag (a '/' in a name says nothing); unknown names are dropped. */
export function splitObsolete(names: string[], list: ObsoleteBranch[]): { local: string[]; remote: string[] } {
  const remote = new Map(list.map(b => [b.name, b.remote]))
  const out = { local: [] as string[], remote: [] as string[] }
  for (const n of names) {
    const r = remote.get(n)
    if (r === undefined) continue
    ;(r ? out.remote : out.local).push(n)
  }
  return out
}

/** Path column of the large-files table. A tag can point at a blob directly, so "no path" is not "unreachable". */
export const largeFilePathLabel = (path: string): string => path || 'no path (pointed to by a tag, or unreachable)'
