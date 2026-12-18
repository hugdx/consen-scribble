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
    <Text as="h3" weight="semibold" size={400} block>{t('settings.advanced.gitSetup')}</Text>
    <div className="settings-field">
      <Switch label={t('settings.advanced.checkAtStartup')} checked={startup.value} onChange={(_, d) => startup.set(d.checked)} />
    </div>
    <div className="settings-field">
      <Button disabled={checking} onClick={() => void check()}>{checking ? <Spinner size="extra-tiny" /> : t('settings.advanced.checkNow')}</Button>
    </div>
    {error && <Text className="settings-error" block>{error}</Text>}
    {issues && (issues.length === 0
      ? <Text block>{t('settings.advanced.noProblems')}</Text>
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

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.advanced.whereStored')}</Text>
    <Text block className="settings-path">{t('settings.advanced.settingsFile', { path: path || t('settings.advanced.unknown') })}</Text>
    <Text block className="settings-path">{t('settings.advanced.thisRepo', { path: repoPath || t('common.none') })}</Text>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.advanced.reset')}</Text>
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => setConfirmReset(true)}>{t('settings.advanced.resetAll')}</Button>
    </div>
    {confirmReset && (
      <ConfirmDialog danger title={t('settings.advanced.resetTitle')} okLabel={t('settings.advanced.reset')}
        text={t('settings.advanced.resetText')}
        onOk={() => { setGlobalSettings(DEFAULT_SETTINGS); clearRepoSettings(REPO_KEYS) }}
        onClose={() => setConfirmReset(false)} />
    )}
  </>
}
