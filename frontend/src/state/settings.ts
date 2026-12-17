import { useSyncExternalStore } from 'react'
import type { LogOrder } from '../api/types'
import type { ViewPrefs } from '../features/history/logFilter'

/** User preferences (Settings dialog), persisted in localStorage. */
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
}

export const BG_FETCH_MINUTES = [0, 5, 10, 15, 30, 60]

export function viewPrefs(s: Settings): ViewPrefs {
  return {
    showRemotes: s.graphShowRemotes, showTags: s.graphShowTags, showStashes: s.graphShowStashes,
    showReflog: s.graphShowReflog, showNotes: s.graphShowNotes,
    firstParent: s.graphFirstParent, simplifyByDecoration: s.graphSimplifyByDecoration, order: s.graphOrder,
  }
}

const KEY = 'settings.v1'
const listeners = new Set<() => void>()

function load(): Settings {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) ?? '{}')
    const s: Settings = { ...DEFAULT_SETTINGS, ...(v && typeof v === 'object' ? v : {}) }
    if (!BG_FETCH_MINUTES.includes(s.backgroundFetchMinutes)) s.backgroundFetchMinutes = DEFAULT_SETTINGS.backgroundFetchMinutes
    if (typeof s.backgroundFetchPrune !== 'boolean') s.backgroundFetchPrune = DEFAULT_SETTINGS.backgroundFetchPrune
    if (typeof s.updateSubmodulesOnCheckout !== 'boolean') s.updateSubmodulesOnCheckout = DEFAULT_SETTINGS.updateSubmodulesOnCheckout
    return s
  } catch { return { ...DEFAULT_SETTINGS } }
}

let current = load()
applyCss(current)

function applyCss(s: Settings) {
  document.documentElement.style.setProperty('--code-tab-size', String(s.tabSize))
}

export function getSettings(): Settings { return current }

export function setSettings(patch: Partial<Settings>) {
  current = { ...current, ...patch }
  try { localStorage.setItem(KEY, JSON.stringify(current)) } catch { /* storage unavailable: keep in memory */ }
  applyCss(current)
  listeners.forEach(l => l())
}

export function useSettings(): Settings {
  return useSyncExternalStore(l => { listeners.add(l); return () => { listeners.delete(l) } }, () => current)
}
