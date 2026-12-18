import { useContext, useEffect, useRef, useState } from 'react'
import { Button, Dropdown, Field, Input, Link, Option, Spinner, Switch, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../../api'
import type { BuildServerConfig, BuildServerInfo, Remote } from '../../../api/types'
import { useSettingsLayers } from '../../../state/settings'
import { adoptConfig, fieldsFor, normalizeConfig } from '../../buildstatus/buildModel'
import { bumpBuildInfo } from '../../buildstatus/useBuildStatuses'
import { saveIntegrations, useIntegrations, useIntegrationsFailed, useRepoIntegrations } from '../../hosting/integrationsStore'
import { scopedValue, type Scoped } from '../../submodules/submoduleText'
import { SettingsNavContext, useReportBusy, useReportDirty } from '../settingsBusy'
import '../../hosting/hosting.css'

type BuildType = BuildServerConfig['type']
const TYPES = [
  { value: '', labelKey: 'settings.build.typeAuto' },
  { value: 'none', labelKey: 'settings.build.typeNone' },
  { value: 'github-actions', labelKey: 'settings.build.typeGithub' },
  { value: 'gitlab', labelKey: 'settings.build.typeGitlab' },
  { value: 'azure', labelKey: 'settings.build.typeAzure' },
  { value: 'jenkins', labelKey: 'settings.build.typeJenkins' },
] as const satisfies readonly { value: BuildType; labelKey: string }[]
const EMPTY: BuildServerConfig = { type: '', remote: '', url: '', project: '', job: '', definitions: '' }
const NO_REMOTES: Remote[] = []
const DEFAULT_REMOTE = ''

/** Settings › Build server: the global switch, and where the builds of the open repository come from. */
export function BuildServerPage() {
  const { t } = useTranslation()
  const { readOnly: fileReadOnly, root } = useSettingsLayers()
  const integrations = useIntegrations()
  const integrationsFailed = useIntegrationsFailed()
  const { data: repoData, loading: repoLoading, reload: reloadRepo } = useRepoIntegrations()
  const goTo = useContext(SettingsNavContext)
  const globalOn = integrations?.buildStatus.enabled ?? false

  const saved: BuildServerConfig | null = root ? (repoData?.integrations.buildServer ?? null) : null
  const savedJson = saved === null ? null : JSON.stringify(saved)
  const readOnly = fileReadOnly || (repoData?.readOnly ?? true)

  const [draft, setDraft] = useState<BuildServerConfig>(EMPTY)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [globalError, setGlobalError] = useState('')
  useReportBusy(busy)

  // Saves are serialised by a synchronous guard and always start from the latest snapshots.
  const latest = useRef({ integrations, repoData, root })
  latest.current = { integrations, repoData, root }
  const saving = useRef(false)
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  // A moved saved copy never overwrites unsaved edits; another repository replaces the draft.
  const prev = useRef<{ saved: BuildServerConfig | null; root: string } | null>(null)
  const draftRef = useRef(draft)
  draftRef.current = draft
  useEffect(() => {
    const p = prev.current
    prev.current = { saved, root }
    const next = adoptConfig(draftRef.current, p ? p.saved : null, saved, !p || p.root !== root)
    if (next) { setDraft(next); setError('') }
    // saved is covered by savedJson
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [savedJson, root])
  const dirty = savedJson !== null && JSON.stringify(draft) !== savedJson
  useReportDirty(dirty)
  const locked = readOnly || busy || saved === null

  const saveGlobal = async (on: boolean) => {
    const cur = latest.current.integrations
    if (!cur || fileReadOnly || saving.current) return
    saving.current = true
    setBusy(true); setGlobalError('')
    try {
      await saveIntegrations({ ...cur, buildStatus: { ...cur.buildStatus, enabled: on } })
    } catch (e) {
      if (alive.current) setGlobalError(errorMessage(e))
    } finally {
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }

  const save = async () => {
    const cur = latest.current
    if (locked || !dirty || saving.current) return
    saving.current = true
    setBusy(true); setError('')
    try {
      // Another repository could have been opened while the page was shown: never write this draft to it.
      if (!cur.repoData || cur.repoData.root !== cur.root) throw new Error(t('settings.repoSettingsNotLoaded'))
      const clean = normalizeConfig(draft)
      await api.saveRepoIntegrations(cur.repoData.root, { ...cur.repoData.integrations, buildServer: clean })
      if (alive.current) setDraft(clean)
      reloadRepo()
      bumpBuildInfo()
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
    } finally {
      saving.current = false
      if (alive.current) setBusy(false)
    }
  }
  const revert = () => { if (saved !== null) { setDraft({ ...saved }); setError('') } }
  const set = (patch: Partial<BuildServerConfig>) => setDraft(d => ({ ...d, ...patch }))

  // The setting as Go resolves it (no request is made): read again after every save and switch.
  const [infoS, setInfoS] = useState<Scoped<BuildServerInfo> | null>(null)
  useEffect(() => {
    if (!root) return
    let ok = true
    api.buildServerInfo()
      .then(i => { if (ok) setInfoS({ root, value: i }) })
      .catch(e => { if (ok) setInfoS({ root, value: { enabled: false, type: '', label: '', error: errorMessage(e) } }) })
    return () => { ok = false }
  }, [root, savedJson, globalOn])
  const info = scopedValue(infoS, root, null)

  // The remotes of the repository, for the Remote dropdown.
  const [remotesS, setRemotesS] = useState<Scoped<{ list: Remote[]; error: string }> | null>(null)
  useEffect(() => {
    if (!root) return
    let ok = true
    api.listRemotes()
      .then(l => { if (ok) setRemotesS({ root, value: { list: l ?? [], error: '' } }) })
      .catch(e => { if (ok) setRemotesS({ root, value: { list: NO_REMOTES, error: errorMessage(e) } }) })
    return () => { ok = false }
  }, [root])
  const remotes = scopedValue(remotesS, root, { list: NO_REMOTES, error: '' })

  const fields = fieldsFor(draft.type)
  const remoteNames = remotes.list.map(r => r.name)
  if (draft.remote !== '' && !remoteNames.includes(draft.remote)) remoteNames.push(draft.remote)
  const typeEntry = TYPES.find(x => x.value === draft.type)
  const typeLabel = typeEntry ? t(typeEntry.labelKey) : draft.type

  return (
    <div className="hosting-page">
      <Text as="h3" weight="semibold" size={400} block>{t('settings.build.title')}</Text>
      <Switch label={t('settings.build.show')} checked={globalOn} disabled={integrations === null || fileReadOnly || busy}
              onChange={(_, d) => void saveGlobal(d.checked)} />
      <Text size={200} className="muted" block>{t('settings.build.showNote')}</Text>
      {integrations === null && !integrationsFailed && <Spinner size="tiny" label={t('common.loading')} />}
      {integrationsFailed && <Text className="muted">{t('settings.build.integrationsUnreadable')}</Text>}
      {globalError && <Text className="settings-error" block>{globalError}</Text>}

      <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.build.thisRepo')}</Text>
      {!root && <Text className="muted">{t('settings.build.openRepo')}</Text>}
      {root && saved === null && repoLoading && <Spinner size="tiny" label={t('common.loading')} />}
      {root && saved === null && !repoLoading && <Text className="muted">{t('settings.build.repoUnreadable')}</Text>}
      {root && saved !== null && <>
        {readOnly && <Text className="settings-error" size={200}>{t('settings.build.readOnly')}</Text>}
        <Field label={t('settings.build.server')}>
          <Dropdown value={typeLabel} selectedOptions={[draft.type]} disabled={locked}
                    onOptionSelect={(_, d) => d.optionValue !== undefined && set({ type: d.optionValue as BuildType })}>
            {TYPES.map(x => <Option key={x.value} value={x.value}>{t(x.labelKey)}</Option>)}
          </Dropdown>
        </Field>
        {fields.includes('remote') && (
          <Field label={t('settings.build.remote')} hint={remotes.error || t('settings.build.remoteHint')}>
            <Dropdown value={draft.remote === '' ? t('settings.build.defaultRemote') : draft.remote} selectedOptions={[draft.remote]} disabled={locked}
                      onOptionSelect={(_, d) => d.optionValue !== undefined && set({ remote: d.optionValue })}>
              <Option value={DEFAULT_REMOTE}>{t('settings.build.defaultRemote')}</Option>
              {remoteNames.map(n => <Option key={n} value={n}>{n}</Option>)}
            </Dropdown>
          </Field>
        )}
        {fields.includes('url') && (
          <Field label={draft.type === 'azure' ? t('settings.build.orgUrl') : draft.type === 'jenkins' ? t('settings.build.jenkinsUrl') : t('settings.build.serverUrl')}
                 hint={draft.type === 'gitlab' ? t('settings.build.urlHintGitlab') : draft.type === 'azure' ? t('settings.build.urlHintAzure') : undefined}>
            <Input value={draft.url} disabled={locked} onChange={(_, d) => set({ url: d.value })} />
          </Field>
        )}
        {fields.includes('project') && (
          <Field label={t('settings.build.project')} hint={draft.type === 'gitlab' ? t('settings.build.projectHintGitlab') : t('settings.build.projectHint')}>
            <Input value={draft.project} disabled={locked} onChange={(_, d) => set({ project: d.value })} />
          </Field>
        )}
        {fields.includes('job') && (
          <Field label={t('settings.build.job')} hint={t('settings.build.jobHint')}>
            <Input value={draft.job} disabled={locked} onChange={(_, d) => set({ job: d.value })} />
          </Field>
        )}
        {fields.includes('definitions') && (
          <Field label={t('settings.build.definitions')} hint={t('settings.build.definitionsHint')}>
            <Input value={draft.definitions} disabled={locked} onChange={(_, d) => set({ definitions: d.value })} />
          </Field>
        )}
        <div className="settings-field">
          <Button appearance="primary" disabled={locked || !dirty} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : t('common.save')}</Button>
          <Button disabled={locked || !dirty} onClick={revert}>{t('settings.revert')}</Button>
        </div>
        {error && <Text className="settings-error" block>{error}</Text>}

        <Text size={200} block>
          {!globalOn ? <span className="muted">{t('settings.build.turnOn')}</span>
            : info === null ? <span className="muted">{t('settings.build.checking')}</span>
            : info.error ? <span className="settings-error">{info.error}</span>
            : info.enabled ? <>{t('settings.build.from', { label: info.label })}</>
            : <span className="muted">{t('settings.build.noServer')}</span>}
          {dirty && globalOn && info !== null && <span className="muted"> {t('settings.build.savedSetting')}</span>}
        </Text>
        <Text size={200} className="muted" block>
          {t('settings.build.tokenNote')}{' '}
          <Link onClick={() => goTo('hosting')}>{t('settings.build.addToken')}</Link>
        </Text>
      </>}
    </div>
  )
}
