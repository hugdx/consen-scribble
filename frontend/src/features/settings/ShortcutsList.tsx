import { useEffect, useRef, useState } from 'react'
import type { KeyboardEvent } from 'react'
import { Button, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { tk } from '../../i18n'
import { GLOBAL_HOTKEYS, LOCAL_HOTKEYS, keyName } from '../../state/hotkeys'
import { assignHotkey, effectiveHotkeys, hotkeyOwner, validateHotkey } from '../../state/hotkeyModel'
import { setSettings, useSettings, useSettingsLayers } from '../../state/settings'
import { api, errorMessage } from '../../api'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { reloadScripts, useScripts } from '../scripts/scriptStore'
import { slug } from './slug'
import './settings.css'

const isMac = /Mac/i.test(navigator.platform)
const show = (k: string) => (isMac ? k.replace(/Ctrl\+/g, '⌘').replace(/Alt\+/g, '⌥').replace(/Shift\+/g, '⇧') : k)
const MODIFIER_KEYS = ['Control', 'Shift', 'Alt', 'Meta']

/** Capture target: focused while waiting for the next key press; losing focus cancels. */
function Capture({ onBlur }: { onBlur: () => void }) {
  const { t } = useTranslation()
  const ref = useRef<HTMLSpanElement>(null)
  useEffect(() => { ref.current?.focus() }, [])
  return <span ref={ref} tabIndex={0} className="shortcuts-capture" onBlur={onBlur}>{t('settings.shortcuts.capture')}</span>
}

/** All keyboard shortcuts, grouped. The global ones can be changed, cleared and reset. */
export function ShortcutsList() {
  const { t } = useTranslation()
  const s = useSettings()
  const [capturing, setCapturing] = useState<string | null>(null)
  const [error, setError] = useState<{ id: string; text: string } | null>(null)
  const [conflict, setConflict] = useState<{ id: string; keys: string; owner: { id: string; label: string } } | null>(null)
  const { readOnly } = useSettingsLayers()
  const scripts = useScripts()
  const scriptKeys = scripts.filter(x => x.hotkey !== '').map(x => ({ id: x.id, name: x.name, hotkey: x.hotkey }))
  const effective = effectiveHotkeys(GLOBAL_HOTKEYS, s.hotkeys)

  /** Applies keys to id; an owner of the same keys (a global shortcut or a script) asks first. */
  const apply = (id: string, keys: string) => {
    setError(null)
    if (keys !== '') {
      const bad = validateHotkey(keys)
      if (bad) { setError({ id, text: bad }); return }
      const owner = hotkeyOwner(keys, id, effective, scriptKeys)
      if (owner) { setConflict({ id, keys, owner }); return }
    }
    setSettings({ hotkeys: assignHotkey(s.hotkeys, GLOBAL_HOTKEYS, id, keys) })
  }

  /** Reassign: a script owner loses its hotkey (saved, scripts reloaded) before the keys are assigned. */
  const reassign = async (c: { id: string; keys: string; owner: { id: string; label: string } }) => {
    if (c.owner.id.startsWith('script:')) {
      // The new assignment could not be saved either, so the script keeps its shortcut. A later failure of
      // the global save after the scripts were saved is accepted: setSettings only fails on a read-only layer.
      if (readOnly) { setError({ id: c.id, text: t('settings.shortcuts.readOnly') }); return }
      const sid = c.owner.id.slice('script:'.length)
      try {
        await api.saveScripts(scripts.map(x => (x.id === sid ? { ...x, hotkey: '' } : x)))
        const reloadError = await reloadScripts()
        if (reloadError) { setError({ id: c.id, text: reloadError }); return }
      } catch (e) { setError({ id: c.id, text: errorMessage(e) }); return }
    }
    setSettings({ hotkeys: assignHotkey(s.hotkeys, GLOBAL_HOTKEYS, c.id, c.keys) })
  }

  const onCaptureKey = (e: KeyboardEvent) => {
    if (capturing === null) return
    if (MODIFIER_KEYS.includes(e.key)) { e.preventDefault(); return }
    e.preventDefault(); e.stopPropagation()
    const id = capturing
    if (e.key === 'Escape' && !e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey) { setCapturing(null); return }
    setCapturing(null)
    apply(id, keyName(e))
  }

  const groups = new Map<string, typeof effective>()
  for (const h of effective) {
    if (!groups.has(h.group)) groups.set(h.group, [])
    groups.get(h.group)!.push(h)
  }
  /** A global shortcut is named in the current language; a script keeps its own name. */
  const ownerLabel = (o: { id: string; label: string }) => (GLOBAL_HOTKEYS.some(h => h.id === o.id) ? tk('hotkeys.' + o.id, o.label) : o.label)
  const defaultKeys = (id: string) => GLOBAL_HOTKEYS.find(h => h.id === id)!.keys

  return (
    <div>
      <div className="shortcuts">
        {[...groups].map(([g, items]) => (
          <section key={g} className="shortcuts-group">
            <h4>{tk('hotkeys.groups.' + slug(g), g)}</h4>
            <table><tbody>
              {items.map(h => {
                const fixed = h.id === 'refresh'
                const changed = h.keys !== defaultKeys(h.id)
                return (
                  <tr key={h.id} onKeyDown={onCaptureKey}>
                    <td className="shortcuts-keys">
                      {capturing === h.id
                        ? <Capture onBlur={() => setCapturing(null)} />
                        : h.keys === '' ? <span className="shortcuts-none">{t('common.none')}</span> : <kbd>{show(h.keys)}</kbd>}
                    </td>
                    <td>
                      {tk('hotkeys.' + h.id, h.label)}
                      {error?.id === h.id && <div className="shortcuts-error" role="alert">{error.text}</div>}
                    </td>
                    <td className="shortcuts-actions">
                      {!fixed && <>
                        <Button size="small" appearance="subtle" onClick={() => { setError(null); setCapturing(h.id) }}>{t('settings.shortcuts.change')}</Button>
                        <Button size="small" appearance="subtle" disabled={h.keys === ''} onClick={() => apply(h.id, '')}>{t('settings.shortcuts.clear')}</Button>
                        <Button size="small" appearance="subtle" disabled={!changed} onClick={() => apply(h.id, defaultKeys(h.id))}>{t('settings.shortcuts.reset')}</Button>
                      </>}
                    </td>
                  </tr>
                )
              })}
            </tbody></table>
          </section>
        ))}
      </div>
      <div style={{ margin: '4px 0 18px' }}>
        <Button disabled={Object.keys(s.hotkeys).length === 0} onClick={() => { setError(null); setSettings({ hotkeys: {} }) }}>{t('settings.shortcuts.resetAll')}</Button>
      </div>
      <Text weight="semibold" block>{t('settings.shortcuts.localTitle')}</Text>
      <div className="shortcuts" style={{ marginTop: 8 }}>
        {LOCAL_HOTKEYS.map(g => (
          <section key={g.group} className="shortcuts-group">
            <h4>{tk('hotkeys.groups.' + slug(g.group), g.group)}</h4>
            <table><tbody>
              {g.items.map(([k, label]) => (
                <tr key={k + label}><td className="shortcuts-keys">{k.split(' / ').map((x, i) => <span key={i}>{i > 0 && ' / '}<kbd>{show(x)}</kbd></span>)}</td><td>{tk('hotkeys.local.' + slug(label), label)}</td></tr>
              ))}
            </tbody></table>
          </section>
        ))}
      </div>
      {conflict && (
        <ConfirmDialog title={t('settings.shortcuts.reassignTitle')} okLabel={t('settings.shortcuts.reassignOk')}
          text={t('settings.shortcuts.reassignText', { keys: conflict.keys, owner: ownerLabel(conflict.owner) })}
          onOk={() => void reassign(conflict)}
          onClose={() => setConflict(null)} />
      )}
    </div>
  )
}
