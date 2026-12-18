import type { LogOrder } from '../api/types'
import type { LanguageSetting } from '../i18n/language'
import type { ViewPrefs } from '../features/history/logFilter'
import { isConfirmKey } from './confirmations'
import { GRAPH_COLORS, fontFamilyError, isHexColor, stripFontQuotes, type GraphColorOverrides } from './themePalette'

export type MergeEditorSetting = 'builtin' | 'mergetool'
export type ThemeMode = 'dark' | 'light' | 'system'
export type { GraphColorOverrides }

/** User preferences (Settings dialog), persisted in the settings file (and, for REPO_KEYS, per repository). */
export interface Settings {
  /** Syntax highlighting in file views (File tree, file history, blame). */
  highlight: boolean
  /** Syntax highlighting in diffs. */
  highlightDiff: boolean
  /** Files with more lines than this are shown as plain text. */
  highlightMaxLines: number
  /** A file with a line longer than this (minified code) is shown as plain text. */
  highlightMaxLineLength: number
  /** Spaces per tab in code views. */
  tabSize: number
  /** Vertical ruler in diffs at this column (0 = off). */
  diffRulerColumn: number
  /** Maximum commit message line length (the hint and the guide use it). */
  commitLineLength: number
  /** Draw a vertical guide at the maximum line length in the message box. */
  commitShowGuide: boolean
  /** Warn when the second line of the message is not empty. */
  commitWarnSecondLine: boolean
  /** Wrap long body lines when committing. */
  commitAutoWrap: boolean
  /** Commit tab: list untracked files. */
  commitShowUntracked: boolean
  /** Commit tab: list ignored files. */
  commitShowIgnored: boolean
  /** Graph View menu. */
  graphShowRemotes: boolean
  graphShowTags: boolean
  graphShowStashes: boolean
  graphShowReflog: boolean
  graphShowNotes: boolean
  graphFirstParent: boolean
  graphSimplifyByDecoration: boolean
  graphOrder: LogOrder
  graphHighlightOwn: boolean
  graphGrayNonRelatives: boolean
  /** Blame: ignore whitespace changes (-w). */
  blameIgnoreWhitespace: boolean
  /** Blame: 0 off, 1 moved lines in the file (-M), 2 -C, 3 -C -C -C. */
  blameDetectMoves: 0 | 1 | 2 | 3
  /** File history: follow the file across renames. */
  fileHistoryFollow: boolean
  /** File history: follow only exact (100%) renames. */
  fileHistoryExactRenames: boolean
  /** Background fetch interval in minutes (0 = off). */
  backgroundFetchMinutes: number
  /** Prune deleted remote branches in background fetches. */
  backgroundFetchPrune: boolean
  /**
   * After a successful checkout or pull, run `git submodule update --recursive` (no `--init`) for
   * initialized submodules whose recorded commit changed during that operation. Submodules the user
   * moved themselves are left alone; nested submodules inside an updated one are updated too.
   */
  updateSubmodulesOnCheckout: boolean
  /** Colour theme; 'system' follows the OS preference. */
  theme: ThemeMode
  /** CSS font-family list for code views ('' = the built-in monospace stack). */
  codeFontFamily: string
  /** Code font size in pixels. */
  codeFontSize: number
  /** Show dates as "3 days ago". */
  relativeDates: boolean
  /** Graph lane / ref colour overrides per theme (#rrggbb). */
  graphColors: GraphColorOverrides
  /** Confirmation dialogs: false = skipped. A missing key asks. */
  confirmations: Partial<Record<string, boolean>>
  /** Hotkey overrides: command id to key combination. */
  hotkeys: Record<string, string>
  /** Run the setup check when the app starts. */
  checkSetupAtStartup: boolean
  /** UI language; 'system' follows the operating system. Global only (not a repository key). */
  language: LanguageSetting
  /** What "Merge" does for a text conflict: the built-in 3-way editor or the configured mergetool. Global only. */
  mergeEditor: MergeEditorSetting
}

export const DEFAULT_SETTINGS: Settings = {
  highlight: true,
  highlightDiff: true,
  highlightMaxLines: 100_000,
  highlightMaxLineLength: 5_000,
  tabSize: 4,
  diffRulerColumn: 0,
  commitLineLength: 72,
  commitShowGuide: true,
  commitWarnSecondLine: true,
  commitAutoWrap: false,
  commitShowUntracked: true,
  commitShowIgnored: false,
  graphShowRemotes: true,
  graphShowTags: true,
  graphShowStashes: true,
  graphShowReflog: false,
  graphShowNotes: false,
  graphFirstParent: false,
  graphSimplifyByDecoration: false,
  graphOrder: '',
  graphHighlightOwn: false,
  graphGrayNonRelatives: false,
  blameIgnoreWhitespace: false,
  blameDetectMoves: 0,
  fileHistoryFollow: true,
  fileHistoryExactRenames: false,
  backgroundFetchMinutes: 0,
  backgroundFetchPrune: true,
  updateSubmodulesOnCheckout: false,
  theme: 'dark',
  codeFontFamily: '',
  codeFontSize: 12,
  relativeDates: true,
  graphColors: {},
  confirmations: {},
  hotkeys: {},
  checkSetupAtStartup: true,
  language: 'system',
  mergeEditor: 'builtin',
}

export const BG_FETCH_MINUTES = [0, 5, 10, 15, 30, 60]

export function viewPrefs(s: Settings): ViewPrefs {
  return {
    showRemotes: s.graphShowRemotes, showTags: s.graphShowTags, showStashes: s.graphShowStashes,
    showReflog: s.graphShowReflog, showNotes: s.graphShowNotes,
    firstParent: s.graphFirstParent, simplifyByDecoration: s.graphSimplifyByDecoration, order: s.graphOrder,
  }
}

/** The keys a repository may override (its consen.json). Anything else in that file is ignored and never written. */
export const REPO_KEYS: readonly (keyof Settings)[] = [
  'commitLineLength', 'commitShowGuide', 'commitWarnSecondLine', 'commitAutoWrap', 'commitShowUntracked',
  'commitShowIgnored', 'tabSize', 'diffRulerColumn', 'backgroundFetchMinutes', 'backgroundFetchPrune',
  'updateSubmodulesOnCheckout',
]

type Norm<T> = (v: unknown) => T | undefined
const bool: Norm<boolean> = v => (typeof v === 'boolean' ? v : undefined)
const int = (min: number, max: number): Norm<number> => v =>
  typeof v === 'number' && Number.isFinite(v) ? Math.max(min, Math.min(max, Math.round(v))) : undefined
const oneOf = <T>(allowed: readonly T[]): Norm<T> => v => (allowed.includes(v as T) ? (v as T) : undefined)
const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const recordOf = <T>(item: (v: unknown) => T | undefined): Norm<Record<string, T>> => v => {
  if (!isRecord(v)) return undefined
  const out: Record<string, T> = {}
  for (const [k, x] of Object.entries(v)) { const n = item(x); if (n !== undefined) out[k] = n }
  return out
}
const hotkeyNorm = recordOf(v => (typeof v === 'string' ? v : undefined))
const colorMap = recordOf(v => (typeof v === 'string' && isHexColor(v) ? v : undefined))
const isGraphKey = (k: string) => k in GRAPH_COLORS.dark

const NORMALIZERS: { [K in keyof Settings]: Norm<Settings[K]> } = {
  highlight: bool, highlightDiff: bool,
  highlightMaxLines: int(1000, 1_000_000), highlightMaxLineLength: int(200, 100_000),
  tabSize: int(1, 16), diffRulerColumn: int(0, 300),
  commitLineLength: int(50, 200), commitShowGuide: bool, commitWarnSecondLine: bool, commitAutoWrap: bool,
  commitShowUntracked: bool, commitShowIgnored: bool,
  graphShowRemotes: bool, graphShowTags: bool, graphShowStashes: bool, graphShowReflog: bool, graphShowNotes: bool,
  graphFirstParent: bool, graphSimplifyByDecoration: bool,
  graphOrder: oneOf<LogOrder>(['', 'date', 'author-date', 'topo', 'default']),
  graphHighlightOwn: bool, graphGrayNonRelatives: bool,
  blameIgnoreWhitespace: bool, blameDetectMoves: oneOf<0 | 1 | 2 | 3>([0, 1, 2, 3]),
  fileHistoryFollow: bool, fileHistoryExactRenames: bool,
  backgroundFetchMinutes: oneOf(BG_FETCH_MINUTES), backgroundFetchPrune: bool, updateSubmodulesOnCheckout: bool,
  theme: oneOf<ThemeMode>(['dark', 'light', 'system']),
  codeFontFamily: v => {
    if (typeof v !== 'string') return undefined
    const f = stripFontQuotes(v)
    return fontFamilyError(f) === '' ? f : undefined
  },
  codeFontSize: int(9, 24),
  relativeDates: bool,
  graphColors: v => {
    if (!isRecord(v)) return undefined
    const out: GraphColorOverrides = {}
    for (const mode of ['dark', 'light'] as const) {
      const m = colorMap(v[mode])
      if (m) out[mode] = Object.fromEntries(Object.entries(m).filter(([k]) => isGraphKey(k)))
    }
    return out
  },
  confirmations: v => {
    const m = recordOf(bool)(v)
    if (!m) return undefined
    return Object.fromEntries(Object.entries(m).filter(([k]) => isConfirmKey(k)))
  },
  hotkeys: hotkeyNorm,
  checkSetupAtStartup: bool,
  language: oneOf<LanguageSetting>(['system', 'en', 'vi']),
  mergeEditor: oneOf<MergeEditorSetting>(['builtin', 'mergetool']),
}

const ALL_KEYS = Object.keys(DEFAULT_SETTINGS) as (keyof Settings)[]

function pickValid(raw: unknown, keys: readonly (keyof Settings)[]): Partial<Settings> {
  const out: Record<string, unknown> = {}
  if (!isRecord(raw)) return out as Partial<Settings>
  for (const k of keys) {
    if (!(k in raw)) continue
    const v = NORMALIZERS[k](raw[k])
    if (v !== undefined) out[k] = v
  }
  return out as Partial<Settings>
}

/** Every key validated against its spec; a missing or invalid one falls back to its default, unknown keys are dropped. */
export function normalizeSettings(raw: unknown): Settings {
  return { ...DEFAULT_SETTINGS, ...pickValid(raw, ALL_KEYS) }
}

/** The valid REPO_KEYS entries of a consen.json `values` object (everything else is ignored). */
export function normalizeRepoValues(raw: unknown): Partial<Settings> {
  return pickValid(raw, REPO_KEYS)
}

/** The global settings with every key the repository overrides replaced. */
export function effectiveSettings(global: Settings, repo: Partial<Settings>): Settings {
  const out: Settings = { ...global }
  const o = out as unknown as Record<string, unknown>
  for (const k of REPO_KEYS) if (repo[k] !== undefined) o[k] = repo[k]
  return out
}

/** Which layer a write of `key` goes to: the repository when it already overrides the key. */
export function writeTarget(key: keyof Settings, repo: Partial<Settings>): 'repo' | 'global' {
  return REPO_KEYS.includes(key) && repo[key] !== undefined ? 'repo' : 'global'
}

export function splitPatch(patch: Partial<Settings>, repo: Partial<Settings>): { global: Partial<Settings>; repo: Partial<Settings> } {
  const global: Record<string, unknown> = {}
  const repoPatch: Record<string, unknown> = {}
  for (const k of Object.keys(patch) as (keyof Settings)[]) {
    (writeTarget(k, repo) === 'repo' ? repoPatch : global)[k] = patch[k]
  }
  return { global: global as Partial<Settings>, repo: repoPatch as Partial<Settings> }
}

/** The old localStorage 'settings.v1' copy: its valid keys, or null when absent or not an object. */
export function legacySettings(raw: string | null): Partial<Settings> | null {
  if (raw === null) return null
  let v: unknown
  try { v = JSON.parse(raw) } catch { return null }
  return isRecord(v) ? pickValid(v, ALL_KEYS) : null
}

/** A repository write that remembers the repository it was scheduled for. */
export interface PendingRepoWrite { root: string; values: Partial<Settings> }

export function pendingRepoWrite(root: string, current: Partial<Settings>, patch: Partial<Settings>): PendingRepoWrite {
  return { root, values: normalizeRepoValues({ ...current, ...patch }) }
}
