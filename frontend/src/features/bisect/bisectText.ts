import type { BisectInfo, BisectStartOptions, BisectVerdict, RepoState } from '../../api/types'

const DEFAULT_TERMS = { termBad: 'bad', termGood: 'good' }

export function bisectTitle(b: BisectInfo): string {
  if (b.firstBad) return `Bisect: first ${b.termBad} commit is ${b.firstBad.slice(0, 10)}`
  if (b.candidates.length > 0) return `Bisect: only skipped commits left (${b.candidates.length} candidates)`
  const noGood = b.good.length === 0
  if (!b.bad && noGood) return `Bisecting: mark a ${b.termBad} and a ${b.termGood} commit`
  if (!b.bad) return `Bisecting: mark a ${b.termBad} commit`
  if (noGood) return `Bisecting: mark a ${b.termGood} commit`
  if (b.remaining < 0) return 'Bisecting: mark the current commit'
  return `Bisecting: about ${b.remaining} revision(s) left to test (roughly ${b.steps} step(s))`
}

export function verdictLabel(b: Pick<BisectInfo, 'termBad' | 'termGood'>, v: BisectVerdict): string {
  if (v === 'good') return `Mark as ${b.termGood}`
  if (v === 'bad') return `Mark as ${b.termBad}`
  return 'Skip'
}

export type BisectMenuId = 'start' | 'good' | 'bad' | 'skip' | 'run' | 'reset'

/** Entries of the bisect submenu (graph) in the order shown. */
export function bisectMenuModel(bisecting: boolean, b: BisectInfo | null, state: RepoState): { id: BisectMenuId; label: string; disabled: boolean }[] {
  if (!bisecting) return [{ id: 'start', label: 'Start bisect…', disabled: state !== 'normal' }]
  const terms = b ?? DEFAULT_TERMS
  return [
    { id: 'good', label: verdictLabel(terms, 'good'), disabled: false },
    { id: 'bad', label: verdictLabel(terms, 'bad'), disabled: false },
    { id: 'skip', label: verdictLabel(terms, 'skip'), disabled: false },
    { id: 'run', label: 'Run script…', disabled: !b?.bad || !b?.good.length || !!b?.firstBad },
    { id: 'reset', label: 'Stop bisect (reset)…', disabled: false },
  ]
}

export interface BisectStartForm {
  bad: string; good: string; firstParent: boolean; customTerms: boolean; termBad: string; termGood: string
}

export function splitArgs(text: string): string[] {
  return text.split(/\s+/).filter(Boolean)
}

export function bisectStartOptions(f: BisectStartForm): BisectStartOptions {
  return {
    bad: f.bad.trim(), good: splitArgs(f.good), firstParent: f.firstParent,
    termBad: f.customTerms ? f.termBad.trim() : '', termGood: f.customTerms ? f.termGood.trim() : '',
  }
}

export function bisectStartError(f: BisectStartForm): string | null {
  if (!f.bad.trim() && splitArgs(f.good).length > 0) return 'Enter the bad commit first'
  if (f.customTerms) {
    const b = f.termBad.trim(), g = f.termGood.trim()
    if (!b || !g || b === g) return 'Enter two different terms'
  }
  return null
}

/** Whether the script runs from inside `root`: a relative path is joined with the repository by the backend, so it counts as inside. Otherwise whole segments are compared (case-insensitive for Windows roots). */
export function isInsideRepo(path: string, root: string): boolean {
  if (!/^([\\/]|[A-Za-z]:[\\/])/.test(path.trim())) return path.trim() !== ''
  const norm = (p: string) => p.trim().replace(/\\/g, '/').replace(/\/+$/, '')
  let p = norm(path), r = norm(root)
  if (!r) return false
  if (/^[A-Za-z]:/.test(r)) { p = p.toLowerCase(); r = r.toLowerCase() }
  return p.startsWith(r + '/')
}

/** First non-empty line (git's one-line summary of a mark). */
export function firstLine(text: string): string {
  return text.split('\n').find(l => l.trim() !== '')?.trim() ?? ''
}
