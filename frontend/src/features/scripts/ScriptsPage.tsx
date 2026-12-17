import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { Button, Checkbox, Dropdown, Field, Input, Option, Spinner, Switch, Text, Textarea } from '@fluentui/react-components'
import { AddRegular, ArrowDownRegular, ArrowUpRegular, CopyRegular, DeleteRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import type { Script } from '../../api/types'
import { GLOBAL_HOTKEYS, effectiveHotkeys } from '../../state/hotkeyModel'
import { keyName } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
import { useSettings, useSettingsLayers } from '../../state/settings'
import { useAppInfo } from '../about/AboutDialog'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { useReportBusy, useReportDirty } from '../settings/settingsBusy'
import { reloadScripts } from './scriptStore'
import {
  NO_SHELL_NOTE, SCRIPT_EVENTS, SCRIPT_VARIABLES, SHELL_WARNINGS, duplicateScript, envName, moveScript, newScript, scriptHotkeyProblem, scriptsChanged, validateScripts,
} from './scriptText'
import './scripts.css'

const MODIFIER_KEYS = ['Control', 'Shift', 'Alt', 'Meta']
type TextField = 'command' | 'arguments'

/** Capture target: focused while waiting for the next key press; losing focus cancels. */
function Capture({ onBlur }: { onBlur: () => void }) {
  const ref = useRef<HTMLSpanElement>(null)
  useEffect(() => { ref.current?.focus() }, [])
  return <span ref={ref} tabIndex={0} className="shortcuts-capture" onBlur={onBlur}>Press a key… (Esc cancels)</span>
}

function Help({ shell, windows }: { shell: boolean; windows: boolean }) {
  return (
    <div className="scripts-help">
      {shell ? <>
        <Text size={200}>
          Shell scripts get the values in environment variables, never inside the script text; {'{Name}'} placeholders are refused.
          For a variable such as sMessage the script gets <code>CONSEN_SMESSAGE</code> (several values are joined by newlines),
          <code> CONSEN_SMESSAGE_COUNT</code> and <code>CONSEN_SMESSAGE_1</code> … <code>_n</code>.
          Write <code>"$CONSEN_SMESSAGE"</code> (sh) or <code>$env:CONSEN_SMESSAGE</code> (PowerShell).
        </Text>
        <Text size={200} weight="semibold">Stay safe:</Text>
        <ul>{SHELL_WARNINGS.map(w => <li key={w}>{w}</li>)}</ul>
        {windows && <Text size={200}>Windows PowerShell 5.1 also refuses a value with a double quote or a trailing backslash; PowerShell 7.3+ does not.</Text>}
      </> : <>
        <Text size={200}>{NO_SHELL_NOTE}</Text>
        <Text size={200}>
          The command is started directly (no shell). Write {'{Name}'} in the command or the arguments. In the arguments a placeholder that
          stands alone, such as {'{sHashes}'}, becomes one argument per value; elsewhere the values are joined by spaces. Values are not split or quoted, but a program that parses
          an argument as code (<code>sh -c</code>, <code>cmd /c</code>, <code>powershell -Command</code>, <code>python -c</code>, <code>eval</code>…)
          still evaluates them; for those use "Run through shell" and <code>"$CONSEN_X"</code>. Environment variables are not set in this mode.
          On Windows, .bat and .cmd files need "Run through shell".
        </Text>
      </>}
    </div>
  )
}

/** Settings › Scripts: a master/detail editor of the user's scripts, saved as one list. */
export function ScriptsPage() {
  const { readOnly } = useSettingsLayers()
  const hotkeyOverrides = useSettings().hotkeys
  const { notify } = useRepo()
  const info = useAppInfo()
  const windows = !!info?.platform.startsWith('windows/')
  const [saved, setSaved] = useState<Script[] | null>(null)
  const [draft, setDraft] = useState<Script[]>([])
  const [loadError, setLoadError] = useState('')
  const [selId, setSelId] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [capturing, setCapturing] = useState(false)
  const [hotkeyError, setHotkeyError] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const alive = useRef(true)
  const cursor = useRef<{ field: TextField; start: number; end: number }>({ field: 'command', start: 0, end: 0 })
  const inputs = useRef<Record<TextField, HTMLInputElement | HTMLTextAreaElement | null>>({ command: null, arguments: null })

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => {
    api.getScripts().then(list => {
      if (!alive.current) return
      setSaved(list); setDraft(list); setSelId(list[0]?.id ?? '')
    }).catch(e => { if (alive.current) { setLoadError(errorMessage(e)); setSaved([]) } })
  }, [])

  const locked = readOnly || loadError !== ''
  const dirty = saved !== null && scriptsChanged(saved, draft)
  useReportBusy(busy)
  useReportDirty(dirty)

  const sel = draft.find(s => s.id === selId)
  const idx = draft.findIndex(s => s.id === selId)
  const patch = (p: Partial<Script>) => setDraft(d => d.map(s => (s.id === selId ? { ...s, ...p } : s)))

  const add = () => { const s = newScript(draft); setDraft([...draft, s]); setSelId(s.id) }
  const duplicate = () => { if (!sel) return; const s = duplicateScript(sel, draft); setDraft([...draft.slice(0, idx + 1), s, ...draft.slice(idx + 1)]); setSelId(s.id) }
  const remove = () => {
    const next = draft.filter(s => s.id !== selId)
    setDraft(next); setSelId(next[Math.min(idx, next.length - 1)]?.id ?? '')
  }

  const save = async () => {
    setError('')
    const bad = validateScripts(draft, effectiveHotkeys(GLOBAL_HOTKEYS, hotkeyOverrides))
    if (bad) { setError(bad); return }
    setBusy(true)
    try {
      await api.saveScripts(draft)
      const reloadError = await reloadScripts()
      if (reloadError) notify(reloadError, 'error')
      if (alive.current) setSaved(draft)
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      if (alive.current) setBusy(false)
    }
  }

  const insertVariable = (name: string) => {
    if (!sel) return
    const shell = sel.shell
    const field: TextField = shell ? 'command' : cursor.current.field
    const e = envName(name)
    const text = shell ? (windows ? `$env:${e}` : `"$${e}"`) : `{${name}}`
    const cur = sel[field]
    const at = cursor.current.field === field ? Math.min(cursor.current.start, cur.length) : cur.length
    const end = cursor.current.field === field ? Math.min(cursor.current.end, cur.length) : cur.length
    patch({ [field]: cur.slice(0, at) + text + cur.slice(end) })
    const pos = at + text.length
    cursor.current = { field, start: pos, end: pos }
    setTimeout(() => { const el = inputs.current[field]; el?.focus(); el?.setSelectionRange(pos, pos) }, 0)
  }
  const track = (field: TextField) => (e: { currentTarget: HTMLInputElement | HTMLTextAreaElement }) => {
    cursor.current = { field, start: e.currentTarget.selectionStart ?? 0, end: e.currentTarget.selectionEnd ?? 0 }
  }

  const onCaptureKey = (e: KeyboardEvent) => {
    if (!capturing) return
    if (MODIFIER_KEYS.includes(e.key)) { e.preventDefault(); return }
    e.preventDefault(); e.stopPropagation()
    setCapturing(false)
    if (e.key === 'Escape' && !e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey) return
    const keys = keyName(e)
    const bad = scriptHotkeyProblem(keys, selId, draft, effectiveHotkeys(GLOBAL_HOTKEYS, hotkeyOverrides))
    if (bad) { setHotkeyError(bad); return }
    setHotkeyError('')
    patch({ hotkey: keys })
  }

  if (saved === null) return <Spinner size="small" label="Loading scripts…" />

  const eventLocked = !!sel && sel.event !== ''
  return (
    <div className="scripts-page">
      <Text as="h3" weight="semibold" size={400} block>Scripts</Text>
      {readOnly && <Text className="settings-error" size={200}>The settings file was written by a newer version of the app, or could not be loaded: scripts cannot be changed.</Text>}
      {loadError && <Text className="settings-error" size={200}>{loadError}</Text>}
      <div className="scripts-cols">
        <div className="scripts-list">
          <div className="scripts-toolbar">
            <Button size="small" appearance="subtle" icon={<AddRegular />} disabled={locked || busy} onClick={add}>Add</Button>
            <Button size="small" appearance="subtle" icon={<CopyRegular />} disabled={locked || busy || !sel} onClick={duplicate}>Duplicate</Button>
            <Button size="small" appearance="subtle" icon={<DeleteRegular />} disabled={locked || busy || !sel} onClick={() => setConfirmDelete(true)}>Delete</Button>
            <Button size="small" appearance="subtle" icon={<ArrowUpRegular />} aria-label="Move up" disabled={locked || busy || idx <= 0}
                    onClick={() => setDraft(moveScript(draft, idx, -1))} />
            <Button size="small" appearance="subtle" icon={<ArrowDownRegular />} aria-label="Move down" disabled={locked || busy || idx < 0 || idx >= draft.length - 1}
                    onClick={() => setDraft(moveScript(draft, idx, 1))} />
          </div>
          <div className="scripts-items" role="listbox" aria-label="Scripts">
            {draft.length === 0 && <Text size={200} className="muted" block style={{ padding: 8 }}>No scripts yet</Text>}
            {draft.map(s => (
              <button key={s.id} type="button" role="option" aria-selected={s.id === selId} disabled={busy}
                      className={`scripts-item${s.id === selId ? ' selected' : ''}${s.enabled ? '' : ' off'}`}
                      onClick={() => { setSelId(s.id); setCapturing(false); setHotkeyError('') }}>{s.name || '(no name)'}</button>
            ))}
          </div>
        </div>
        {sel && (
          <fieldset className="scripts-form" disabled={locked || busy} style={{ border: 0, padding: 0, margin: 0 }}>
            <Field label="Name"><Input value={sel.name} onChange={(_, d) => patch({ name: d.value })} /></Field>
            <Switch label="Enabled" checked={sel.enabled} onChange={(_, d) => patch({ enabled: d.checked })} />
            <Switch label="Run through shell" checked={sel.shell} onChange={(_, d) => patch({ shell: d.checked })} />
            {sel.shell
              ? <>
                <Field label="Script" hint={windows ? 'Runs in Windows PowerShell; variables are passed as environment variables.' : 'Runs with /bin/sh -c; variables are passed as environment variables.'}>
                  <Textarea className="scripts-mono" rows={5} resize="vertical" value={sel.command} onChange={(_, d) => patch({ command: d.value })}
                            ref={el => { inputs.current.command = el }} onSelect={track('command')} onBlur={track('command')} />
                </Field>
              </>
              : <>
                <Field label="Command">
                  <Input className="scripts-mono" value={sel.command} onChange={(_, d) => patch({ command: d.value })}
                         ref={el => { inputs.current.command = el }} onSelect={track('command')} onBlur={track('command')} />
                </Field>
                <Field label="Arguments" hint="Quotes group words; variables stay one argument each.">
                  <Input className="scripts-mono" value={sel.arguments} onChange={(_, d) => patch({ arguments: d.value })}
                         ref={el => { inputs.current.arguments = el }} onSelect={track('arguments')} onBlur={track('arguments')} />
                </Field>
              </>}
            <div>
              <Text size={200} block>Variables (click to insert{sel.shell ? ' its environment variable' : ''})</Text>
              <div className="scripts-vars">
                {SCRIPT_VARIABLES.map(v => (
                  <button key={v.name} type="button" className="scripts-var" title={`${v.help}${sel.shell ? ` (${envName(v.name)})` : ''}`}
                          onMouseDown={e => e.preventDefault()} onClick={() => insertVariable(v.name)}>{sel.shell ? envName(v.name) : `{${v.name}}`}</button>
                ))}
              </div>
            </div>
            <Help shell={sel.shell} windows={windows} />
            <Field label="Run on event">
              <Dropdown value={SCRIPT_EVENTS.find(e => e.id === sel.event)?.label ?? '(none)'} selectedOptions={[sel.event]}
                        onOptionSelect={(_, d) => patch({ event: d.optionValue ?? '' })}>
                <Option value="" text="(none)">(none)</Option>
                {SCRIPT_EVENTS.map(e => <Option key={e.id} value={e.id} text={e.label}>{e.label}</Option>)}
              </Dropdown>
            </Field>
            <Field label="Run" hint={eventLocked ? 'Event scripts run before the operation, or in the background after it.' : undefined}>
              <Dropdown value={sel.mode === 'progress' ? 'With a progress window' : 'In the background'} selectedOptions={[sel.mode]} disabled={eventLocked}
                        onOptionSelect={(_, d) => patch({ mode: d.optionValue === 'progress' ? 'progress' : 'background' })}>
                <Option value="progress">With a progress window</Option>
                <Option value="background">In the background</Option>
              </Dropdown>
            </Field>
            <Checkbox label="Show in the Scripts menu" checked={sel.inMenu} onChange={(_, d) => patch({ inMenu: !!d.checked })} />
            <Checkbox label="Show in the commit list menu" checked={sel.inGrid} onChange={(_, d) => patch({ inGrid: !!d.checked })} />
            <Checkbox label="Ask before running" checked={sel.confirm} onChange={(_, d) => patch({ confirm: !!d.checked })} />
            <Field label="Hotkey" validationMessage={hotkeyError || undefined}>
              <div className="settings-field" onKeyDown={onCaptureKey}>
                {capturing
                  ? <Capture onBlur={() => setCapturing(false)} />
                  : sel.hotkey === '' ? <span className="shortcuts-none">(none)</span> : <kbd>{sel.hotkey}</kbd>}
                <Button size="small" appearance="subtle" onClick={() => { setHotkeyError(''); setCapturing(true) }}>Change…</Button>
                <Button size="small" appearance="subtle" disabled={sel.hotkey === ''} onClick={() => { setHotkeyError(''); patch({ hotkey: '' }) }}>Clear</Button>
              </div>
            </Field>
          </fieldset>
        )}
      </div>
      {error && <Text className="settings-error" role="alert">{error}</Text>}
      <div className="scripts-actions">
        <Button appearance="primary" disabled={locked || busy || !dirty} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : 'Save'}</Button>
        <Button disabled={busy || !dirty} onClick={() => { setDraft(saved); setError(''); setSelId(saved.some(s => s.id === selId) ? selId : saved[0]?.id ?? '') }}>Revert</Button>
        {dirty && <Text size={200} className="muted">Unsaved changes</Text>}
      </div>
      {confirmDelete && sel && (
        <ConfirmDialog title="Delete script" text={`Delete "${sel.name}"?`} okLabel="Delete" danger onOk={remove} onClose={() => setConfirmDelete(false)} />
      )}
    </div>
  )
}
