import { Terminal, type ITheme } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { api, errorMessage, onTerminalData, onTerminalExit } from '../../api'
import { i18n } from '../../i18n'
import { IS_MAC } from '../../components/WindowControls'
import { effectiveGlobalHotkeys, keyName } from '../../state/hotkeys'
import { getSettings } from '../../state/settings'
import { needsConfirm } from '../../state/confirmations'
import { onTabClosed, setTabLeaveGuard } from '../tabs/tabsStore'
import {
  AckBatcher, base64ToBytes, binaryToBase64, chunkString, consoleKeyAction, sessionRouter, terminalAppKeys, utf8ToBase64,
} from './terminalModel'

/**
 * One xterm `Terminal` per repository tab, kept for the life of the tab's session. The Console view only attaches
 * the terminal's element while it is shown, so output that arrives meanwhile is kept in xterm's buffer.
 * Every function is idempotent (StrictMode mounts twice). The session ends through `closeSession`
 * (tab closed / repository replaced, via `onTabClosed`) or with the process.
 */

export type ConsolePhase = 'none' | 'starting' | 'running' | 'exited' | 'failed'
export interface ConsoleStatus { phase: ConsolePhase; code: number; error: string }
const NONE: ConsoleStatus = { phase: 'none', code: 0, error: '' }

type Buffered = { kind: 'data'; bytes: Uint8Array } | { kind: 'exit'; code: number }

interface Entry {
  tabId: string
  root: string
  term: Terminal
  fit: FitAddon
  id: string | null
  status: ConsoleStatus
  acks: AckBatcher
  host: HTMLElement | null
  opened: boolean
  closed: boolean
  input: Promise<void> // keystrokes are sent one after the other: separate IPC calls could overtake each other
  size: { cols: number; rows: number }
  tail: number | undefined // pending tail-ack timer
}

const entries = new Map<string, Entry>()
const router = sessionRouter<Entry, Buffered>()
const listeners = new Set<() => void>()
let ready: Promise<void> = Promise.resolve()
let inited = false
let notice: ((text: string, kind: 'info' | 'error') => void) | null = null

const DEFAULT_MONO = '"Cascadia Code", "Cascadia Mono", Consolas, ui-monospace, "SF Mono", Menlo, "DejaVu Sans Mono", monospace'
let style: { dark: boolean; fontFamily: string; fontSize: number } = { dark: true, fontFamily: DEFAULT_MONO, fontSize: 12 }

const emit = () => listeners.forEach(l => l())
export function subscribeConsoles(fn: () => void): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

/** The state of a tab's console (a stable object until it changes). */
export function consoleStatus(tabId: string): ConsoleStatus {
  return entries.get(tabId)?.status ?? NONE
}

function setStatus(e: Entry, s: Partial<ConsoleStatus>) {
  e.status = { ...e.status, ...s }
  emit()
}

export function isRunning(tabId: string): boolean {
  const p = entries.get(tabId)?.status.phase
  return p === 'running' || p === 'starting'
}

function themeOf(dark: boolean): ITheme {
  return dark
    ? { background: '#1e1f22', foreground: '#dfe1e5', cursor: '#dfe1e5', selectionBackground: '#3a5a8a' }
    : { background: '#ffffff', foreground: '#1f2328', cursor: '#1f2328', selectionBackground: '#b6d7ff' }
}

/** Colours and font of every console (new and existing); the Console host calls it when the theme or font changes. */
export function setConsoleStyle(next: { dark: boolean; fontFamily: string; fontSize: number }): void {
  style = { ...next, fontFamily: next.fontFamily || DEFAULT_MONO }
  for (const e of entries.values()) {
    e.term.options.theme = themeOf(style.dark)
    e.term.options.fontFamily = style.fontFamily
    e.term.options.fontSize = style.fontSize
    fitEntry(e)
  }
}

function warn(text: string) { notice?.(text, 'error') }

function ack(id: string, n: number) {
  if (n > 0) api.terminalAck(id, n).catch(err => console.error('terminalAck failed', err))
}

function deliverData(e: Entry, bytes: Uint8Array) {
  // The count is of decoded bytes (R21), reported once xterm has parsed them.
  e.term.write(bytes, () => {
    const id = e.id
    if (!id) return
    ack(id, e.acks.add(bytes.length))
    // The last bytes (under the batch size) are acknowledged shortly after the output stops.
    window.clearTimeout(e.tail)
    e.tail = window.setTimeout(() => { if (e.id && !e.closed) ack(e.id, e.acks.flush()) }, 50)
  })
}

function deliverExit(e: Entry, code: number) {
  if (e.closed || e.status.phase === 'exited') return
  if (e.id) ack(e.id, e.acks.flush())
  e.term.write('\r\n\x1b[2m' + i18n.t('console.exited', { code }) + '\x1b[0m\r\n')
  setStatus(e, { phase: 'exited', code })
}

function init() {
  if (inited) return
  inited = true
  onTerminalData(ev => {
    const bytes = base64ToBytes(ev.data)
    const e = router.get(ev.id)
    if (e) { deliverData(e, bytes); return }
    for (const d of router.push(ev.id, { kind: 'data', bytes }, bytes.length)) ack(d.id, d.bytes)
  })
  onTerminalExit(ev => {
    const e = router.get(ev.id)
    if (e) deliverExit(e, ev.code)
    else router.push(ev.id, { kind: 'exit', code: ev.code }, 0)
  })
  // A closed or emptied tab, or one whose repository was replaced, ends its console. When the user was not asked
  // (a failed open clears the tab without the guard), say so.
  onTabClosed(tabId => {
    const wasRunning = isRunning(tabId)
    const root = entries.get(tabId)?.root ?? ''
    const asked = takeConfirmed(tabId)
    void closeSession(tabId)
    if (wasRunning && !asked) notice?.(i18n.t('console.closedNotice', { name: root.split(/[\\/]/).filter(Boolean).pop() ?? root }), 'info')
  })
  setTabLeaveGuard(tabId => Promise.resolve(askLeave ? askLeave(tabId) : true))
}

// ---- the guard: asked before a tab with a running console is closed, emptied or replaced ----

const confirmed = new Map<string, number>()
let askLeave: ((tabId: string) => Promise<boolean>) | null = null
function takeConfirmed(tabId: string): boolean {
  const at = confirmed.get(tabId)
  confirmed.delete(tabId)
  return at !== undefined && Date.now() - at < 10_000
}

/**
 * The Console host installs the dialog. Returns the guard's answer: true when nothing runs, the confirmation is switched
 * off or the user agreed; the tab's later close is then silent.
 */
export function setLeaveDialog(show: ((tabId: string) => Promise<boolean>) | null): void {
  askLeave = show && (async tabId => {
    if (!isRunning(tabId)) return true
    const ok = !needsConfirm('closeRunningTerminal', getSettings().confirmations) || (await show(tabId))
    if (ok) confirmed.set(tabId, Date.now())
    return ok
  })
}

/** Installs the toast sink and the subscriptions (once). Safe to call again. */
export function initConsoles(sink: (text: string, kind: 'info' | 'error') => void): void {
  notice = sink
  init()
}

/**
 * Ends every session left over from before this page loaded (a reload or a renderer crash keeps the Go side
 * running) and clears what the router buffered. Called once at startup; sessions only start after it finished.
 */
export function resetTerminalsAtStartup(): Promise<void> {
  init()
  // Whatever the router buffered before the old sessions are gone belongs to them: it is cleared only now,
  // and sessions start only after this resolved, so no event of a new session can be lost to the clear.
  ready = api.terminalCloseAll().catch(err => { console.error('terminalCloseAll failed', err) }).then(() => router.clear())
  return ready
}

// ---- terminals ----

function send(e: Entry, b64: string) {
  e.input = e.input.then(() => {
    if (!e.id || e.closed || e.status.phase !== 'running') return
    return api.terminalInput(e.id, b64)
  }).catch(err => { if (!e.closed) console.error('terminalInput failed', err) })
}

async function paste(e: Entry) {
  try {
    const text = await api.clipboardGetText()
    if (text) e.term.paste(text)
  } catch (err) { warn(i18n.t('console.clipboardFailed', { error: errorMessage(err) })) }
}

async function copy(e: Entry) {
  try { await api.clipboardSetText(e.term.getSelection()) } catch (err) { warn(i18n.t('console.clipboardFailed', { error: errorMessage(err) })) }
}

function createEntry(tabId: string, root: string): Entry {
  const term = new Terminal({
    scrollback: 5000,
    fontFamily: style.fontFamily,
    fontSize: style.fontSize,
    theme: themeOf(style.dark),
    allowProposedApi: false, // Ruling 9: no title or window reports, no links, no clipboard addon
    cursorBlink: true,
  })
  const fit = new FitAddon()
  term.loadAddon(fit)
  const e: Entry = {
    tabId, root, term, fit, id: null, status: { phase: 'starting', code: 0, error: '' }, acks: new AckBatcher(),
    host: null, opened: false, closed: false, input: Promise.resolve(), size: { cols: 0, rows: 0 }, tail: undefined,
  }
  term.onData(d => { for (const c of chunkString(d, 64 * 1024)) send(e, utf8ToBase64(c)) })
  term.onBinary(d => { for (const c of chunkString(d, 64 * 1024)) send(e, binaryToBase64(c)) })
  term.attachCustomKeyEventHandler(ev => {
    const name = keyName(ev)
    // On macOS Cmd counts as Ctrl in keyName; a real Control key stays the shell's.
    const macControl = IS_MAC && ev.ctrlKey && !ev.metaKey
    const action = consoleKeyAction(name, term.hasSelection(), IS_MAC, terminalAppKeys(effectiveGlobalHotkeys()))
    if (action === 'app') return false // xterm skips it and the event reaches the global shortcut handler
    if (ev.type !== 'keydown') return true
    if (action === 'terminal' || (macControl && (action === 'copy' || action === 'paste'))) return true
    ev.preventDefault()
    if (action === 'copy') void copy(e)
    else void paste(e)
    return false
  })
  return e
}

async function start(e: Entry, fallbackCols: number, fallbackRows: number): Promise<void> {
  await ready
  if (e.closed) return
  const dims = e.opened ? e.fit.proposeDimensions() : undefined
  const cols = dims?.cols ?? fallbackCols
  const rows = dims?.rows ?? fallbackRows
  let id: string
  try {
    id = (await api.terminalStart(e.root, cols, rows)).id
  } catch (err) {
    if (e.closed) return
    const error = errorMessage(err)
    e.term.write('\r\n\x1b[31m' + i18n.t('console.startFailed', { error }).replace(/\r?\n/g, '\r\n') + '\x1b[0m\r\n')
    setStatus(e, { phase: 'failed', error })
    return
  }
  if (e.closed) {
    api.terminalClose(id).catch(err => console.error('terminalClose failed', err))
    return
  }
  e.id = id
  e.size = { cols, rows }
  e.acks = new AckBatcher()
  setStatus(e, { phase: 'running', code: 0, error: '' })
  fitEntry(e) // the view may have been fitted while the shell was starting
  for (const item of router.set(id, e)) {
    if (item.kind === 'data') deliverData(e, item.bytes)
    else deliverExit(e, item.code)
  }
}

/** Creates the tab's terminal and starts its shell in `root` (once; calling it again while it runs does nothing). */
export function ensureSession(tabId: string, root: string, cols: number, rows: number): Promise<void> {
  init()
  if (entries.has(tabId)) return Promise.resolve()
  const e = createEntry(tabId, root)
  entries.set(tabId, e)
  emit()
  return start(e, cols, rows) // the terminal is registered synchronously: attach() may follow at once
}

/** Starts a new shell in a terminal whose process exited or never started. */
export async function restart(tabId: string, root: string): Promise<void> {
  const e = entries.get(tabId)
  if (!e) return ensureSession(tabId, root, 80, 24)
  if (e.status.phase === 'starting' || e.status.phase === 'running') return
  if (e.id) { // the ended session is still listed in Go until it is closed
    router.delete(e.id)
    await api.terminalClose(e.id).catch(err => console.error('terminalClose failed', err))
    e.id = null
  }
  e.root = root
  e.term.reset()
  setStatus(e, { phase: 'starting', code: 0, error: '' })
  return start(e, e.term.cols, e.term.rows)
}

/** Shows the tab's terminal in `host`. */
export function attach(tabId: string, host: HTMLElement): void {
  const e = entries.get(tabId)
  if (!e) return
  e.host = host
  if (!e.opened) { e.term.open(host); e.opened = true } else if (e.term.element && e.term.element.parentElement !== host) host.appendChild(e.term.element)
  fitEntry(e)
  e.term.focus()
}

/** Takes the terminal's element out of the view; the terminal and its shell keep running. */
export function detach(tabId: string): void {
  const e = entries.get(tabId)
  if (!e) return
  e.host = null
  e.term.element?.remove()
}

function fitEntry(e: Entry) {
  if (!e.opened || !e.host || e.host.clientWidth === 0 || e.host.clientHeight === 0) return
  try { e.fit.fit() } catch (err) { console.error('fit failed', err); return }
  const { cols, rows } = e.term
  if (e.id && e.status.phase === 'running' && (cols !== e.size.cols || rows !== e.size.rows)) {
    e.size = { cols, rows }
    api.terminalResize(e.id, cols, rows).catch(err => console.error('terminalResize failed', err))
  }
}

/** Fits the terminal to its view and tells the shell the new size. */
export function fitConsole(tabId: string): void {
  const e = entries.get(tabId)
  if (e) fitEntry(e)
}

/** Ends the tab's session and forgets its terminal. */
export async function closeSession(tabId: string): Promise<void> {
  const e = entries.get(tabId)
  if (!e) return
  entries.delete(tabId)
  e.closed = true
  window.clearTimeout(e.tail)
  const id = e.id
  e.term.element?.remove()
  e.term.dispose()
  emit()
  if (id) {
    router.delete(id)
    try { await api.terminalClose(id) } catch (err) { console.error('terminalClose failed', err) }
  }
}
