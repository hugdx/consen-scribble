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

/** Identity of a row: a local and a remote branch can share a name. */
export const obsoleteKey = (b: Pick<ObsoleteBranch, 'name' | 'remote'>): string => `${b.remote}:${b.name}`

/** Splits chosen row keys (obsoleteKey) into local and remote names by the list's remote flag; unknown keys are dropped. */
export function splitObsolete(keys: string[], list: ObsoleteBranch[]): { local: string[]; remote: string[] } {
  const byKey = new Map(list.map(b => [obsoleteKey(b), b]))
  const out = { local: [] as string[], remote: [] as string[] }
  for (const k of keys) {
    const b = byKey.get(k)
    if (b) (b.remote ? out.remote : out.local).push(b.name)
  }
  return out
}

/** One line per branch for the delete confirmation: "local: x" / "remote: origin/x", locals first. */
export const obsoleteConfirmLines = (split: { local: string[]; remote: string[] }): string[] =>
  [...split.local.map(n => `local: ${n}`), ...split.remote.map(n => `remote: ${n}`)]

/** Path column of the large-files table. A tag can point at a blob directly, so "no path" is not "unreachable". */
export const largeFilePathLabel = (path: string): string => path || 'no path (pointed to by a tag, or unreachable)'
