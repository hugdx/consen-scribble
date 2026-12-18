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

const SAMPLE = `// Preview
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
    <Text as="h3" weight="semibold" size={400} block className="settings-h">Avatars</Text>
    <Field hint="Shown beside commit authors. Off makes no requests at all.">
      <RadioGroup value={shown} disabled={locked}
                  onChange={(_, d) => {
                    const v = d.value as AvatarProvider
                    setError('')
                    if (v === 'custom') { setPickedCustom(true); return }
                    setPickedCustom(false); setUrlDraft(null)
                    if (v !== saved?.provider) void apply({ provider: v, customUrl: '' })
                  }}>
        <Radio value="off" label="Off" />
        <Radio value="initials" label="Initials only" />
        <Radio value="gravatar" label="Gravatar" />
        <Radio value="custom" label="Custom URL" />
      </RadioGroup>
    </Field>
    {shown === 'custom' && (
      <div className="settings-row" style={{ alignItems: "flex-end" }} onKeyDown={enterToSubmit(applyUrl)}>
        <Field label="Avatar URL" style={{ flex: 1 }}
               hint="Placeholders: {email} (URL-encoded), {md5}, {sha256} (hashes of the lower-case address) and {size} (pixels). It must be http(s) and contain {email}, {md5} or {sha256}.">
          <Input value={url} disabled={locked} placeholder="https://avatars.example.com/{sha256}?s={size}"
                 onChange={(_, d) => { setUrlDraft(d.value); setError('') }} />
        </Field>
        <Button appearance="primary" disabled={locked || !urlChanged} onClick={applyUrl}>{busy ? <Spinner size="extra-tiny" /> : 'Apply'}</Button>
      </div>
    )}
    {shown === 'custom' && url.includes('{email}') && (
      <Text size={200} block className="settings-warning">
        {'{email}'} sends the address itself to that server. Prefer {'{sha256}'} or {'{md5}'}, which send only a hash.
      </Text>
    )}
    {error && <Text className="settings-error" block>{error}</Text>}
    <Text size={200} className="muted" block>
      Gravatar and custom URLs are requested by the app only while this is on; images are cached in {cache?.dir ? cache.dir : 'the avatar cache folder'}.
    </Text>
    {cache !== null && cache.dir === '' && <Text className="settings-error" size={200} block>Avatars need a cache folder; none is available.</Text>}
    <div className="settings-field">
      <Text size={200} className="muted">{cache ? `${cache.files} file${cache.files === 1 ? '' : 's'}, ${formatBytes(cache.bytes)}` : ''}</Text>
      <Button disabled={readOnly || busy || clearing || !cache || cache.files === 0} onClick={() => void clear()}>{clearing ? <Spinner size="extra-tiny" /> : 'Clear cache'}</Button>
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

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Theme</Text>
    <Field hint="Same as the system follows the operating system live. If the window does not report a preference, the light theme is used.">
      <RadioGroup value={theme.value} onChange={(_, d) => theme.set(d.value as ThemeMode)}>
        <Radio value="dark" label="Dark" />
        <Radio value="light" label="Light" />
        <Radio value="system" label="Same as the system" />
      </RadioGroup>
    </Field>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Code</Text>
    <div className="settings-row">
      <Field label="Code font" hint="Font names separated by commas; the built-in monospace fonts follow as fallbacks."
             validationState={err ? 'error' : 'none'} validationMessage={err || undefined}>
        <Input value={shown} placeholder="Default (Cascadia Code, Consolas, Menlo, …)"
               onChange={(_, d) => {
                 const v = d.value
                 if (fontError(v)) { setDraft(v); return }
                 setDraft(null); family.set(v)
               }} />
      </Field>
      <Field label="Code font size" hint="Pixels, 9 to 24. Applies to file views, blame, diffs and conflicts.">
        <SpinButton value={size.value} min={9} max={24}
                    onChange={(_, d) => {
                      if (d.value == null && (d.displayValue ?? '').trim() === '') return // field cleared while typing
                      const v = d.value ?? Number(d.displayValue)
                      if (Number.isNaN(v)) return
                      size.set(Math.max(9, Math.min(24, Math.round(v))))
                    }} />
      </Field>
    </div>

    <Text as="h3" weight="semibold" size={400} block className="settings-h">Dates</Text>
    <div className="settings-field">
      <Switch label="Relative dates in the commit list" checked={rel.value} onChange={(_, d) => rel.set(d.checked)} />
    </div>
    <Text size={200} className="muted" block>Off shows the full date and time. Hovering a date always shows it.</Text>

    <AvatarsSection />

    <div className="settings-preview"><CodeView text={SAMPLE} path="preview.ts" /></div>
    <div>
      <Button icon={<ArrowResetRegular />} onClick={() => {
        setDraft(null)
        const patch: Record<string, unknown> = {}
        for (const k of KEYS) patch[k] = DEFAULT_SETTINGS[k]
        setGlobalSettings(patch as Partial<Settings>)
      }}>Restore defaults</Button>
    </div>
  </>
}
