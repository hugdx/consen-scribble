/**
 * Pure logic of the Scripts UI: the event and variable lists, the validation that mirrors Go's
 * scripts.Validate (backend/internal/scripts/validate.go), and small list helpers.
 * Type-only imports besides hotkeyModel (pure too); no React, no DOM, no store.
 */
import type { Script, ScriptFinished } from '../../api/types'
import { hotkeyOwner, validateHotkey, type Hotkey } from '../../state/hotkeyModel'
import type { Scoped } from '../submodules/submoduleText'

/** The events a script can run on, in the order of Go's scripts.Events (a test keeps them in sync). */
export const SCRIPT_EVENTS: { id: string; label: string }[] = [
  { id: 'beforeCommit', label: 'Before commit' },
  { id: 'afterCommit', label: 'After commit' },
  { id: 'beforeCheckout', label: 'Before checkout' },
  { id: 'afterCheckout', label: 'After checkout' },
  { id: 'beforePull', label: 'Before pull' },
  { id: 'afterPull', label: 'After pull' },
  { id: 'beforePush', label: 'Before push' },
  { id: 'afterPush', label: 'After push' },
  { id: 'beforeFetch', label: 'Before fetch' },
  { id: 'afterFetch', label: 'After fetch' },
  { id: 'afterSubmoduleUpdate', label: 'After submodule update' },
]

/** The script variables, in the order of Go's scripts.VarNames (a test keeps them in sync). */
export const SCRIPT_VARIABLES: { name: string; help: string }[] = [
  { name: 'WorkingDir', help: 'The repository root' },
  { name: 'RepoName', help: 'The name of the repository folder' },
  { name: 'cHash', help: 'Full hash of HEAD' },
  { name: 'cBranch', help: 'The current branch (empty when detached)' },
  { name: 'cMessage', help: 'Subject of HEAD' },
  { name: 'cAuthor', help: 'Author name of HEAD' },
  { name: 'cAuthorEmail', help: 'Author email of HEAD' },
  { name: 'cTag', help: 'Tags at HEAD' },
  { name: 'cDefaultRemote', help: 'The default remote: the upstream\'s, else origin, else the first' },
  { name: 'cDefaultRemoteUrl', help: 'URL of the default remote, as configured' },
  { name: 'sHash', help: 'Hash of the first selected commit' },
  { name: 'sHashes', help: 'Hashes of all selected commits' },
  { name: 'sMessage', help: 'Subject of the first selected commit' },
  { name: 'sAuthor', help: 'Author name of the first selected commit' },
  { name: 'sAuthorEmail', help: 'Author email of the first selected commit' },
  { name: 'sAuthorDate', help: 'Author date of the first selected commit (ISO 8601)' },
  { name: 'sBranch', help: 'Local branches at the first selected commit' },
  { name: 'sRemoteBranch', help: 'Remote branches at the first selected commit' },
  { name: 'sTag', help: 'Tags at the first selected commit' },
  { name: 'UserInput', help: 'Text typed when the script starts (manual runs only)' },
]

/** The environment variable that carries script variable `name` (Go envName). */
export function envName(name: string): string {
  return 'CONSEN_' + name.toUpperCase().replace(/[^A-Z0-9_]/g, '')
}

/** The safety warnings of shell mode (env.go), shown in the help text. */
export const SHELL_WARNINGS: string[] = [
  'Always put "$CONSEN_NAME" in double quotes in sh.',
  'Never pass a value to arithmetic ($(( )), (( )), [[ -eq ]]) or to an array subscript: bash evaluates it, so a hostile commit subject or branch name would run as code.',
  'Never pass a value to features that take a variable name: test -v, [ -v ], printf -v, read, declare -n or -i, local -i, unset.',
  'Never pass a value to eval, let, trap, source, sh -c, or anything else that re-parses text.',
  'Batch files (.bat, .cmd) must not read %CONSEN_*%.',
  'Put -- before a value that might start with a dash.',
  'On Windows, values containing & | < > ^ % ! are refused in shell mode, so a commit like "fix 100% CPU" cannot be passed.',
]

/** Shown with the no-shell help: no environment variables there; only {UserInput} prompts. */
export const NO_SHELL_NOTE = 'No CONSEN_* environment variables are set without a shell (values travel as arguments), and only {UserInput} in the command or arguments asks for input when the script starts.'

const CONSEN_USERINPUT = 'consen_userinput'

/** True when the script reads the text the user types when it starts. */
export function needsInput(s: Script): boolean {
  if (s.shell) return s.command.toLowerCase().includes(CONSEN_USERINPUT)
  return s.command.includes('{UserInput}') || s.arguments.includes('{UserInput}')
}

/** Go's SplitArgs: the words of an arguments string, or null for an unterminated quote. */
function splitArgs(s: string): string[] | null {
  const rs = [...s]
  const out: string[] = []
  let cur = ''
  let inWord = false
  const flush = () => { if (inWord) out.push(cur); cur = ''; inWord = false }
  for (let i = 0; i < rs.length; i++) {
    const c = rs[i]
    if (c === ' ' || c === '\t' || c === '\n' || c === '\r') flush()
    else if (c === "'") {
      const j = rs.indexOf("'", i + 1)
      if (j < 0) return null
      cur += rs.slice(i + 1, j).join('')
      inWord = true
      i = j
    } else if (c === '"') {
      let j = i + 1
      let closed = false
      while (j < rs.length) {
        if (rs[j] === '\\' && j + 1 < rs.length && (rs[j + 1] === '"' || rs[j + 1] === '\\')) { cur += rs[j + 1]; j += 2; continue }
        if (rs[j] === '"') { closed = true; break }
        cur += rs[j]
        j++
      }
      if (!closed) return null
      inWord = true
      i = j
    } else {
      cur += c
      inWord = true
    }
  }
  flush()
  return out
}

const KNOWN = new Set(SCRIPT_VARIABLES.map(v => v.name))

/**
 * Go's interpreterError: without a shell, a known {Var} in the code argument of sh -c,
 * powershell -Command or cmd /c would be evaluated as code. Partial: only the program named
 * in the template is seen.
 */
function interpreterError(scriptName: string, command: string, args: string[]): string | null {
  let cmd = command.toLowerCase()
  const slash = Math.max(cmd.lastIndexOf('/'), cmd.lastIndexOf('\\'))
  if (slash >= 0) cmd = cmd.slice(slash + 1)
  if (cmd.endsWith('.exe')) cmd = cmd.slice(0, -4)
  let flags: string[]
  let one = true // only the argument after the flag, not all after it
  if (['sh', 'bash', 'dash', 'zsh', 'ksh'].includes(cmd)) flags = ['-c']
  else if (cmd === 'powershell' || cmd === 'pwsh') flags = ['-c', '-command']
  else if (cmd === 'cmd') { flags = ['/c', '/k']; one = false }
  else return null
  const at = args.findIndex(a => flags.includes(a.toLowerCase()))
  if (at < 0) return null
  for (let j = at + 1; j < args.length; j++) {
    for (const m of args[j].matchAll(/\{([A-Za-z]+)\}/g)) {
      if (KNOWN.has(m[1])) return `script "${scriptName}": ${cmd} parses its argument as code; use Run through shell and $${envName(m[1])} instead`
    }
    if (one) break
  }
  return null
}

/** The first known {Var} of a shell-mode script text, as Go's shellPlaceholderError reports it. */
function shellPlaceholderError(scriptName: string, text: string): string | null {
  for (const m of text.matchAll(/\{([A-Za-z]+)\}/g)) {
    if (KNOWN.has(m[1])) {
      const e = envName(m[1])
      return `script "${scriptName}": shell scripts use environment variables instead of {${m[1]}}; write "$${e}" (sh) or $env:${e} (PowerShell)`
    }
  }
  return null
}

/** Why `keys` cannot be the shortcut of script `selfId`: invalid, or already used by a global shortcut or another script. */
export function scriptHotkeyProblem(keys: string, selfId: string, list: Script[], hotkeys: Hotkey[]): string | null {
  const bad = validateHotkey(keys)
  if (bad) return bad
  const others = list.filter(x => x.hotkey !== '').map(x => ({ id: x.id, name: x.name, hotkey: x.hotkey }))
  const owner = hotkeyOwner(keys, `script:${selfId}`, hotkeys, others)
  return owner ? `${keys} is assigned to ${owner.label}` : null
}

const q = (s: string) => JSON.stringify(s) // Go's %q for ordinary text

/**
 * The first problem of the list, or null. The messages are Go's scripts.Validate messages; the
 * shortcut checks (valid keys, no clash with a global shortcut or another script) are UI-only.
 * `hotkeys` are the effective global shortcuts. The Windows-only refusals depend on the machine
 * and on run-time values, so they stay in the backend.
 */
export function validateScripts(list: Script[], hotkeys: Hotkey[]): string | null {
  const ids = new Set<string>()
  const names = new Set<string>()
  for (const s of list) {
    if (s.id === '') return 'script id is required'
    if (ids.has(s.id)) return `two scripts have the id ${q(s.id)}`
    ids.add(s.id)
    const name = s.name.trim()
    if (name === '') return 'script name is required'
    const key = name.toLowerCase()
    if (names.has(key)) return `two scripts are named ${q(s.name)}`
    names.add(key)
    if (s.command.trim() === '') return `script ${q(s.name)}: command is required`
    if (s.mode !== 'progress' && s.mode !== 'background') return `script ${q(s.name)}: unknown run mode ${q(s.mode)}`
    if (s.event !== '' && !SCRIPT_EVENTS.some(e => e.id === s.event)) return `script ${q(s.name)}: unknown event ${q(s.event)}`
    if (s.event !== '' && (s.command.includes('{UserInput}') || s.arguments.includes('{UserInput}') ||
        (s.shell && s.command.toLowerCase().includes(CONSEN_USERINPUT)))) {
      return `script ${q(s.name)}: scripts run on an event cannot use {UserInput}`
    }
    if (s.shell) {
      const err = shellPlaceholderError(s.name, s.command)
      if (err) return err
    } else {
      const args = splitArgs(s.arguments)
      if (args === null) return `script ${q(s.name)}: unterminated quote in arguments`
      const err = interpreterError(s.name, s.command, args)
      if (err) return err
    }
  }
  for (const s of list) {
    if (s.hotkey === '') continue
    const bad = scriptHotkeyProblem(s.hotkey, s.id, list, hotkeys)
    if (bad) return bad
  }
  return null
}

/** A new enabled script with a name that is free in `existing` ("New script", "New script 2", …). */
export function newScript(existing: Script[]): Script {
  const taken = new Set(existing.map(s => s.name.trim().toLowerCase()))
  let name = 'New script'
  for (let n = 2; taken.has(name.toLowerCase()); n++) name = `New script ${n}`
  const id = `s${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
  return { id, name, enabled: true, command: '', arguments: '', shell: false, mode: 'progress', event: '', inMenu: true, inGrid: false, hotkey: '', confirm: false }
}

/** A copy of `s` with a fresh id and a free name ("<name> copy", "<name> copy 2", …). */
export function duplicateScript(s: Script, existing: Script[]): Script {
  const taken = new Set(existing.map(x => x.name.trim().toLowerCase()))
  let name = `${s.name} copy`
  for (let n = 2; taken.has(name.toLowerCase()); n++) name = `${s.name} copy ${n}`
  const fresh = newScript(existing)
  return { ...s, id: fresh.id, name, hotkey: '' }
}

/** The selected commits, but only when they were selected in repository `root`. */
export function selectionFor(sel: Scoped<string[]> | null, root: string): string[] {
  return sel !== null && sel.root === root ? sel.value : []
}

/** A new list with the script at `index` swapped with its neighbour; the same list at the ends. */
export function moveScript(list: Script[], index: number, delta: -1 | 1): Script[] {
  const to = index + delta
  if (index < 0 || index >= list.length || to < 0 || to >= list.length) return list
  const next = list.slice()
  ;[next[index], next[to]] = [next[to], next[index]]
  return next
}

/** True when the editor's list differs from the saved one. */
export function scriptsChanged(a: Script[], b: Script[]): boolean {
  return JSON.stringify(a) !== JSON.stringify(b)
}

const eventLabel = (id: string) => SCRIPT_EVENTS.find(e => e.id === id)?.label ?? id

/**
 * The toast for a script:finished event. An empty name is the "settings file is damaged" notice of
 * a before/after event: the event id in it is shown as its label. Texts from the backend are
 * already redacted.
 */
export function finishedToast(e: ScriptFinished): { text: string; kind: 'info' | 'error' } {
  if (e.name === '') {
    const text = e.error !== '' ? e.error.split(e.event).join(eventLabel(e.event).toLowerCase()) : `Scripts did not run (${eventLabel(e.event)})`
    return { text: text.charAt(0).toUpperCase() + text.slice(1), kind: 'error' }
  }
  const who = e.event !== '' ? `${e.name} (${eventLabel(e.event).toLowerCase()})` : e.name
  if (e.error === '' && e.exitCode === 0) return { text: `${who} finished`, kind: 'info' }
  const head = e.error !== '' ? `${who} failed: ${e.error}` : `${who} failed (exit ${e.exitCode})`
  const out = e.output.trim()
  return { text: out !== '' ? `${head}\n${out}` : head, kind: 'error' }
}
