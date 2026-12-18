import { useEffect, useRef, useState } from 'react'
import { Button, Field, Select, Spinner, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../../api'
import type { SetupIssue } from '../../../api/types'
import { ConfirmDialog } from '../../history/FileTreeDialogs'
import { DEFAULT_SETTINGS, REPO_KEYS, clearRepoSettings, setGlobalSettings, useSettingsLayers } from '../../../state/settings'
import { useSettingField } from '../useSettingField'

/** Settings › Advanced: the startup setup check, where the settings live, and a full reset. */
export function AdvancedPage() {
  const { t } = useTranslation()
  const { path, repoPath } = useSettingsLayers()
  const startup = useSettingField('checkSetupAtStartup', 'global')
  const mergeEditor = useSettingField('mergeEditor', 'global')
  const [issues, setIssues] = useState<SetupIssue[] | null>(null)
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')
  const [confirmReset, setConfirmReset] = useState(false)
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  const check = async () => {
    setChecking(true)
    setError('')
    try {
      const r = await api.checkSetup()
      if (alive.current) setIssues(r)
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      if (alive.current) setChecking(false)
    }
  }

  return <>
    <Text as="h3" weight="semibold" size={400} block>Git setup</Text>
    <div className="settings-field">
      <Switch label="Check git setup at startup" checked={startup.value} onChange={(_, d) => startup.set(d.checked)} />
    </div>
    <div className="settings-field">
      <Button disabled={checking} onClick={() => void check()}>{checking ? <Spinner size="extra-tiny" /> : 'Check now'}</Button>
    </div>
    {error && <Text className="settings-error" block>{error}</Text>}
    {issues && (issues.length === 0
      ? <Text block>No problems found.</Text>
      : <ul className="settings-issues">
          {issues.map(i => <li key={i.id}><b>{i.severity}</b>: {i.message}</li>)}
        </ul>)}

    <div className="settings-field">
      <Field label={t('settings.advanced.mergeEditor')} hint={t('settings.advanced.mergeEditorHint')}>
        <Select value={mergeEditor.value} onChange={(_, d) => mergeEditor.set(d.value === 'mergetool' ? 'mergetool' : 'builtin')}>
          <option value="builtin">{t('settings.advanced.mergeEditorBuiltin')}</option>
          <option value="mergetool">{t('settings.advanced.mergeEditorTool')}</option>
        </Select>
      </Field>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Where settings are stored</Text>
    <Text block className="settings-path">Settings file: {path || '(unknown)'}</Text>
    <Text block className="settings-path">This repository: {repoPath || '(none)'}</Text>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Reset</Text>
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => setConfirmReset(true)}>Reset all settings…</Button>
    </div>
    {confirmReset && (
      <ConfirmDialog danger title="Reset all settings" okLabel="Reset"
        text={'Every setting returns to its default: appearance, shortcuts, confirmations and the overrides of the open repository.\nGit configuration is not changed.'}
        onOk={() => { setGlobalSettings(DEFAULT_SETTINGS); clearRepoSettings(REPO_KEYS) }}
        onClose={() => setConfirmReset(false)} />
    )}
  </>
}
