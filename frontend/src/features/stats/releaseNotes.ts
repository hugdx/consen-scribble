import type { ReleaseLine } from '../../api/types'

export type NotesFormat = 'text' | 'markdown' | 'html'
export interface NotesOptions { hash: boolean; author: boolean; body: boolean }

const MD_ESCAPES: Record<string, string> = { '<': '&lt;', '>': '&gt;' }
const mdEscape = (s: string) => s.replace(/[\\*_[\]<>]/g, c => MD_ESCAPES[c] ?? `\\${c}`)

const HTML_ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }
const htmlEscape = (s: string) => s.replace(/[&<>"']/g, c => HTML_ESCAPES[c])

const bodyOf = (l: ReleaseLine, o: NotesOptions) => (o.body ? l.body.replace(/\r\n?/g, '\n').trim() : '')
const indent = (body: string) => body.split('\n').map(x => (x === '' ? '' : `  ${x}`)).join('\n')

/** Formats release-note lines as a text, Markdown or HTML list. An option that is off drops its part and separator. */
export function formatReleaseNotes(lines: ReleaseLine[], format: NotesFormat, o: NotesOptions): string {
  if (format === 'html') {
    const items = lines.map(l => {
      const body = bodyOf(l, o)
      let s = htmlEscape(l.subject)
      if (o.hash) s += ` <code>${htmlEscape(l.shortHash)}</code>`
      if (o.author && l.author) s += ` ${htmlEscape(l.author)}`
      if (body) s += `<br>${htmlEscape(body).replace(/\n/g, '<br>')}`
      return `<li>${s}</li>\n`
    })
    return `<ul>\n${items.join('')}</ul>\n`
  }
  const md = format === 'markdown'
  return lines.map(l => {
    const body = bodyOf(l, o)
    const meta: string[] = []
    if (o.hash) meta.push(md ? `\`${l.shortHash}\`` : l.shortHash)
    if (o.author && l.author) meta.push(md ? mdEscape(l.author) : l.author)
    let s = `- ${md ? mdEscape(l.subject) : l.subject}`
    if (meta.length > 0) s += ` (${meta.join(', ')})`
    s += '\n'
    if (body) s += `${md ? '\n' : ''}${indent(md ? mdEscape(body) : body)}\n`
    return s
  }).join('')
}
