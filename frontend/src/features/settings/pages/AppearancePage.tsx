import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dropdown, Field, Input, Option, Radio, RadioGroup, Spinner, SpinButton, Switch, Text } from '@fluentui/react-components'
import { ArrowResetRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../../api'
import type { AvatarCacheInfo, AvatarPrefs } from '../../../api/types'
import { CodeView } from '../../../components/code/CodeView'
import { enterToSubmit } from '../../../components/textEntry'
import { bumpAvatarEpoch } from '../../hosting/Avatar'
import { avatarShown, avatarUrlChanged } from '../../hosting/avatarModel'
import { saveIntegrations, useIntegrations } from '../../hosting/integrationsStore'
import { formatBytes } from '../../maintenance/maintenanceText'
import { fontFamilyError as fontError } from '../../../state/themePalette'
import { DEFAULT_SETTINGS, setGlobalSettings, useSettingsLayers, type LanguageSetting, type Settings, type ThemeMode } from '../../../state/settings'
import { useSettingField } from '../useSettingField'

const SAMPLE = /* i18n-ignore */ `// Preview
import { readFile } from 'node:fs/promises'

/** Counts the lines of a file. */
export async function countLines(path: string): Promise<number> {
\tconst text = await readFile(path, 'utf8')
\treturn text.split('\\n').length // 42
}
`

const KEYS: (keyof Settings)[] = ['language', 'theme', 'codeFontFamily', 'codeFontSize', 'relativeDates']

type AvatarProvider = AvatarPrefs['provider']

/** Settings > Appearance > Avatars: where commit author pictures come from (saved with the integrations). */
function AvatarsSection() {
  const { t } = useTranslation()
  const { readOnly } = useSettingsLayers()
  const integrations = useIntegrations()
  const saved = integrations?.avatars
  // What the user chose but has not applied yet (the custom provider needs a valid URL first).
  const [pickedCustom, setPickedCustom] = useState(false)
  const [urlDraft, setUrlDraft] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [cache, setCache] = useState<AvatarCacheInfo | null>(null)
  const [cacheError, setCacheError] = useState('')
  const [clearError, setClearError] = useState('')
  const [clearing, setClearing] = useState(false)
  // Saves are serialised by a synchronous guard and always start from the latest snapshot (the other
  // integrations share the object and must never be overwritten with an older copy).
  const latest = useRef(integrations)
  latest.current = integrations
  const saving = useRef(false)
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  const loadCache = useCallback(() => {
    api.avatarCacheInfo()
      .then(i => { if (alive.current) { setCache(i); setCacheError('') } })
      .catch(e => { if (alive.current) setCacheError(errorMessage(e)) })
  }, [])
  useEffect(() => { loadCache() }, [loadCache, saved?.provider])

  const apply = async (avatars: AvatarPrefs) => {
    const base = latest.current
    if (!base || readOnly || saving.current) return
    saving.current = true
    setBusy(true); setError('')
    try {
      await saveIntegrations({ ...base, avatars })
      if (alive.current) { setPickedCustom(false); setUrlDraft(null) }
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }
  const clear = async () => {
    if (readOnly || busy || clearing) return
    setClearing(true); setClearError('')
    try {
      await api.clearAvatarCache()
      bumpAvatarEpoch()
    } catch (e) { if (alive.current) setClearError(errorMessage(e)) } finally { if (alive.current) setClearing(false) }
    if (alive.current) loadCache()
  }

  const shown = avatarShown(saved, pickedCustom) as AvatarProvider
  const url = urlDraft ?? saved?.customUrl ?? ''
  const locked = readOnly || busy || !integrations
  const urlChanged = avatarUrlChanged(saved, shown, url)
  const applyUrl = () => { if (urlChanged) void apply({ provider: 'custom', customUrl: url.trim() }) }
  return <>
    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.avatars.title')}</Text>
    <Field hint={t('settings.avatars.hint')}>
      <RadioGroup value={shown} disabled={locked}
                  onChange={(_, d) => {
                    const v = d.value as AvatarProvider
                    setError('')
                    if (v === 'custom') { setPickedCustom(true); return }
                    setPickedCustom(false); setUrlDraft(null)
                    if (v !== saved?.provider) void apply({ provider: v, customUrl: '' })
                  }}>
        <Radio value="off" label={t('settings.avatars.off')} />
        <Radio value="initials" label={t('settings.avatars.initials')} />
        <Radio value="gravatar" label="Gravatar" /* i18n-ignore */ />
        <Radio value="custom" label={t('settings.avatars.custom')} />
      </RadioGroup>
    </Field>
    {shown === 'custom' && (
      <div className="settings-row" style={{ alignItems: "flex-end" }} onKeyDown={enterToSubmit(applyUrl)}>
        <Field label={t('settings.avatars.urlLabel')} style={{ flex: 1 }}
               hint={t('settings.avatars.urlHint')}>
          <Input value={url} disabled={locked} placeholder={t('settings.avatars.urlPlaceholder')}
                 onChange={(_, d) => { setUrlDraft(d.value); setError('') }} />
        </Field>
        <Button appearance="primary" disabled={locked || !urlChanged} onClick={applyUrl}>{busy ? <Spinner size="extra-tiny" /> : t('settings.avatars.apply')}</Button>
      </div>
    )}
    {shown === 'custom' && url.includes('{email}') && (
      <Text size={200} block className="settings-warning">
        {t('settings.avatars.emailWarning')}
      </Text>
    )}
    {error && <Text className="settings-error" block>{error}</Text>}
    <Text size={200} className="muted" block>
      {t('settings.avatars.cacheNote', { dir: cache?.dir ? cache.dir : t('settings.avatars.cacheFolder') })}
    </Text>
    {cache !== null && cache.dir === '' && <Text className="settings-error" size={200} block>{t('settings.avatars.noCacheFolder')}</Text>}
    <div className="settings-field">
      <Text size={200} className="muted">{cache ? t('settings.avatars.files', { count: cache.files, size: formatBytes(cache.bytes) }) : ''}</Text>
      <Button disabled={readOnly || busy || clearing || !cache || cache.files === 0} onClick={() => void clear()}>{clearing ? <Spinner size="extra-tiny" /> : t('settings.avatars.clearCache')}</Button>
    </div>
    {cacheError && <Text className="settings-error" block>{cacheError}</Text>}
    {clearError && <Text className="settings-error" block>{clearError}</Text>}
  </>
}

/** Settings > Appearance: theme, code font and size, date format (global settings). */
export function AppearancePage() {
  const { t } = useTranslation()
  const language = useSettingField('language', 'global')
  const theme = useSettingField('theme', 'global')
  const family = useSettingField('codeFontFamily', 'global')
  const size = useSettingField('codeFontSize', 'global')
  const rel = useSettingField('relativeDates', 'global')
  // What the user typed while it is not a valid font list; the setting itself only ever holds valid text.
  const [draft, setDraft] = useState<string | null>(null)
  const shown = draft ?? family.value
  const err = draft === null ? '' : fontError(draft)
  const languageNames: Record<LanguageSetting, string> = { system: t('settings.appearance.languageSystem'), en: 'English', vi: 'Tiếng Việt' } // i18n-ignore
  return <>
    <Field label={t('settings.appearance.language')} hint={t('settings.appearance.languageHint')}>
      <Dropdown value={languageNames[language.value]} selectedOptions={[language.value]}
                onOptionSelect={(_, d) => language.set(d.optionValue as LanguageSetting)}>
        <Option value="system" text={languageNames.system}>{languageNames.system}</Option>
        <Option value="en" text="English">English{/* i18n-ignore */}</Option>
        <Option value="vi" text="Tiếng Việt">Tiếng Việt{/* i18n-ignore */}</Option>
      </Dropdown>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.appearance.theme')}</Text>
    <Field hint={t('settings.appearance.themeHint')}>
      <RadioGroup value={theme.value} onChange={(_, d) => theme.set(d.value as ThemeMode)}>
        <Radio value="dark" label={t('settings.appearance.dark')} />
        <Radio value="light" label={t('settings.appearance.light')} />
        <Radio value="system" label={t('settings.appearance.system')} />
      </RadioGroup>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.appearance.code')}</Text>
    <div className="settings-row">
      <Field label={t('settings.appearance.codeFont')} hint={t('settings.appearance.codeFontHint')}
             validationState={err ? 'error' : 'none'} validationMessage={err || undefined}>
        <Input value={shown} placeholder={t('settings.appearance.codeFontPlaceholder')}
               onChange={(_, d) => {
                 const v = d.value
                 if (fontError(v)) { setDraft(v); return }
                 setDraft(null); family.set(v)
               }} />
      </Field>
      <Field label={t('settings.appearance.codeFontSize')} hint={t('settings.appearance.codeFontSizeHint')}>
        <SpinButton value={size.value} min={9} max={24}
                    onChange={(_, d) => {
                      if (d.value == null && (d.displayValue ?? '').trim() === '') return // field cleared while typing
                      const v = d.value ?? Number(d.displayValue)
                      if (Number.isNaN(v)) return
                      size.set(Math.max(9, Math.min(24, Math.round(v))))
                    }} />
      </Field>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.appearance.dates')}</Text>
    <div className="settings-field">
      <Switch label={t('settings.appearance.relativeDates')} checked={rel.value} onChange={(_, d) => rel.set(d.checked)} />
    </div>
    <Text size={200} className="muted" block>{t('settings.appearance.relativeNote')}</Text>

    <AvatarsSection />

    <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        setDraft(null)
        const patch: Record<string, unknown> = {}
        for (const k of KEYS) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
      }}>{t('settings.restoreDefaults')}</Button>
    </div>
  </>
}
