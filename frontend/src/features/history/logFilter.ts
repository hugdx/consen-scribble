import type { LogOptions, LogOrder } from '../../api/types'

export type QuickField = 'message' | 'author' | 'committer' | 'pickaxe'
export interface QuickFilter { text: string; field: QuickField; regex: boolean }
export interface AdvancedFilter {
  since: string; until: string; author: string; committer: string; message: string; regex: boolean
  pickaxe: string; pickaxeRegex: boolean; branchFilter: string; revision: string
  merges: 'all' | 'no' | 'only'; maxCount: number
}
export interface ViewPrefs {
  showRemotes: boolean; showTags: boolean; showStashes: boolean; showReflog: boolean; showNotes: boolean
  firstParent: boolean; simplifyByDecoration: boolean; order: LogOrder
}

export const EMPTY_QUICK: QuickFilter = { text: '', field: 'message', regex: false }
export const EMPTY_ADVANCED: AdvancedFilter = {
  since: '', until: '', author: '', committer: '', message: '', regex: false,
  pickaxe: '', pickaxeRegex: false, branchFilter: '', revision: '', merges: 'all', maxCount: 0,
}

export function isAdvancedActive(a: AdvancedFilter): boolean {
  return (Object.keys(EMPTY_ADVANCED) as (keyof AdvancedFilter)[]).some(k => a[k] !== EMPTY_ADVANCED[k])
}

/** Shell-like split: whitespace separates, '…' and "…" group (quotes removed). */
export function splitArgs(s: string): string[] {
  const out: string[] = []
  let cur = ''
  let has = false
  let quote = ''
  for (const ch of s) {
    if (quote) {
      if (ch === quote) quote = ''
      else cur += ch
    } else if (ch === '"' || ch === "'") {
      quote = ch; has = true
    } else if (/\s/.test(ch)) {
      if (has) { out.push(cur); cur = ''; has = false }
    } else {
      cur += ch; has = true
    }
  }
  if (quote) throw new Error('Unterminated quote')
  if (has) out.push(cur)
  return out
}

export function buildLogOptions(i: {
  skip: number; limit: number; allRefs: boolean; path: string
  quick: QuickFilter; adv: AdvancedFilter; view: ViewPrefs
}): LogOptions {
  const { adv, view, quick } = i
  const o: LogOptions = {
    skip: i.skip, limit: i.limit, allRefs: i.allRefs, path: i.path,
    revision: adv.revision, search: '',
    author: adv.author, committer: adv.committer, message: adv.message, regex: adv.regex,
    since: adv.since, until: adv.until,
    firstParent: view.firstParent, simplifyByDecoration: view.simplifyByDecoration,
    noMerges: adv.merges === 'no', mergesOnly: adv.merges === 'only',
    pickaxe: adv.pickaxe, pickaxeRegex: adv.pickaxeRegex,
    order: view.order, maxCount: adv.maxCount, branchFilter: adv.branchFilter,
    rawArgs: [],
    hideRemotes: !view.showRemotes, hideTags: !view.showTags, hideStashes: !view.showStashes,
    reflog: view.showReflog, showNotes: view.showNotes, follow: false, followExact: false,
  }
  const text = quick.text.trim()
  if (!text) return o
  if (text.startsWith('--')) {
    o.rawArgs = splitArgs(text)
    return o
  }
  if (quick.field === 'pickaxe') {
    o.pickaxe = text
    o.pickaxeRegex = quick.regex
    return o
  }
  if ((adv.author || adv.committer || adv.message) && adv.regex !== quick.regex) {
    // git's --fixed-strings / --extended-regexp is global, not per filter.
    throw new Error('Quick filter and advanced filter must use the same regular-expression setting')
  }
  o.regex = quick.regex
  const legacy = quick.field === 'message' ? /^author:\s*(.*)$/s.exec(text) : null
  if (legacy) o.author = legacy[1].trim()
  else if (quick.field === 'author') o.author = text
  else if (quick.field === 'committer') o.committer = text
  else o.message = text
  return o
}
