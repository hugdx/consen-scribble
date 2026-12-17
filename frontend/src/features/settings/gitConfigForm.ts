import type { ConfigEntry } from '../../api/types'

export type ConfigScope = 'global' | 'local' | 'system'

export interface ConfigField { key: string; label: string; kind: 'text' | 'path' | 'autocrlf'; hint?: string }

const text = (key: string, label: string, hint?: string): ConfigField => ({ key, label, kind: 'text', hint })

/** The fields of Settings › Git config, in order. The path / command rows of a tool follow its name. */
export function configFields(values: Record<string, string>): ConfigField[] {
  const toolRows = (nameKey: 'merge.tool' | 'diff.tool', section: 'mergetool' | 'difftool', what: string): ConfigField[] => {
    const tool = (values[nameKey] ?? '').trim()
    if (!tool) return []
    return [
      { key: `${section}.${tool}.path`, label: `${what} path (${tool})`, kind: 'path', hint: 'Leave empty to find it on PATH.' },
      text(`${section}.${tool}.cmd`, `${what} command (${tool})`, 'Variables: $BASE, $LOCAL, $REMOTE, $MERGED.'),
    ]
  }
  return [
    text('user.name', 'User name'),
    text('user.email', 'Email'),
    text('core.editor', 'Editor', 'Used for commit messages and rebase todo lists.'),
    text('merge.tool', 'Merge tool'),
    ...toolRows('merge.tool', 'mergetool', 'Merge tool'),
    text('diff.tool', 'Diff tool'),
    ...toolRows('diff.tool', 'difftool', 'Diff tool'),
    { key: 'commit.template', label: 'Commit message template', kind: 'path' },
    { key: 'core.autocrlf', label: 'Line endings (core.autocrlf)', kind: 'autocrlf' },
    text('i18n.commitEncoding', 'Commit encoding'),
    text('i18n.logOutputEncoding', 'Log output encoding'),
    text('credential.helper', 'Credential helper'),
  ]
}

/**
 * git lowercases the section and the variable name when it lists a configuration (`i18n.commitEncoding` comes
 * back as `i18n.commitencoding`) and keeps the subsection (`mergetool.Meld.path`). Compare keys in that form.
 */
export function normalizeConfigKey(key: string): string {
  const first = key.indexOf('.')
  const last = key.lastIndexOf('.')
  if (first < 0) return key.toLowerCase()
  if (first === last) return key.toLowerCase()
  return key.slice(0, first).toLowerCase() + key.slice(first, last) + key.slice(last).toLowerCase()
}

/** The last value of every key (normalised, see normalizeConfigKey) (git uses the last one of a multi-valued key). */
export function lastValues(list: ConfigEntry[]): Record<string, string> {
  const out: Record<string, string> = {}
  for (const e of list) out[normalizeConfigKey(e.key)] = e.value
  return out
}

export function valueCounts(list: ConfigEntry[]): Record<string, number> {
  const out: Record<string, number> = {}
  for (const e of list) { const k = normalizeConfigKey(e.key); out[k] = (out[k] ?? 0) + 1 }
  return out
}

/** What a field would get from a wider scope (local > global > system); null when nothing sets it. */
export function inheritedValue(
  key: string, scope: ConfigScope, lists: Record<ConfigScope, ConfigEntry[]>,
): { value: string; scope: ConfigScope } | null {
  const wider: ConfigScope[] = scope === 'local' ? ['global', 'system'] : scope === 'global' ? ['system'] : []
  for (const s of wider) {
    const v = lastValues(lists[s])
    const k = normalizeConfigKey(key)
    if (k in v) return { value: v[k], scope: s }
  }
  return null
}

export type ConfigOp = { op: 'set'; key: string; value: string } | { op: 'unset'; key: string }

/** The writes that turn `original` into `edited`: an emptied field is unset, a changed one is set. Sorted by key. */
export function configChanges(original: Record<string, string>, edited: Record<string, string>): ConfigOp[] {
  const ops: ConfigOp[] = []
  for (const key of [...new Set([...Object.keys(original), ...Object.keys(edited)])].sort()) {
    const was = original[key] ?? ''
    const now = edited[key] ?? ''
    if (was === now) continue
    ops.push(now === '' ? { op: 'unset', key } : { op: 'set', key, value: now })
  }
  return ops
}
