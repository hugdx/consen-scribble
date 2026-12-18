import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import { describe, expect, it } from 'vitest'
import ts from 'typescript'

/** Paths relative to frontend/src: files or folders whose .tsx files must not contain untranslated text. */
const TRANSLATED: string[] = ['App.tsx', 'components', 'state', 'features/tabs', 'features/cli', 'features/console', 'features/mergeeditor', 'features/updates', 'features/settings', 'features/history', 'features/worktree', 'features/stash', 'features/conflicts', 'features/worktrees', 'features/submodules', 'features/branches', 'features/remote', 'features/switcher', 'features/init', 'features/askpass', 'features/dashboard', 'features/hosting', 'features/buildstatus', 'features/maintenance', 'features/tools', 'features/stats', 'features/output']

export interface Untranslated { line: number; text: string }

const LETTER = /\p{L}/u
const ENTITY = /&(?:[a-zA-Z]+|#\w+);/g
const hasLetter = (s: string) => LETTER.test(s.replace(ENTITY, ''))
/** JSX attributes whose literal value is shown to the user (Ruling 20, plus Ruling 12). */
const TEXT_ATTRS = new Set([
  'title', 'label', 'placeholder', 'content', 'aria-label', 'hint', 'okLabel', 'emptyText', 'validationMessage',
  'text', 'ariaLabel', 'empty', 'emptyLabel', 'alt',
])
const TEXT_PROPS = new Set(['label', 'title', 'text'])
const TEXT_SETTER = /^set[A-Z]?\w*(Error|Message|Progress|Note|Status)$/
const UPPER_SNAKE = /^[A-Z][A-Z0-9_]*$/

function isTextLiteral(n: ts.Node): n is ts.StringLiteral | ts.NoSubstitutionTemplateLiteral | ts.TemplateExpression {
  return ts.isStringLiteral(n) || ts.isNoSubstitutionTemplateLiteral(n) || ts.isTemplateExpression(n)
}

function literalHasLetter(n: ts.StringLiteral | ts.NoSubstitutionTemplateLiteral | ts.TemplateExpression): boolean {
  if (ts.isTemplateExpression(n)) return hasLetter(n.head.text) || n.templateSpans.some(s => hasLetter(s.literal.text))
  return hasLetter(n.text)
}

/** The literals an expression can evaluate to, looking through ?:, &&, ||, ??, parentheses and casts. */
function literalsIn(e: ts.Expression | undefined): ts.Node[] {
  if (!e) return []
  if (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e) || ts.isNonNullExpression(e)) {
    return literalsIn(e.expression)
  }
  if (ts.isConditionalExpression(e)) return [...literalsIn(e.whenTrue), ...literalsIn(e.whenFalse)]
  if (ts.isBinaryExpression(e)) {
    const op = e.operatorToken.kind
    if (op === ts.SyntaxKind.AmpersandAmpersandToken) return literalsIn(e.right)
    if (op === ts.SyntaxKind.BarBarToken || op === ts.SyntaxKind.QuestionQuestionToken) {
      return [...literalsIn(e.left), ...literalsIn(e.right)]
    }
    return []
  }
  return isTextLiteral(e) && literalHasLetter(e) ? [e] : []
}

/** Text a user would read in a .tsx source that does not go through t() / tk(). Lines marked `i18n-ignore` are skipped. */
export function findUntranslated(file: string, source: string): Untranslated[] {
  const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX)
  const lines = source.split('\n')
  const found: Untranslated[] = []
  const report = (start: number, text: string) => {
    const line = sf.getLineAndCharacterOfPosition(start).line
    if (lines[line].includes('i18n-ignore')) return
    found.push({ line: line + 1, text: text.trim().replace(/\s+/g, ' ').slice(0, 60) })
  }
  const reportAll = (nodes: ts.Node[]) => nodes.forEach(n => report(n.getStart(sf), n.getText(sf)))
  const visit = (n: ts.Node): void => {
    if (ts.isJsxText(n)) {
      const t = n.text
      if (hasLetter(t)) report(n.getStart(sf) + (t.length - t.trimStart().length), t)
    } else if (ts.isJsxExpression(n) && (ts.isJsxElement(n.parent) || ts.isJsxFragment(n.parent))) {
      reportAll(literalsIn(n.expression))
    } else if (ts.isJsxAttribute(n) && n.initializer && TEXT_ATTRS.has(n.name.getText(sf))) {
      const init = n.initializer
      if (ts.isJsxExpression(init)) reportAll(literalsIn(init.expression))
      else if (ts.isStringLiteral(init) && hasLetter(init.text)) reportAll([init])
    } else if (ts.isPropertyAssignment(n) && (ts.isIdentifier(n.name) || ts.isStringLiteral(n.name)) && TEXT_PROPS.has(n.name.text)) {
      reportAll(literalsIn(n.initializer))
    } else if (ts.isCallExpression(n) && ts.isIdentifier(n.expression)
      && (n.expression.text === 'notify' || TEXT_SETTER.test(n.expression.text))) {
      reportAll(literalsIn(n.arguments[0]))
    } else if ((ts.isParameter(n) || ts.isBindingElement(n)) && ts.isIdentifier(n.name)
      && (TEXT_ATTRS.has(n.name.text) || TEXT_PROPS.has(n.name.text))) {
      reportAll(literalsIn(n.initializer))
    } else if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && UPPER_SNAKE.test(n.name.text)
      && ts.isVariableDeclarationList(n.parent) && (n.parent.flags & ts.NodeFlags.Const) !== 0 && n.initializer) {
      const lit = literalsIn(n.initializer).filter(l => /\s/.test(l.getText(sf).slice(1, -1)))
      reportAll(lit)
    }
    ts.forEachChild(n, visit)
  }
  visit(sf)
  return found
}

const SRC = new URL('../src/', import.meta.url).pathname

function tsxFiles(p: string): string[] {
  const full = join(SRC, p)
  if (statSync(full).isFile()) return full.endsWith('.tsx') ? [full] : []
  return readdirSync(full, { withFileTypes: true }).flatMap(e => tsxFiles(join(p, e.name)))
}

const count = (src: string) => findUntranslated('x.tsx', src).length

describe('findUntranslated', () => {
  it('reports JSX text with a letter', () => {
    expect(count('const a = <b>Hello</b>')).toBe(1)
    expect(count("const a = <b>{t('x')}</b>")).toBe(0)
    expect(count('const a = <b> · </b>')).toBe(0)
    expect(count('const a = <b>{" "}</b>')).toBe(0)
    expect(count('const a = <b>Ünï</b>')).toBe(1)
  })
  it('reports line numbers and text', () => {
    expect(findUntranslated('x.tsx', 'const a = (\n  <b>\n    Hello\n  </b>\n)')).toEqual([{ line: 3, text: 'Hello' }])
  })
  it('reports literal attribute values', () => {
    expect(count('const a = <Button title="Refresh" />')).toBe(1)
    expect(count("const a = <Button title={t('a')} />")).toBe(0)
    expect(count('const a = <T title={`Open ${x}`} />')).toBe(1)
    expect(count('const a = <T text="Hello" />')).toBe(1)
    expect(count('const a = <T ariaLabel="Close it" empty="Nothing" emptyLabel="None" />')).toBe(3)
    expect(count('const a = <T aria-label="Close" placeholder="Find" hint="Tip" content="Tip" okLabel="Go" label="L" validationMessage="V" emptyText="E" />')).toBe(8)
    expect(count('const a = <T className="a b" data-x="hello world" />')).toBe(0)
    expect(count('const a = <T title="" label="..." />')).toBe(0)
  })
  it('looks through ternaries and logical operators in JSX', () => {
    expect(count("const a = <b>{busy ? 'Saving…' : 'Save'}</b>")).toBe(2)
    expect(count("const a = <T title={x ? 'A b' : 'C'} />")).toBe(2)
    expect(count("const a = <b>{x && 'Shown'}</b>")).toBe(1)
    expect(count("const a = <b>{'Shown' || y}</b>")).toBe(1)
    expect(count("const a = <b>{(x ? t('a') : t('b')) ?? 'Other'}</b>")).toBe(1)
    expect(count("const a = <b>{(x ? 'Yes' : t('b')) as string}</b>")).toBe(1)
    expect(count("const a = <T className={x ? 'a b' : 'c'} />")).toBe(0)
    expect(count("const a = <b>{x ? t('a') : t('b')}</b>")).toBe(0)
    expect(count("const a = <b>{x ? 'a' : ''}</b>")).toBe(1)
  })
  it('reports object properties label, title and text', () => {
    expect(count("const o = { label: 'Open' }")).toBe(1)
    expect(count("const o = { title: `Hi ${x}`, text: 'Hey' }")).toBe(2)
    expect(count("const o = { 'label': x ? 'Yes' : 'No' }")).toBe(2)
    expect(count("const o = { label: t('a'), id: 'open' }")).toBe(0)
  })
  it('reports notify and set*Error style calls', () => {
    expect(count("notify('Saved')")).toBe(1)
    expect(count("notify(errorMessage(e), 'error')")).toBe(0)
    expect(count("notify(`Saved ${n}`)")).toBe(1)
    expect(count("setError('Bad thing')")).toBe(1)
    expect(count("setProgress('Reading history…')")).toBe(1)
    expect(count("setSaveMessage('Done')")).toBe(1)
    expect(count("setNote(x ? 'A b' : 'c')")).toBe(2)
    expect(count("setStatus('Ready')")).toBe(1)
    expect(count("setError('')")).toBe(0)
    expect(count("setError(errorMessage(e))")).toBe(0)
    expect(count("setOpen('Hello')")).toBe(0)
  })
  it('reports sentence constants', () => {
    expect(count("const NOTE = 'Use a terminal.'")).toBe(1)
    expect(count("const KEY = 'layout.sidebarWidth'")).toBe(0)
    expect(count("const note = 'Use a terminal.'")).toBe(0)
    expect(count('const GPG_NOTE = `Use ${x} here`')).toBe(1)
    expect(count("const SIZE = '12 40'")).toBe(0)
  })
  it('reports string defaults of text-named parameters and bindings', () => {
    expect(count("function f(title = 'Update submodules') {}")).toBe(1)
    expect(count("const f = ({ label = 'Open it', placeholder = 'No upstream' }: P) => null")).toBe(2)
    expect(count("const f = (hint = x ? 'A b' : 'C') => null")).toBe(2)
    expect(count("const f = ({ emptyText = 'Nothing found' }) => null")).toBe(1)
    expect(count("function f(title = t('a'), label = '', mode = 'Some thing') {}")).toBe(0)
    expect(count("function f(title: string) {}")).toBe(0)
  })
  it('ignores HTML entities when looking for letters', () => {
    expect(count('const a = <b>&lt;{x}&gt;</b>')).toBe(0)
    expect(count('const a = <b>&nbsp;&#8594;&#x2192;</b>')).toBe(0)
    expect(count('const a = <b>&lt;Open&gt;</b>')).toBe(1)
  })
  it('reports a literal alt', () => {
    expect(count('const a = <img alt="Logo" />')).toBe(1)
    expect(count('const a = <img alt="" />')).toBe(0)
    expect(count('const a = <img alt={t(\'x\')} />')).toBe(0)
  })
  it('skips lines marked i18n-ignore', () => {
    expect(count('const a = <b>Consen - Scribble</b> // i18n-ignore')).toBe(0)
    expect(count('const a = <div><b>Consen</b> {/* i18n-ignore */}</div>')).toBe(0)
    expect(count("const o = { label: 'English' } // i18n-ignore")).toBe(0)
    expect(count('const a = <b>Consen - Scribble</b>\nconst c = <b>Other</b>')).toBe(2)
  })
})

describe('translated files', () => {
  const files = TRANSLATED.flatMap(tsxFiles)
  it('lists files', () => {
    expect(files.length).toBeGreaterThan(5)
  })
  it('every translated file is clean', () => {
    const found = files.flatMap(f =>
      findUntranslated(f, readFileSync(f, 'utf8')).map(u => `${relative(SRC, f).split(sep).join('/')}:${u.line} ${u.text}`))
    expect(found).toEqual([])
  })
})
