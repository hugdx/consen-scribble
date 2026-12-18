import type { DiffOptions } from '../api/types'

/** Diff display preferences. The first four feed git; the rest only change how a diff is rendered. */
export interface DiffPrefs {
  ignoreWhitespace: DiffOptions['ignoreWhitespace']
  /** Context lines; 0 = git default (3). */
  context: number
  fullFile: boolean
  treatAsText: boolean
  submoduleLog: boolean
  algorithm: DiffOptions['algorithm']
  wordDiff: boolean
  sideBySide: boolean
  showNonPrinting: boolean
}

export const DEFAULT_DIFF_PREFS: DiffPrefs = {
  ignoreWhitespace: '', context: 0, fullFile: false, treatAsText: false, submoduleLog: false,
  algorithm: '', wordDiff: false, sideBySide: false, showNonPrinting: false,
}

/** Next context size after +/- (the default 0 counts as 3), clamped to 1..9999. */
export function stepContext(cur: number, delta: 1 | -1): number {
  return Math.min(9999, Math.max(1, (cur === 0 ? 3 : cur) + delta))
}

export function toDiffOptions(p: DiffPrefs, parent: number): DiffOptions {
  return {
    ignoreWhitespace: p.ignoreWhitespace, context: p.context, fullFile: p.fullFile,
    treatAsText: p.treatAsText, algorithm: p.algorithm, submoduleLog: p.submoduleLog, parent,
  }
}
