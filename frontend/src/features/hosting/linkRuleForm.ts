import type { LinkRule, TextSegment } from '../../api/types'

/** Ready-made rules the page offers (Ruling 11). */
export const LINK_PRESETS: { label: string; rule: LinkRule }[] = [
  { label: 'GitHub / Gitea issue', rule: { name: 'GitHub / Gitea issue', pattern: '#(\\d+)', url: '{RepoWebUrl}/issues/{1}', enabled: true } },
  { label: 'GitLab issue', rule: { name: 'GitLab issue', pattern: '#(\\d+)', url: '{RepoWebUrl}/-/issues/{1}', enabled: true } },
  { label: 'Jira key', rule: { name: 'Jira key', pattern: '\\b([A-Z][A-Z0-9]+-\\d+)\\b', url: 'https://jira.example.com/browse/{1}', enabled: true } },
]

/** Swaps rule i with its neighbour; an out-of-range move returns a copy unchanged. */
export function moveRule(list: LinkRule[], i: number, d: -1 | 1): LinkRule[] {
  const out = [...list]
  const j = i + d
  if (i < 0 || i >= out.length || j < 0 || j >= out.length) return out
  ;[out[i], out[j]] = [out[j], out[i]]
  return out
}

/** Replaces rule i, or appends when i is null (or past the end). Never mutates `list`. */
export function upsertRule(list: LinkRule[], i: number | null, r: LinkRule): LinkRule[] {
  if (i === null || i < 0 || i >= list.length) return [...list, r]
  return list.map((x, j) => (j === i ? r : x))
}

/** The rules without rule i. */
export function removeRule(list: LinkRule[], i: number): LinkRule[] {
  return list.filter((_, j) => j !== i)
}

/** Key of the test box preview: changes exactly when the rules or the sample change. */
export function previewKey(rules: LinkRule[], sample: string): string {
  return JSON.stringify([rules, sample])
}

/** True for the keys that open a focused link (Enter and Space). */
export function isActivateKey(key: string): boolean {
  return key === 'Enter' || key === ' '
}

/** True when some segment is a link. */
export function hasLinks(segs: TextSegment[]): boolean {
  return segs.some(s => s.url !== '')
}

/** `name`, or `name (2)`, `name (3)`… when a rule of that name (ignoring case) exists: Go requires unique names. */
export function uniqueRuleName(list: LinkRule[], name: string): string {
  const taken = new Set(list.map(x => x.name.toLowerCase()))
  if (!taken.has(name.toLowerCase())) return name
  for (let n = 2; ; n++) {
    const cand = `${name} (${n})`
    if (!taken.has(cand.toLowerCase())) return cand
  }
}

/**
 * The draft to show when the saved rules (or the scope) changed: the new saved rules, or null to keep the
 * draft because it holds unsaved edits (it differs from the previously saved copy) and only the saved copy moved.
 */
export function adoptSaved(draft: LinkRule[], prevSavedJson: string | null, newSavedJson: string | null, scopeChanged: boolean): LinkRule[] | null {
  if (newSavedJson === null) return []
  if (!scopeChanged && prevSavedJson !== null && JSON.stringify(draft) !== prevSavedJson) return null
  return JSON.parse(newSavedJson) as LinkRule[]
}
