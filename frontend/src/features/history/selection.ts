/** Anything with a commit hash: a graph row, or a bare commit wrapped as `{ commit }`. */
type HashRow = { commit: { hash: string } }

/** Hashes of the rows between anchor and target (both included), in grid order; [target] when anchor is not loaded. */
export function rangeHashes(rows: HashRow[], anchor: string, target: string): string[] {
  const a = rows.findIndex(r => r.commit.hash === anchor)
  const t = rows.findIndex(r => r.commit.hash === target)
  if (a < 0 || t < 0) return [target]
  return rows.slice(Math.min(a, t), Math.max(a, t) + 1).map(r => r.commit.hash)
}

/** The given hashes in grid order (newest first); unknown hashes dropped. */
export function newestFirst(rows: HashRow[], hashes: string[]): string[] {
  const set = new Set(hashes)
  return rows.map(r => r.commit.hash).filter(h => set.has(h))
}

/** The given hashes ordered oldest first (reverse grid order); unknown hashes dropped. */
export function oldestFirst(rows: HashRow[], hashes: string[]): string[] {
  return newestFirst(rows, hashes).reverse()
}
