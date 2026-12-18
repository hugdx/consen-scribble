import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { Trans, useTranslation } from 'react-i18next'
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
import { tk } from '../../i18n'
import { useReportBusy, useReportDirty } from '../settings/settingsBusy'
import { reloadScripts } from './scriptStore'
import {
  SCRIPT_EVENTS, SCRIPT_VARIABLES, duplicateScript, envName, moveScript, newScript, scriptHotkeyProblem, scriptsChanged, validateScripts,
} from './scriptText'
import './scripts.css'

const MODIFIER_KEYS = ['Control', 'Shift', 'Alt', 'Meta']
type TextField = 'command' | 'arguments'

/** The safety warnings of shell mode, in the order of SHELL_WARNINGS (scriptText). */
const SHELL_WARNING_KEYS = [
  'scripts.warn.quote', 'scripts.warn.arithmetic', 'scripts.warn.varName', 'scripts.warn.reparse',
  'scripts.warn.batch', 'scripts.warn.dash', 'scripts.warn.windows',
] as const

/** Capture target: focused while waiting for the next key press; losing focus cancels. */
function Capture({ onBlur }: { onBlur: () => void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLSpanElement>(null)
  useEffect(() => { ref.current?.focus() }, [])
  return <span ref={ref} tabIndex={0} className="shortcuts-capture" onBlur={onBlur}>{t('scripts.capture')}</span>
}

function Help({ shell, windows }: { shell: boolean; windows: boolean }) {
  const { t } = useTranslation()
  const codes = (n: number) => Array.from({ length: n }, (_, i) => <code key={i} />)
  return (
    <div className="scripts-help">
      {shell ? <>
        <Text size={200}><Trans i18nKey="scripts.help.shell" components={codes(6)} /></Text>
        <Text size={200} weight="semibold">{t('scripts.help.staySafe')}</Text>
        <ul>{SHELL_WARNING_KEYS.map(k => <li key={k}>{t(k)}</li>)}</ul>
        {windows && <Text size={200}>{t('scripts.help.powershell')}</Text>}
      </> : <>
        <Text size={200}>{t('scripts.help.noShellNote')}</Text>
        <Text size={200}><Trans i18nKey="scripts.help.noShell" components={codes(6)} /></Text>
      </>}
    </div>
  )
}

/** Settings › Scripts: a master/detail editor of the user's scripts, saved as one list. */
export function ScriptsPage() {
  const { t } = useTranslation()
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

  if (saved === null) return <Spinner size="small" label={t('scripts.loading')} />

  const eventLocked = !!sel && sel.event !== ''
  const eventLabel = (id: string) => { const e = SCRIPT_EVENTS.find(x => x.id === id); return e ? tk('scripts.events.' + e.id, e.label) : t('common.none') }
  return (
    <div className="scripts-page">
      <Text as="h3" weight="semibold" size={400} block>{t('scripts.title')}</Text>
      {readOnly && <Text className="settings-error" size={200}>{t('scripts.readOnly')}</Text>}
      {loadError && <Text className="settings-error" size={200}>{loadError}</Text>}
      <div className="scripts-cols">
        <div className="scripts-list">
          <div className="scripts-toolbar">
            <Button size="small" appearance="subtle" icon={<AddRegular />} disabled={locked || busy} onClick={add}>{t('scripts.add')}</Button>
            <Button size="small" appearance="subtle" icon={<CopyRegular />} disabled={locked || busy || !sel} onClick={duplicate}>{t('scripts.duplicate')}</Button>
            <Button size="small" appearance="subtle" icon={<DeleteRegular />} disabled={locked || busy || !sel} onClick={() => setConfirmDelete(true)}>{t('scripts.delete')}</Button>
            <Button size="small" appearance="subtle" icon={<ArrowUpRegular />} aria-label={t('scripts.moveUp')} disabled={locked || busy || idx <= 0}
                    onClick={() => setDraft(moveScript(draft, idx, -1))} />
            <Button size="small" appearance="subtle" icon={<ArrowDownRegular />} aria-label={t('scripts.moveDown')} disabled={locked || busy || idx < 0 || idx >= draft.length - 1}
                    onClick={() => setDraft(moveScript(draft, idx, 1))} />
          </div>
          <div className="scripts-items" role="listbox" aria-label={t('scripts.title')}>
            {draft.length === 0 && <Text size={200} className="muted" block style={{ padding: 8 }}>{t('scripts.none')}</Text>}
            {draft.map(s => (
              <button key={s.id} type="button" role="option" aria-selected={s.id === selId} disabled={busy}
                      className={`scripts-item${s.id === selId ? ' selected' : ''}${s.enabled ? '' : ' off'}`}
                      onClick={() => { setSelId(s.id); setCapturing(false); setHotkeyError('') }}>{s.name || t('scripts.noName')}</button>
            ))}
          </div>
        </div>
        {sel && (
          <fieldset className="scripts-form" disabled={locked || busy} style={{ border: 0, padding: 0, margin: 0 }}>
            <Field label={t('scripts.name')}><Input value={sel.name} onChange={(_, d) => patch({ name: d.value })} /></Field>
            <Switch label={t('scripts.enabled')} checked={sel.enabled} onChange={(_, d) => patch({ enabled: d.checked })} />
            <Switch label={t('scripts.shell')} checked={sel.shell} onChange={(_, d) => patch({ shell: d.checked })} />
            {sel.shell
              ? <>
                <Field label={t('scripts.script')} hint={windows ? t('scripts.hintWindows') : t('scripts.hintUnix')}>
                  <Textarea className="scripts-mono" rows={5} resize="vertical" value={sel.command} onChange={(_, d) => patch({ command: d.value })}
                            ref={el => { inputs.current.command = el }} onSelect={track('command')} onBlur={track('command')} />
                </Field>
              </>
              : <>
                <Field label={t('scripts.command')}>
                  <Input className="scripts-mono" value={sel.command} onChange={(_, d) => patch({ command: d.value })}
                         ref={el => { inputs.current.command = el }} onSelect={track('command')} onBlur={track('command')} />
                </Field>
                <Field label={t('scripts.arguments')} hint={t('scripts.argumentsHint')}>
                  <Input className="scripts-mono" value={sel.arguments} onChange={(_, d) => patch({ arguments: d.value })}
                         ref={el => { inputs.current.arguments = el }} onSelect={track('arguments')} onBlur={track('arguments')} />
                </Field>
              </>}
            <div>
              <Text size={200} block>{sel.shell ? t('scripts.variablesEnv') : t('scripts.variables')}</Text>
              <div className="scripts-vars">
                {SCRIPT_VARIABLES.map(v => (
                  <button key={v.name} type="button" className="scripts-var" title={`${tk('scripts.vars.' + v.name, v.help)}${sel.shell ? ` (${envName(v.name)})` : ''}`}
                          onMouseDown={e => e.preventDefault()} onClick={() => insertVariable(v.name)}>{sel.shell ? envName(v.name) : `{${v.name}}`}</button>
                ))}
              </div>
            </div>
            <Help shell={sel.shell} windows={windows} />
            <Field label={t('scripts.event')}>
              <Dropdown value={eventLabel(sel.event)} selectedOptions={[sel.event]}
                        onOptionSelect={(_, d) => patch({ event: d.optionValue ?? '' })}>
                <Option value="" text={t('common.none')}>{t('common.none')}</Option>
                {SCRIPT_EVENTS.map(e => <Option key={e.id} value={e.id} text={eventLabel(e.id)}>{eventLabel(e.id)}</Option>)}
              </Dropdown>
            </Field>
            <Field label={t('scripts.mode')} hint={eventLocked ? t('scripts.modeHint') : undefined}>
              <Dropdown value={sel.mode === 'progress' ? t('scripts.modeProgress') : t('scripts.modeBackground')} selectedOptions={[sel.mode]} disabled={eventLocked}
                        onOptionSelect={(_, d) => patch({ mode: d.optionValue === 'progress' ? 'progress' : 'background' })}>
                <Option value="progress">{t('scripts.modeProgress')}</Option>
                <Option value="background">{t('scripts.modeBackground')}</Option>
              </Dropdown>
            </Field>
            <Checkbox label={t('scripts.inMenu')} checked={sel.inMenu} onChange={(_, d) => patch({ inMenu: !!d.checked })} />
            <Checkbox label={t('scripts.inGrid')} checked={sel.inGrid} onChange={(_, d) => patch({ inGrid: !!d.checked })} />
            <Checkbox label={t('scripts.confirm')} checked={sel.confirm} onChange={(_, d) => patch({ confirm: !!d.checked })} />
            <Field label={t('scripts.hotkey')} validationMessage={hotkeyError || undefined}>
              <div className="settings-field" onKeyDown={onCaptureKey}>
                {capturing
                  ? <Capture onBlur={() => setCapturing(false)} />
                  : sel.hotkey === '' ? <span className="shortcuts-none">{t('common.none')}</span> : <kbd>{sel.hotkey}</kbd>}
                <Button size="small" appearance="subtle" onClick={() => { setHotkeyError(''); setCapturing(true) }}>{t('scripts.change')}</Button>
                <Button size="small" appearance="subtle" disabled={sel.hotkey === ''} onClick={() => { setHotkeyError(''); patch({ hotkey: '' }) }}>{t('scripts.clear')}</Button>
              </div>
            </Field>
          </fieldset>
        )}
      </div>
      {error && <Text className="settings-error" role="alert">{error}</Text>}
      <div className="scripts-actions">
        <Button appearance="primary" disabled={locked || busy || !dirty} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : t('common.save')}</Button>
        <Button disabled={busy || !dirty} onClick={() => { setDraft(saved); setError(''); setSelId(saved.some(s => s.id === selId) ? selId : saved[0]?.id ?? '') }}>{t('scripts.revert')}</Button>
        {dirty && <Text size={200} className="muted">{t('scripts.unsaved')}</Text>}
      </div>
      {confirmDelete && sel && (
        <ConfirmDialog title={t('scripts.deleteTitle')} text={t('scripts.deleteText', { name: sel.name })} okLabel={t('scripts.deleteOk')} danger onOk={remove} onClose={() => setConfirmDelete(false)} />
      )}
    </div>
  )
}
