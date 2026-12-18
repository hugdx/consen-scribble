import hljs from 'highlight.js/lib/common'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import powershell from 'highlight.js/lib/languages/powershell'
import cmake from 'highlight.js/lib/languages/cmake'

hljs.registerLanguage('dockerfile', dockerfile)
hljs.registerLanguage('powershell', powershell)
hljs.registerLanguage('cmake', cmake)

/**
 * Highlights a text and returns the HTML of every line. highlight.js returns
 * one HTML string whose <span>s may run over several lines (block comments,
 * template strings): spans still open at a line end are closed there and
 * reopened at the start of the next line, so every line stands on its own and
 * a viewer can render only the lines on screen.
 */
export function highlightLines(text: string, lang: string): string[] | null {
  if (!hljs.getLanguage(lang)) return null
  return splitHtmlLines(hljs.highlight(text, { language: lang, ignoreIllegals: true }).value)
}

export function splitHtmlLines(html: string): string[] {
  const lines: string[] = []
  const open: string[] = []
  let cur = ''
  let last = 0
  const re = /<span[^>]*>|<\/span>|\n/g
  for (let m = re.exec(html); m; m = re.exec(html)) {
    cur += html.slice(last, m.index)
    last = m.index + m[0].length
    if (m[0] === '\n') {
      lines.push(cur + '</span>'.repeat(open.length))
      cur = open.join('')
    } else if (m[0] === '</span>') {
      open.pop(); cur += m[0]
    } else {
      open.push(m[0]); cur += m[0]
    }
  }
  lines.push(cur + html.slice(last))
  return lines
}
