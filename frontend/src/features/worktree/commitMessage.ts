/** Pure helpers for the commit message box. */

export interface MessageProblems {
  subjectLength: number
  secondLineNotEmpty: boolean
  /** 1-based numbers of lines longer than the limit (lines starting with '#' are skipped). */
  longLines: number[]
}

export function messageProblems(msg: string, maxLen: number): MessageProblems {
  const lines = msg.split('\n')
  const longLines: number[] = []
  lines.forEach((l, i) => {
    if (!l.startsWith('#') && l.length > maxLen) longLines.push(i + 1)
  })
  return {
    subjectLength: lines[0].length,
    secondLineNotEmpty: lines.length > 1 && lines[1].trim() !== '',
    longLines,
  }
}

function wrapLine(line: string, width: number): string {
  if (line.length <= width || /^\s/.test(line) || line.startsWith('#') || /^[A-Za-z0-9-]+:\s/.test(line)) return line
  const out: string[] = []
  let cur = ''
  for (const word of line.split(/ +/).filter(Boolean)) {
    if (cur === '') cur = word
    else if (cur.length + 1 + word.length <= width) cur += ' ' + word
    else { out.push(cur); cur = word }
  }
  out.push(cur)
  return out.join('\n')
}

/** Wraps the body (line 3 on) at spaces; the subject and the blank line after it are untouched. */
export function wrapBody(msg: string, width: number): string {
  return msg.split('\n').map((l, i) => (i < 2 ? l : wrapLine(l, width))).join('\n')
}

/** Removes '#' comment lines and trailing blank lines from a commit template. */
export function stripTemplateComments(t: string): string {
  return t.split('\n').filter(l => !l.startsWith('#')).join('\n').replace(/\s+$/, '')
}
