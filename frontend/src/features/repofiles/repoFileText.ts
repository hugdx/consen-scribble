import type { RepoFileKind } from '../../api/types'

const TITLES: Record<RepoFileKind, string> = {
  gitignore: '.gitignore',
  exclude: '.git/info/exclude',
  gitattributes: '.gitattributes',
  mailmap: '.mailmap',
  config: '.git/config',
}

/** Display name of a repository file. */
export const repoFileTitle = (kind: RepoFileKind): string => TITLES[kind]

/**
 * Appends a .gitignore template to the existing text. Blank template lines and lines the file
 * already has (compared trimmed) are dropped; comment lines are kept. When no pattern is new
 * (only comments would be added) the text is returned unchanged.
 */
export function mergeTemplate(existing: string, name: string, template: string): string {
  const have = new Set(existing.split('\n').map(l => l.trim()))
  const kept = template.split('\n').map(l => l.replace(/\r$/, '')).filter(l => {
    const t = l.trim()
    if (t === '') return false
    return t.startsWith('#') || !have.has(t)
  })
  if (!kept.some(l => !l.trim().startsWith('#'))) return existing
  let out = existing
  if (out !== '' && !out.endsWith('\n')) out += '\n'
  if (out !== '') out += '\n'
  return `${out}# --- ${name} ---\n${kept.join('\n')}\n`
}

/** Editor text of a loaded file: a textarea reports LF only, so CRLF is shown as LF (the backend restores CRLF on save). */
export const loadText = (content: string): string => content.replace(/\r\n/g, '\n')
