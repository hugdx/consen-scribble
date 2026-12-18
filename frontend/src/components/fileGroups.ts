// Groups a flat list of '/'-separated paths into a directory tree for display.
// Directories holding a single sub-directory and no files are merged into one
// row ("cmd/platform_api/app"), like Git Extensions.

export type TreeRow<T> =
  | { kind: 'dir'; depth: number; label: string; path: string; open: boolean }
  | { kind: 'file'; depth: number; label: string; item: T }

interface Dir<T> { name: string; path: string; dirs: Map<string, Dir<T>>; files: { name: string; item: T }[] }

const byName = (a: string, b: string) => {
  const x = a.toLowerCase(), y = b.toLowerCase()
  return x < y ? -1 : x > y ? 1 : a < b ? -1 : a > b ? 1 : 0
}

/** Visible rows; children of a directory whose path is in `collapsed` are omitted. */
export function treeRows<T>(items: T[], pathOf: (t: T) => string, collapsed: ReadonlySet<string>): TreeRow<T>[] {
  const root: Dir<T> = { name: '', path: '', dirs: new Map(), files: [] }
  for (const it of items) {
    const full = pathOf(it)
    const trail = full.endsWith('/') ? '/' : '' // collapsed ignored folder: a leaf, not a directory
    const parts = (trail ? full.slice(0, -1) : full).split('/')
    let d = root
    for (let i = 0; i < parts.length - 1; i++) {
      let next = d.dirs.get(parts[i])
      if (!next) {
        next = { name: parts[i], path: d.path ? `${d.path}/${parts[i]}` : parts[i], dirs: new Map(), files: [] }
        d.dirs.set(parts[i], next)
      }
      d = next
    }
    d.files.push({ name: parts[parts.length - 1] + trail, item: it })
  }
  const rows: TreeRow<T>[] = []
  const walk = (d: Dir<T>, depth: number) => {
    for (const key of [...d.dirs.keys()].sort(byName)) {
      let sub = d.dirs.get(key)!
      let label = sub.name
      while (sub.files.length === 0 && sub.dirs.size === 1) {
        sub = sub.dirs.values().next().value!
        label += '/' + sub.name
      }
      const open = !collapsed.has(sub.path)
      rows.push({ kind: 'dir', depth, label, path: sub.path, open })
      if (open) walk(sub, depth + 1)
    }
    for (const f of [...d.files].sort((a, b) => byName(a.name, b.name)))
      rows.push({ kind: 'file', depth, label: f.name, item: f.item })
  }
  walk(root, 0)
  return rows
}
