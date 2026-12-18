import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'

const SRC = fileURLToPath(new URL('../src', import.meta.url))
const ALLOWED = new Set(['api/index.ts', 'main.tsx'])
const V2_NAMES = 'EventsOn|EventsEmit|WindowMinimise|WindowToggleMaximise|WindowIsMaximised|ClipboardGetText|ClipboardSetText|BrowserOpenURL'
const RUNTIME_USE = new RegExp(
  [
    'wailsjs',
    '@wailsio\\/runtime',
    'window as any\\)\\??\\.(go|runtime)',
    '\\b(window|globalThis|self)\\b\\s*(\\??\\.\\s*(runtime|go)\\b|\\??\\.?\\s*\\[\\s*[\'"`](runtime|go)[\'"`]\\s*\\])',
    `\\b(${V2_NAMES})\\b`,
    '\\bQuit\\(',
    // v3 runtime namespaces (the import itself is caught by '@wailsio\\/runtime')
    '\\b(Call|Events|Clipboard|Application|Browser|Dialogs|Screens|System|Flags|WML|Create|Updater)\\s*\\.\\s*[A-Z]\\w*\\s*\\(',
    '\\bWindow\\s*\\.\\s*[A-Z]\\w*\\s*\\(',
  ].join('|'),
)

const ALIAS = /:\s*any\s*=\s*(window|globalThis|self)\b/

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((d) => {
    const p = join(dir, d.name)
    if (d.isDirectory()) return sources(p)
    return /\.(ts|tsx)$/.test(d.name) ? [p] : []
  })
}

describe('Wails runtime seam', () => {
  it('the matcher catches each way of reaching the runtime', () => {
    const samples = [
      "import { Quit } from '../../wailsjs/runtime/runtime'",
      "import { Events } from '@wailsio/runtime'",
      '(window as any)?.runtime',
      '(window as any).runtime',
      "window['runtime']",
      'window["go"].main',
      'globalThis.runtime',
      'self.go.main.App',
      'window?.runtime',
      'const w: any = window; w.go',
      'rt.EventsOn(name, cb)',
      'EventsEmit("x")',
      'WindowMinimise()',
      'WindowToggleMaximise()',
      'WindowIsMaximised()',
      'ClipboardGetText()',
      'ClipboardSetText(t)',
      'BrowserOpenURL(u)',
      'Quit()',
      "Call.ByName('main.App.X')",
      'Events.On(name, cb)',
      'Clipboard.SetText(t)',
      'Application.Quit()',
      'Window.Minimise()',
      'Browser.OpenURL(u)',
      'Window.SetTitle(t)',
      'System.IsDarkMode()',
      'Screens.GetAll()',
    ]
    // An aliased window (`const w: any = window`) is caught by ALIAS.
    const missed = samples.filter((x) => !RUNTIME_USE.test(x) && !ALIAS.test(x))
    expect(missed).toEqual([])
    expect(RUNTIME_USE.test('const x = appWindow.quit()')).toBe(false)
  })

  it('the allow-listed adapter exists', () => {
    for (const rel of ALLOWED) expect(existsSync(join(SRC, rel)), rel).toBe(true)
  })

  it('only the api adapter touches the Wails runtime', () => {
    const offenders = sources(SRC)
      .map((p) => relative(SRC, p).split('\\').join('/'))
      .filter((rel) => !ALLOWED.has(rel))
      .filter((rel) => {
        const text = readFileSync(join(SRC, rel), 'utf8')
        return RUNTIME_USE.test(text) || ALIAS.test(text)
      })
    expect(offenders).toEqual([])
  })
})
