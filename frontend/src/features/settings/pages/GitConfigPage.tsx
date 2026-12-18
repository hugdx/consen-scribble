import { useEffect, useState } from 'react'
import { Button, Dropdown, Field, Input, Option, Spinner, Tab, TabList, Text } from '@fluentui/react-components'
import { FolderOpenRegular, WarningRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../../api'
import type { ConfigEntry } from '../../../api/types'
import { enterToSubmit } from '../../../components/textEntry'
import { useRepo } from '../../../state/repo'
import { scopedValue, type Scoped } from '../../submodules/submoduleText'
import { configChanges, configFields, inheritedValue, lastValues, normalizeConfigKey, valueCounts, type ConfigField, type ConfigScope } from '../gitConfigForm'
import { maskProxyPassword } from '../proxyForm'
import { useReportBusy } from '../settingsBusy'

type Lists = Record<ConfigScope, ConfigEntry[]>
interface Loaded { lists: Lists; errors: Record<ConfigScope, string> }
const NO_ERRORS: Record<ConfigScope, string> = { global: '', local: '', system: '' }
const EMPTY_LOADED: Loaded = { lists: { global: [], local: [], system: [] }, errors: NO_ERRORS }
const NONE: Record<string, string> = {}
const AUTOCRLF = ['true', 'input', 'false']

/** Settings › Git config: the git configuration itself (global, this repository, read-only system), not the app's settings file. */
export function GitConfigPage() {
  const { t } = useTranslation()
  const { root } = useRepo()
  const [picked, setPicked] = useState<ConfigScope>('global')
  const scope: ConfigScope = picked === 'local' && !root ? 'global' : picked
  const [listsData, setListsData] = useState<Scoped<Loaded> | null>(null)
  const [editsData, setEditsData] = useState<Scoped<Record<string, string>> | null>(null)
  const [saveError, setSaveError] = useState('')
  const [tick, setTick] = useState(0)
  const [busy, setBusy] = useState(false)
  const [showAll, setShowAll] = useState(false)
  const [filter, setFilter] = useState('')
  useReportBusy(busy)

  useEffect(() => {
    let alive = true
    const scopes: ConfigScope[] = ['global', 'local', 'system']
    // Each scope loads on its own: a failing system file must not block the global one.
    Promise.allSettled(scopes.map(sc => (sc === 'local' && !root ? Promise.resolve<ConfigEntry[]>([]) : api.gitConfigList(sc))))
      .then(rs => {
        if (!alive) return
        const lists: Lists = { global: [], local: [], system: [] }
        const errors = { ...NO_ERRORS }
        rs.forEach((r, i) => {
          if (r.status === 'fulfilled') lists[scopes[i]] = r.value
          else errors[scopes[i]] = maskProxyPassword(errorMessage(r.reason))
        })
        setListsData({ root, value: { lists, errors } })
      })
    return () => { alive = false }
  }, [root, tick])

  const { lists, errors } = scopedValue(listsData, root, EMPTY_LOADED)
  const scopeError = errors[scope]
  const loaded = listsData !== null && listsData.root === root
  const original = lastValues(lists[scope])
  const counts = valueCounts(lists[scope])
  const edits = scopedValue(editsData, root, NONE)
  const edited = { ...original, ...edits }
  const fields = configFields(edited)
  const readOnly = scope === 'system'

  // Only the fields on screen count: a tool row that disappeared with its tool name is not saved.
  const visible = (m: Record<string, string>) => Object.fromEntries(fields.map(f => [normalizeConfigKey(f.key), m[normalizeConfigKey(f.key)] ?? '']))
  const changes = configChanges(visible(original), visible(edited))

  const setValue = (key: string, value: string) => setEditsData({ root, value: { ...edits, [key]: value } })
  const switchScope = (s: ConfigScope) => { setPicked(s); setEditsData(null); setSaveError('') }

  const save = async () => {
    if (readOnly || busy || changes.length === 0) return
    setBusy(true)
    setSaveError('')
    try {
      for (const c of changes) {
        if (c.op === 'set') await api.gitConfigSet(scope, c.key, c.value)
        else await api.gitConfigUnset(scope, c.key)
      }
      setEditsData(null)
    } catch (e) {
      setSaveError(maskProxyPassword(errorMessage(e)))
    } finally {
      setBusy(false)
      setTick(n => n + 1) // the first writes may have happened even when a later one failed
    }
  }

  const browse = async (key: string) => {
    try {
      const p = await api.pickFile(t('settings.gitConfig.chooseFile'), '')
      if (p) setValue(key, p)
    } catch (e) { setSaveError(maskProxyPassword(errorMessage(e))) }
  }

  /** The scope as a word inside a sentence. */
  const scopeWord = (s: ConfigScope) => t(s === 'local' ? 'settings.gitConfig.scopeLocal' : s === 'system' ? 'settings.gitConfig.scopeSystem' : 'settings.gitConfig.scopeGlobal')
  const placeholder = (f: ConfigField): string | undefined => {
    const inh = inheritedValue(f.key, scope, lists)
    return inh ? t('settings.gitConfig.inherited', { value: inh.value, scope: scopeWord(inh.scope) }) : undefined
  }

  const row = (f: ConfigField) => {
    const k = normalizeConfigKey(f.key)
    const n = counts[k] ?? 0
    const hint = n > 1 ? t('settings.gitConfig.multiple', { count: n }) : f.hint
    const value = edited[k] ?? ''
    return (
      <Field key={f.key} label={f.label} hint={hint}>
        {f.kind === 'autocrlf'
          ? <Dropdown disabled={readOnly || busy} value={value} selectedOptions={value ? [value] : []}
                      placeholder={placeholder(f) ?? t('settings.gitConfig.notSet')}
                      onOptionSelect={(_, d) => setValue(k, d.optionValue ?? '')}>
              <Option value="">{t('settings.gitConfig.notSet')}</Option>
              {AUTOCRLF.map(o => <Option key={o} value={o}>{o}</Option>)}
              {value !== '' && !AUTOCRLF.includes(value) ? <Option value={value}>{value}</Option> : null}
            </Dropdown>
          : <Input value={value} disabled={readOnly || busy} placeholder={placeholder(f)}
                   onChange={(_, d) => setValue(k, d.value)}
                   contentAfter={f.kind === 'path' && !readOnly
                     ? <Button size="small" appearance="transparent" icon={<FolderOpenRegular />} title={t('common.browse')} disabled={busy}
                               onClick={() => void browse(k)} />
                     : undefined} />}
      </Field>
    )
  }

  const all = lists[scope].filter(e => {
    const q = filter.trim().toLowerCase()
    return q === '' || e.key.toLowerCase().includes(q) || e.value.toLowerCase().includes(q)
  })

  return (
    <div className="settings-gitconfig">
      <TabList size="small" selectedValue={scope} onTabSelect={(_, d) => switchScope(d.value as ConfigScope)}>
        <Tab value="global" disabled={busy} icon={errors.global ? <WarningRegular /> : undefined}>{t('settings.global')}</Tab>
        <Tab value="local" disabled={!root || busy} icon={errors.local ? <WarningRegular /> : undefined}>{t('settings.scope.thisRepo')}</Tab>
        <Tab value="system" disabled={busy} icon={errors.system ? <WarningRegular /> : undefined}>{t('settings.gitConfig.system')}</Tab>
      </TabList>
      {!root && <Text size={200} className="muted" block>{t('settings.gitConfig.openRepo')}</Text>}
      {readOnly && <Text size={200} className="muted" block>{t('settings.gitConfig.systemNote')}</Text>}
      {!loaded && <Spinner size="tiny" label={t('common.loading')} />}
      {loaded && scopeError && <>
        <Text className="settings-error" block>{scopeError}</Text>
        <div><Button onClick={() => setTick(n => n + 1)}>{t('common.retry')}</Button></div>
      </>}
      {loaded && !scopeError && <>
        <div className="settings-gitconfig-fields" onKeyDown={enterToSubmit(() => void save())}>{fields.map(row)}</div>
        {saveError && <Text className="settings-error" block>{saveError}</Text>}
        {!readOnly && (
          <div className="settings-field">
            <Button appearance="primary" disabled={busy || changes.length === 0} onClick={() => void save()}>
              {busy ? <Spinner size="extra-tiny" /> : t('common.save')}
            </Button>
            <Button disabled={busy || Object.keys(edits).length === 0} onClick={() => { setEditsData(null); setSaveError('') }}>{t('settings.revert')}</Button>
          </div>
        )}
        <div>
          <Button appearance="subtle" size="small" onClick={() => setShowAll(v => !v)}>
            {t(showAll ? 'settings.gitConfig.hideAll' : 'settings.gitConfig.showAll', { scope: scopeWord(scope) })}
          </Button>
        </div>
        {showAll && <>
          <Input placeholder={t('settings.gitConfig.filter')} value={filter} onChange={(_, d) => setFilter(d.value)} />
          <table className="settings-config-table">
            <tbody>
              {all.map((e, i) => <tr key={i}><td>{e.key}</td><td>{e.key.toLowerCase().endsWith('proxy') || e.value.includes('//') ? maskProxyPassword(e.value) : e.value}</td></tr>)}
              {all.length === 0 && <tr><td colSpan={2} className="muted">{t('settings.gitConfig.noEntries')}</td></tr>}
            </tbody>
          </table>
        </>}
      </>}
    </div>
  )
}
