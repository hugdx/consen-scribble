import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Input, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../../api'
import type { TerminalPrefs } from '../../../api/types'
import { useSettingsLayers } from '../../../state/settings'
import { useReportBusy, useReportDirty } from '../settingsBusy'

const toLines = (args: string[]) => args.join('\n')
const fromLines = (text: string) => text.split('\n').map(l => l.replace(/\r$/, '')).filter(l => l !== '')

/** Settings › Console: the shell the Console tab starts, and its arguments. */
export function ConsolePage() {
  const { t } = useTranslation()
  const { readOnly } = useSettingsLayers()
  const [saved, setSaved] = useState<TerminalPrefs | null>(null)
  const [shell, setShell] = useState('')
  const [args, setArgs] = useState('')
  const [defaultShell, setDefaultShell] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const alive = useRef(true)
  const saving = useRef(false)
  useReportBusy(busy)

  useEffect(() => {
    alive.current = true
    api.getTerminalSettings().then(p => {
      if (!alive.current) return
      setSaved(p); setShell(p.shell); setArgs(toLines(p.args))
    }).catch(e => { if (alive.current) setError(errorMessage(e)) })
    api.terminalDefaultShell().then(s => { if (alive.current) setDefaultShell(s) })
      .catch(e => { if (alive.current) setError(errorMessage(e)) })
    return () => { alive.current = false }
  }, [])

  const locked = busy || saved === null || readOnly
  const dirty = saved !== null && (shell !== saved.shell || JSON.stringify(fromLines(args)) !== JSON.stringify(saved.args))
  useReportDirty(dirty)

  const browse = async () => {
    try {
      const picked = await api.pickFile(t('settings.console.pickShell'), '')
      if (picked && alive.current) setShell(picked)
    } catch (e) { if (alive.current) setError(errorMessage(e)) }
  }

  const save = async () => {
    if (busy || saved === null || readOnly || saving.current) return
    saving.current = true
    setBusy(true); setError('')
    try {
      const latest = await api.getTerminalSettings() // never write over a section changed elsewhere
      const next = { ...latest, shell: shell.trim(), args: fromLines(args) }
      await api.saveTerminalSettings(next)
      if (alive.current) { setSaved(next); setShell(next.shell); setArgs(toLines(next.args)) }
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }

  return <>
    {readOnly && <Text className="settings-error" size={200} block>{t('settings.console.readOnly')}</Text>}
    <Text as="h3" weight="semibold" size={400} block>{t('settings.console.title')}</Text>
    <Field label={t('settings.console.shell')} hint={t('settings.console.shellHint', { shell: defaultShell })}>
      <div className="settings-row">
        <Input value={shell} disabled={locked} onChange={(_, d) => setShell(d.value)} style={{ flex: 1 }} />
        <Button disabled={locked} onClick={() => void browse()}>{t('common.browse')}</Button>
      </div>
    </Field>
    <Field label={t('settings.console.args')} hint={t('settings.console.argsHint')}>
      <Textarea value={args} rows={4} resize="vertical" disabled={locked} onChange={(_, d) => setArgs(d.value)} />
    </Field>
    {error && <Text className="settings-error" role="alert" block>{error}</Text>}
    <div className="settings-row">
      <Button appearance="primary" disabled={locked || !dirty} onClick={() => void save()}>{t('common.save')}</Button>
    </div>
    <Text size={200} className="muted" block>{t('settings.console.note')}</Text>
  </>
}
