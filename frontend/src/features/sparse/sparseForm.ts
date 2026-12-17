export const CONE_WARNING = 'Cone mode takes folder paths; wildcards and ! are not supported'

/**
 * One path or pattern per line: trimmed, blank and '#' lines dropped, duplicates removed (first wins).
 * Cone mode takes folder paths, so '\' becomes '/'; in pattern mode '\' is an escape and stays.
 */
export function parseSparseLines(text: string, cone: boolean): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of text.split('\n')) {
    let l = raw.trim()
    if (l === '' || l.startsWith('#')) continue
    if (cone) l = l.replace(/\\/g, '/')
    if (!seen.has(l)) { seen.add(l); out.push(l) }
  }
  return out
}

/** '' or why a cone-mode line is not a plain folder path. */
export function conePatternWarning(p: string): string {
  return /[*?[\]]/.test(p) || p.startsWith('!') ? CONE_WARNING : ''
}
