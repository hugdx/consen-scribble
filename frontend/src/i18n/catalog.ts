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

function leaves(obj: unknown): Map<string, unknown> {
  const out = new Map<string, unknown>()
  for (const k of flattenKeys(obj)) out.set(k, k.split('.').reduce<unknown>((o, p) => (o as Record<string, unknown> | undefined)?.[p], obj))
  return out
}

/**
 * Problems found when comparing the source catalogue with a translation (empty = they agree):
 * the keys must match after mapping plural forms to their base, every en plural base needs `_other` in vi,
 * every leaf must be a non-empty string, and placeholders must match for each key present in both
 * (`{{count}}` is ignored for `_one`, which may omit it).
 */
export function catalogProblems(en: unknown, vi: unknown): string[] {
  const e = leaves(en)
  const v = leaves(vi)
  const problems: string[] = []
  for (const [lang, m] of [['en', e], ['vi', v]] as const) {
    for (const [k, x] of m) if (typeof x !== 'string' || x.trim() === '') problems.push(`${lang}: ${k} is not a non-empty string`)
  }
  const eBases = new Set([...e.keys()].map(pluralBase))
  const vBases = new Set([...v.keys()].map(pluralBase))
  for (const b of eBases) if (!vBases.has(b)) problems.push(`vi is missing ${b}`)
  for (const b of vBases) if (!eBases.has(b)) problems.push(`vi has an extra key ${b}`)
  for (const k of e.keys()) {
    if (k !== pluralBase(k) && !v.has(pluralBase(k) + '_other')) problems.push(`vi is missing ${pluralBase(k)}_other`)
  }
  for (const [k, x] of e) {
    const y = v.get(k)
    if (typeof x !== 'string' || typeof y !== 'string') continue
    let a = placeholders(x)
    let b = placeholders(y)
    if (k.endsWith('_one')) { a = a.filter(n => n !== 'count'); b = b.filter(n => n !== 'count') }
    if (a.join('|') !== b.join('|')) problems.push(`${k}: placeholders en [${a}] vi [${b}]`)
  }
  return [...new Set(problems)]
}
