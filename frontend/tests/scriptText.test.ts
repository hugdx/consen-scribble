import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import type { Script } from '../src/api/types'
import { GLOBAL_HOTKEYS, effectiveHotkeys } from '../src/state/hotkeyModel'
import {
  NO_SHELL_NOTE, SCRIPT_EVENTS, SCRIPT_VARIABLES, SHELL_WARNINGS, duplicateScript, envName, scriptHotkeyProblem, finishedToast, moveScript, needsInput, newScript, selectionFor, validateScripts,
} from '../src/features/scripts/scriptText'

const base: Script = {
  id: 'a', name: 'Build', enabled: true, command: 'make', arguments: '', shell: false,
  mode: 'progress', event: '', inMenu: true, inGrid: false, hotkey: '', confirm: false,
}
const s = (p: Partial<Script>): Script => ({ ...base, ...p })
const eff = effectiveHotkeys(GLOBAL_HOTKEYS, {})
const check = (list: Script[]) => validateScripts(list, eff)

const goList = (file: string, name: string) => {
  const src = readFileSync(new URL(`../../backend/internal/scripts/${file}`, import.meta.url), 'utf8')
  const body = src.match(new RegExp(`var ${name} = \\[\\]string\\{([^}]*)\\}`))![1]
  return [...body.matchAll(/"([^"]+)"/g)].map(m => m[1])
}

describe('lists', () => {
  it('events match Go', () => expect(SCRIPT_EVENTS.map(e => e.id)).toEqual(goList('events.go', 'Events')))
  it('variables match Go', () => expect(SCRIPT_VARIABLES.map(v => v.name)).toEqual(goList('build.go', 'VarNames')))
  it('event labels', () => {
    expect(SCRIPT_EVENTS[0].label).toBe('Before commit')
    expect(SCRIPT_EVENTS[SCRIPT_EVENTS.length - 1].label).toBe('After submodule update')
  })
  it('envName follows Go', () => {
    expect(envName('sBranch')).toBe('CONSEN_SBRANCH')
    expect(envName('UserInput')).toBe('CONSEN_USERINPUT')
  })
})

describe('needsInput', () => {
  it('no-shell: {UserInput} in arguments or command', () => {
    expect(needsInput(s({ arguments: '-m {UserInput}' }))).toBe(true)
    expect(needsInput(s({ command: 'echo {UserInput}' }))).toBe(true)
    expect(needsInput(s({ arguments: '-m {sMessage}' }))).toBe(false)
  })
  it('no-shell: CONSEN_USERINPUT is plain text', () => {
    expect(needsInput(s({ command: 'echo $CONSEN_USERINPUT' }))).toBe(false)
  })
  it('shell: CONSEN_USERINPUT in any case, arguments ignored', () => {
    expect(needsInput(s({ shell: true, command: 'echo "$CONSEN_USERINPUT"' }))).toBe(true)
    expect(needsInput(s({ shell: true, command: 'echo $env:consen_userinput' }))).toBe(true)
    expect(needsInput(s({ shell: true, command: 'ls', arguments: '{UserInput}' }))).toBe(false)
  })
})

describe('validateScripts (Go messages)', () => {
  it('accepts a valid list', () => expect(check([s({}), s({ id: 'b', name: 'Test' })])).toBeNull())
  it('id', () => {
    expect(check([s({ id: '' })])).toBe('script id is required')
    expect(check([s({}), s({ name: 'Other' })])).toBe('two scripts have the id "a"')
  })
  it('name', () => {
    expect(check([s({ name: '  ' })])).toBe('script name is required')
    expect(check([s({}), s({ id: 'b', name: 'build' })])).toBe('two scripts are named "build"')
  })
  it('command, mode, event', () => {
    expect(check([s({ command: ' ' })])).toBe('script "Build": command is required')
    expect(check([s({ mode: 'x' as never })])).toBe('script "Build": unknown run mode "x"')
    expect(check([s({ event: 'oops' })])).toBe('script "Build": unknown event "oops"')
  })
  it('{UserInput} with an event', () => {
    const m = 'script "Build": scripts run on an event cannot use {UserInput}'
    expect(check([s({ event: 'afterCommit', arguments: '{UserInput}' })])).toBe(m)
    expect(check([s({ event: 'afterCommit', command: 'x {UserInput}' })])).toBe(m)
    expect(check([s({ event: 'afterCommit', shell: true, command: 'echo "$Consen_UserInput"' })])).toBe(m)
    expect(check([s({ event: 'afterCommit', arguments: '{sHash}' })])).toBeNull()
  })
  it('unterminated quote, no-shell only', () => {
    const m = 'script "Build": unterminated quote in arguments'
    expect(check([s({ arguments: `-m "abc` })])).toBe(m)
    expect(check([s({ arguments: `-m 'abc` })])).toBe(m)
    expect(check([s({ arguments: `-m "a\\"` })])).toBe(m)
    expect(check([s({ arguments: `-m "a\\\\" 'b' c\\d` })])).toBeNull()
    expect(check([s({ shell: true, arguments: `"abc` })])).toBeNull()
  })
  it('shell mode refuses a known {Var} and names the env var', () => {
    expect(check([s({ shell: true, command: 'git log {sBranch}' })]))
      .toBe('script "Build": shell scripts use environment variables instead of {sBranch}; write "$CONSEN_SBRANCH" (sh) or $env:CONSEN_SBRANCH (PowerShell)')
    expect(check([s({ shell: true, command: 'echo {Nope} {cHash}' })])).toContain('instead of {cHash}')
    expect(check([s({ shell: true, command: 'echo {Nope} "$CONSEN_SBRANCH"' })])).toBeNull()
    expect(check([s({ shell: false, command: 'echo {sBranch}' })])).toBeNull()
  })
  it('refuses a placeholder in the code argument of an interpreter (no shell)', () => {
    const msg = (cmd: string, v: string) => `script "Build": ${cmd} parses its argument as code; use Run through shell and $CONSEN_${v} instead`
    const bad = (command: string, args: string) => check([s({ command, arguments: args })])
    expect(bad('sh', '-c "echo {sMessage}"')).toBe(msg('sh', 'SMESSAGE'))
    expect(bad('/bin/bash', "-c 'echo {cBranch}'")).toBe(msg('bash', 'CBRANCH'))
    expect(bad('zsh', '-c {sHash}')).toBe(msg('zsh', 'SHASH'))
    expect(bad('C:\\tools\\Dash.EXE', '-c {sHash}')).toBe(msg('dash', 'SHASH'))
    expect(bad('ksh', '-x -c {sHash}')).toBe(msg('ksh', 'SHASH'))
    expect(bad('powershell', '-NoProfile -Command "Write-Output {sMessage}"')).toBe(msg('powershell', 'SMESSAGE'))
    expect(bad('pwsh.exe', '-command {sMessage}')).toBe(msg('pwsh', 'SMESSAGE'))
    expect(bad('PWSH', '-COMMAND x {UserInput}')).toBeNull()
    expect(bad('cmd', '/c echo {sMessage}')).toBe(msg('cmd', 'SMESSAGE'))
    expect(bad('cmd.exe', '/K dir x {WorkingDir}')).toBe(msg('cmd', 'WORKINGDIR'))
    expect(bad('cmd', '/C echo a {sHash}')).toBe(msg('cmd', 'SHASH'))
    for (const [c, a] of [['sh', `-c 'echo "$1"' x {sMessage}`], ['sh', './deploy.sh {cBranch}'], ['bash', '-c "echo hi"'], ['python', '-c {sMessage}'],
      ['cmd', 'echo {sMessage}'], ['powershell', '-File x.ps1 {sMessage}'], ['git', 'log -c {sMessage}'], ['sh', '-c "echo {nope}"']])
      expect(bad(c, a), `${c} ${a}`).toBeNull()
    expect(check([s({ shell: true, command: 'sh', arguments: '-c "{x}"' })])).toBeNull()
  })
  it('hotkeys', () => {
    expect(check([s({ hotkey: 'K' })])).toBe('Use Ctrl or Alt with a letter, digit or navigation key')
    expect(check([s({ hotkey: 'Ctrl+B' })])).toBe('Ctrl+B is assigned to Create branch')
    expect(check([s({ hotkey: 'Ctrl+Alt+R' }), s({ id: 'b', name: 'Test', hotkey: 'Ctrl+Alt+R' })])).toBe('Ctrl+Alt+R is assigned to Test')
    expect(check([s({ hotkey: 'Ctrl+Alt+R' })])).toBeNull()
  })
})

describe('list helpers', () => {
  it('newScript picks a free name and a fresh id', () => {
    expect(newScript([s({ name: 'New script' })]).name).toBe('New script 2')
    expect(newScript([s({ name: 'New script' }), s({ name: 'new script 2' })]).name).toBe('New script 3')
    const n = newScript([])
    expect(n).toMatchObject({ name: 'New script', mode: 'progress', enabled: true, event: '', shell: false })
    expect(n.id).toMatch(/^s[0-9a-z]+$/)
  })
  it('selectionFor drops other roots', () => {
    expect(selectionFor({ root: '/a', value: ['h'] }, '/b')).toEqual([])
    expect(selectionFor({ root: '/a', value: ['h'] }, '/a')).toEqual(['h'])
    expect(selectionFor(null, '/a')).toEqual([])
  })
  it('moveScript swaps neighbours, no-op at the ends', () => {
    const l = [s({ id: '1' }), s({ id: '2' }), s({ id: '3' })]
    expect(moveScript(l, 1, -1).map(x => x.id)).toEqual(['2', '1', '3'])
    expect(moveScript(l, 1, 1).map(x => x.id)).toEqual(['1', '3', '2'])
    expect(moveScript(l, 0, -1)).toBe(l)
    expect(moveScript(l, 2, 1)).toBe(l)
  })
})

describe('finishedToast', () => {
  const fin = (p: Partial<{ name: string; event: string; exitCode: number; output: string; error: string }>) =>
    ({ name: 'Build', event: '', exitCode: 0, output: '', error: '', ...p })
  it('manual success', () => expect(finishedToast(fin({}))).toEqual({ text: 'Build finished', kind: 'info' }))
  it('non-zero exit with output', () =>
    expect(finishedToast(fin({ exitCode: 2, output: 'boom\n' }))).toEqual({ text: 'Build failed (exit 2)\nboom', kind: 'error' }))
  it('error text', () =>
    expect(finishedToast(fin({ event: 'afterPush', error: 'executable file not found' })))
      .toEqual({ text: 'Build (after push) failed: executable file not found', kind: 'error' }))
  it('empty name: the damaged settings notice', () =>
    expect(finishedToast(fin({ name: '', event: 'beforeCommit', error: 'settings file is damaged; beforeCommit scripts did not run' })))
      .toEqual({ text: 'Settings file is damaged; before commit scripts did not run', kind: 'error' }))
})

describe('help text', () => {
  it('shell warnings cover env.go', () => {
    const all = SHELL_WARNINGS.join('\n')
    for (const w of ['test -v', '[ -v ]', 'printf -v', 'read', 'declare -n', 'local -i', 'unset', 'eval', 'let', 'trap', 'source', 'sh -c', 're-parses text', '%CONSEN_*%', '--', '& | < > ^ % !', 'fix 100% CPU', 'array subscript', 'arithmetic'])
      expect(all, w).toContain(w)
  })
  it('no-shell note', () => {
    expect(NO_SHELL_NOTE).toContain('No CONSEN_* environment variables')
    expect(NO_SHELL_NOTE).toContain('{UserInput}')
  })
})

describe('scriptHotkeyProblem (capture time)', () => {
  const list = [s({ id: 'a', hotkey: '' }), s({ id: 'b', name: 'Test', hotkey: 'Ctrl+Alt+R' })]
  it('invalid keys', () => expect(scriptHotkeyProblem('K', 'a', list, eff)).toBe('Use Ctrl or Alt with a letter, digit or navigation key'))
  it('global conflict', () => expect(scriptHotkeyProblem('Ctrl+B', 'a', list, eff)).toBe('Ctrl+B is assigned to Create branch'))
  it('other script conflict', () => expect(scriptHotkeyProblem('Ctrl+Alt+R', 'a', list, eff)).toBe('Ctrl+Alt+R is assigned to Test'))
  it('own keys and free keys are fine', () => {
    expect(scriptHotkeyProblem('Ctrl+Alt+R', 'b', list, eff)).toBeNull()
    expect(scriptHotkeyProblem('Ctrl+Alt+Q', 'a', list, eff)).toBeNull()
  })
})

describe('duplicateScript', () => {
  it('fresh id, free name, no hotkey', () => {
    const src = s({ name: 'Build', hotkey: 'Ctrl+Alt+R', command: 'make' })
    const d = duplicateScript(src, [src, s({ id: 'x', name: 'Build copy' })])
    expect(d).toMatchObject({ name: 'Build copy 2', hotkey: '', command: 'make' })
    expect(d.id).not.toBe(src.id)
  })
})
