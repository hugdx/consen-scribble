import { useContext, useEffect, useRef, useState } from 'react'
import { Button, Dropdown, Field, Input, Link, Option, Spinner, Switch, Text } from '@fluentui/react-components'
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
const TYPES: { value: BuildType; label: string }[] = [
  { value: '', label: 'Automatic (from the remote)' },
  { value: 'none', label: 'None' },
  { value: 'github-actions', label: 'GitHub Actions' },
  { value: 'gitlab', label: 'GitLab CI' },
  { value: 'azure', label: 'Azure Pipelines' },
  { value: 'jenkins', label: 'Jenkins' },
]
const EMPTY: BuildServerConfig = { type: '', remote: '', url: '', project: '', job: '', definitions: '' }
const NO_REMOTES: Remote[] = []
const DEFAULT_REMOTE = ''

/** Settings › Build server: the global switch, and where the builds of the open repository come from. */
export function BuildServerPage() {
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
      if (!cur.repoData || cur.repoData.root !== cur.root) throw new Error('The repository settings are not loaded.')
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
  const typeLabel = TYPES.find(t => t.value === draft.type)?.label ?? draft.type

  return (
    <div className="hosting-page">
      <Text as="h3" weight="semibold" size={400} block>Build status</Text>
      <Switch label="Show build status" checked={globalOn} disabled={integrations === null || fileReadOnly || busy}
              onChange={(_, d) => void saveGlobal(d.checked)} />
      <Text size={200} className="muted" block>
        When on, the app asks the build server for recent builds about once a minute while the history is shown.
      </Text>
      {integrations === null && !integrationsFailed && <Spinner size="tiny" label="Loading…" />}
      {integrationsFailed && <Text className="muted">The integrations settings could not be read.</Text>}
      {globalError && <Text className="settings-error" block>{globalError}</Text>}

      <Text as="h3" weight="semibold" size={400} block className="settings-h">This repository</Text>
      {!root && <Text className="muted">Open a repository to choose its build server.</Text>}
      {root && saved === null && repoLoading && <Spinner size="tiny" label="Loading…" />}
      {root && saved === null && !repoLoading && <Text className="muted">The repository settings could not be read.</Text>}
      {root && saved !== null && <>
        {readOnly && <Text className="settings-error" size={200}>
          The settings file was written by a newer version of the app, or could not be loaded: the build server cannot be changed.
        </Text>}
        <Field label="Build server">
          <Dropdown value={typeLabel} selectedOptions={[draft.type]} disabled={locked}
                    onOptionSelect={(_, d) => d.optionValue !== undefined && set({ type: d.optionValue as BuildType })}>
            {TYPES.map(t => <Option key={t.value} value={t.value}>{t.label}</Option>)}
          </Dropdown>
        </Field>
        {fields.includes('remote') && (
          <Field label="Remote" hint={remotes.error || 'The remote whose host provides the builds.'}>
            <Dropdown value={draft.remote === '' ? 'Default remote' : draft.remote} selectedOptions={[draft.remote]} disabled={locked}
                      onOptionSelect={(_, d) => d.optionValue !== undefined && set({ remote: d.optionValue })}>
              <Option value={DEFAULT_REMOTE}>Default remote</Option>
              {remoteNames.map(n => <Option key={n} value={n}>{n}</Option>)}
            </Dropdown>
          </Field>
        )}
        {fields.includes('url') && (
          <Field label={draft.type === 'azure' ? 'Organization URL' : draft.type === 'jenkins' ? 'Jenkins URL' : 'Server URL'}
                 hint={draft.type === 'gitlab' ? 'Empty = the remote’s server.' : draft.type === 'azure' ? 'For example https://dev.azure.com/org. Empty = the remote’s organization.' : undefined}>
            <Input value={draft.url} disabled={locked} onChange={(_, d) => set({ url: d.value })} />
          </Field>
        )}
        {fields.includes('project') && (
          <Field label="Project" hint={draft.type === 'gitlab' ? 'Group/project. Empty = the remote’s project.' : 'Empty = the remote’s project.'}>
            <Input value={draft.project} disabled={locked} onChange={(_, d) => set({ project: d.value })} />
          </Field>
        )}
        {fields.includes('job') && (
          <Field label="Job" hint="The job name, or folder/job for a job in a folder.">
            <Input value={draft.job} disabled={locked} onChange={(_, d) => set({ job: d.value })} />
          </Field>
        )}
        {fields.includes('definitions') && (
          <Field label="Definition IDs" hint="Pipeline numbers separated by commas. Empty = all pipelines.">
            <Input value={draft.definitions} disabled={locked} onChange={(_, d) => set({ definitions: d.value })} />
          </Field>
        )}
        <div className="settings-field">
          <Button appearance="primary" disabled={locked || !dirty} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : 'Save'}</Button>
          <Button disabled={locked || !dirty} onClick={revert}>Revert</Button>
        </div>
        {error && <Text className="settings-error" block>{error}</Text>}

        <Text size={200} block>
          {!globalOn ? <span className="muted">Turn on “Show build status” to use this setting.</span>
            : info === null ? <span className="muted">Checking the setting…</span>
            : info.error ? <span className="settings-error">{info.error}</span>
            : info.enabled ? <>Builds come from {info.label}.</>
            : <span className="muted">No build server for this repository.</span>}
          {dirty && globalOn && info !== null && <span className="muted"> (the saved setting; save to apply your changes)</span>}
        </Text>
        <Text size={200} className="muted" block>
          Builds are read with the token saved for the server (public repositories may work without one).{' '}
          <Link onClick={() => goTo('hosting')}>Add a token…</Link>
        </Text>
      </>}
    </div>
  )
}
