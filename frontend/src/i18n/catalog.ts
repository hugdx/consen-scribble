/** Leaf paths ('a.b.c') of a nested catalogue object. */
export function flattenKeys(obj: unknown, prefix = ''): string[] {
  if (typeof obj !== 'object' || obj === null) return []
  const out: string[] = []
  for (const [k, v] of Object.entries(obj)) {
    const path = prefix === '' ? k : `${prefix}.${k}`
    if (typeof v === 'object' && v !== null) out.push(...flattenKeys(v, path))
    else out.push(path)
  }
  return out
}

/** 'x_one' and 'x_other' (i18next plural forms) both map to 'x'. */
export function pluralBase(key: string): string {
  return key.replace(/_(one|other)$/, '')
}

/** The sorted unique `{{name}}` interpolation names and `<0>` component tags of a catalogue string. */
export function placeholders(s: string): string[] {
  const out = new Set<string>()
  for (const m of s.matchAll(/\{\{\s*([^\s,}]+)[^}]*\}\}/g)) out.add(m[1])
  for (const m of s.matchAll(/<(\d+)\s*\/?>/g)) out.add(`<${m[1]}>`)
  return [...out].sort()
}
