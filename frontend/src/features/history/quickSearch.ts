import type { GraphRow } from '../../api/types'

/** Index of the next row (dir 1 = down, -1 = up) matching query, starting at `from` (included when `inclusive`), wrapping; -1 when none.
 *  Matches case-insensitively in subject, authorName and ref names; a hash matches by prefix. */
export function findRow(rows: GraphRow[], query: string, from: number, dir: 1 | -1, inclusive: boolean): number {
  const q = query.toLowerCase()
  const n = rows.length
  if (!q || n === 0) return -1
  const matches = (r: GraphRow) => {
    const c = r.commit
    return c.subject.toLowerCase().includes(q) || c.authorName.toLowerCase().includes(q) ||
      c.hash.toLowerCase().startsWith(q) || (c.refs ?? []).some(x => x.name.toLowerCase().includes(q))
  }
  const start = Math.min(Math.max(from, 0), n - 1)
  for (let k = inclusive ? 0 : 1; k <= n; k++) {
    const i = (((start + dir * k) % n) + n) % n
    if (matches(rows[i])) return i
  }
  return -1
}

/** Hashes of the commit, its ancestors and descendants among the loaded rows. */
export function relativesOf(rows: GraphRow[], hash: string): Set<string> {
  const byHash = new Map(rows.map(r => [r.commit.hash, r]))
  const out = new Set<string>()
  if (!byHash.has(hash)) return out
  // Ancestors: follow parents.
  const up = [hash]
  while (up.length) {
    const h = up.pop()!
    if (out.has(h)) continue
    out.add(h)
    for (const p of byHash.get(h)?.commit.parents ?? []) if (byHash.has(p)) up.push(p)
  }
  // Descendants: breadth-first over a parent -> children map (independent of row order).
  const children = new Map<string, string[]>()
  for (const r of rows) for (const p of r.commit.parents) {
    const l = children.get(p)
    if (l) l.push(r.commit.hash); else children.set(p, [r.commit.hash])
  }
  const down = [hash]
  const seen = new Set([hash])
  while (down.length) {
    for (const c of children.get(down.pop()!) ?? []) if (!seen.has(c)) { seen.add(c); out.add(c); down.push(c) }
  }
  return out
}
