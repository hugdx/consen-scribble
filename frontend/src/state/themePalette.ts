import type { ThemeMode } from './settingsModel'

export type ResolvedTheme = 'dark' | 'light'
export type GraphColorKey = 'lane0' | 'lane1' | 'lane2' | 'lane3' | 'lane4' | 'lane5' | 'lane6' | 'lane7'
  | 'branch' | 'remote' | 'tag' | 'other'
export type GraphColorOverrides = Partial<Record<ResolvedTheme, Partial<Record<GraphColorKey, string>>>>

/** The window background of each theme (the colour behind everything else). */
export const SURFACE: Record<ResolvedTheme, string> = { dark: '#292929', light: '#ffffff' }

/** Default graph lane and ref colours; each clears 3:1 against its theme's surface. */
export const GRAPH_COLORS: Record<ResolvedTheme, Record<GraphColorKey, string>> = {
  dark: {
    lane0: '#479ef5', lane1: '#e37d80', lane2: '#54b054', lane3: '#f2c661',
    lane4: '#c79ee9', lane5: '#58d3db', lane6: '#f4a266', lane7: '#ee8fc6',
    branch: '#7fe28a', remote: '#fd9797', tag: '#40baf7', other: '#cfb3b3',
  },
  light: {
    lane0: '#257de0', lane1: '#d13438', lane2: '#107c10', lane3: '#b07800',
    lane4: '#6a4ce2', lane5: '#00866c', lane6: '#c8551a', lane7: '#c2407a',
    branch: '#107c10', remote: '#c50f1f', tag: '#0f6cbd', other: '#7a5c5c',
  },
}

/** `system` follows the OS; a web view that reports no preference counts as light. */
export function resolveTheme(mode: ThemeMode, prefersDark: boolean): ResolvedTheme {
  if (mode === 'system') return prefersDark ? 'dark' : 'light'
  return mode
}

export function isHexColor(s: string): boolean {
  return /^#[0-9a-f]{6}$/i.test(s)
}

/** The defaults of a theme with the user's valid overrides for that theme applied. */
export function graphColors(theme: ResolvedTheme, o: GraphColorOverrides): Record<GraphColorKey, string> {
  const out = { ...GRAPH_COLORS[theme] }
  for (const [k, v] of Object.entries(o[theme] ?? {}) as [GraphColorKey, string][]) {
    if (k in out && isHexColor(v)) out[k] = v
  }
  return out
}

function channel(v: number): number {
  const c = v / 255
  return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4)
}

function luminance(hex: string): number {
  const n = parseInt(hex.slice(1, 7), 16)
  return 0.2126 * channel((n >> 16) & 255) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255)
}

/** WCAG contrast ratio of two #rrggbb colours (1 to 21). */
export function contrastRatio(a: string, b: string): number {
  const la = luminance(a), lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** Row height of a fixed-row code view: the base height at 12px text, growing with the font size. */
export function codeRowHeight(fontPx: number, basePx: number): number {
  return Math.max(basePx, Math.round(fontPx * basePx / 12))
}

const MONO_FALLBACK = '"Cascadia Code", "Cascadia Mono", Consolas, ui-monospace, "SF Mono", Menlo, "DejaVu Sans Mono", monospace'
export const CODE_FONT_MAX = 200

/** Why a code font list cannot be used ('' = fine). Characters that could end or escape a CSS value are refused. */
export function fontFamilyError(v: string): string {
  if (v.length > CODE_FONT_MAX) return `At most ${CODE_FONT_MAX} characters`
  if (/[;{}"'\\!]/.test(v)) return 'The characters ; { } " \' \\ ! are not allowed'
  return ''
}

/** The CSS font-family list for code: the user's fonts followed by the built-in stack (so one missing font never falls to a proportional face). */
export function monoStack(family: string): string {
  const names = family.split(',').map(n => n.trim()).filter(n => n !== '')
  if (names.length === 0) return MONO_FALLBACK
  // Names are quoted so that one starting with a digit (3270) or holding spaces is a valid CSS family name.
  return `${names.map(n => (GENERIC_FAMILIES.has(n.toLowerCase()) ? n : `"${n}"`)).join(', ')}, ${MONO_FALLBACK}`
}

const GENERIC_FAMILIES = new Set(['serif', 'sans-serif', 'monospace', 'cursive', 'fantasy', 'system-ui', 'ui-serif',
  'ui-sans-serif', 'ui-monospace', 'ui-rounded', 'emoji', 'math', 'fangsong'])

/** A value saved with quoted names (`"Fira Code", monospace`) without the quotes; users never type them. */
export function stripFontQuotes(family: string): string {
  return family.split(',').map(n => n.trim().replace(/^(["'])(.*)\1$/, '$2').trim()).filter(n => n !== '').join(', ')
}
