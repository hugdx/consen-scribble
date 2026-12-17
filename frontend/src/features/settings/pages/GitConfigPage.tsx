import { useEffect, useState } from 'react'
import { Button, Dropdown, Field, Input, Option, Spinner, Tab, TabList, Text } from '@fluentui/react-components'
import { FolderOpenRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../../api'
import type { ConfigEntry } from '../../../api/types'
import { enterToSubmit } from '../../../components/textEntry'
import { useRepo } from '../../../state/repo'
import { scopedValue, type Scoped } from '../../submodules/submoduleText'
import { configChanges, configFields, inheritedValue, lastValues, valueCounts, type ConfigField, type ConfigScope } from '../gitConfigForm'
import { useReportBusy } from '../settingsBusy'

type Lists = Record<ConfigScope, ConfigEntry[]>
const EMPTY_LISTS: Lists = { global: [], local: [], system: [] }
const NONE: Record<string, string> = {}
const AUTOCRLF = ['true', 'input', 'false']
const SYSTEM_NOTE = 'Changing system settings needs administrator rights; use a terminal.'

/** Settings › Git config: the git configuration itself (global, this repository, read-only system), not the app's settings file. */
export function GitConfigPage() {
  const { root } = useRepo()
  const [picked, setPicked] = useState<ConfigScope>('global')
  const scope: ConfigScope = picked === 'local' && !root ? 'global' : picked
  const [listsData, setListsData] = useState<Scoped<Lists> | null>(null)
  const [editsData, setEditsData] = useState<Scoped<Record<string, string>> | null>(null)
  const [loadError, setLoadError] = useState('')
  const [saveError, setSaveError] = useState('')
  const [tick, setTick] = useState(0)
  const [busy, setBusy] = useState(false)
  const [showAll, setShowAll] = useState(false)
  const [filter, setFilter] = useState('')
  useReportBusy(busy)

  useEffect(() => {
    let alive = true
    setLoadError('')
    const load = (s: ConfigScope) => (s === 'local' && !root ? Promise.resolve<ConfigEntry[]>([]) : api.gitConfigList(s))
    Promise.all([load('global'), load('local'), load('system')])
      .then(([global, local, system]) => { if (alive) setListsData({ root, value: { global, local, system } }) })
      .catch(e => { if (alive) setLoadError(errorMessage(e)) })
    return () => { alive = false }
  }, [root, tick])

  const lists = scopedValue(listsData, root, EMPTY_LISTS)
  const loaded = listsData !== null && listsData.root === root
  const original = lastValues(lists[scope])
  const counts = valueCounts(lists[scope])
  const edits = scopedValue(editsData, root, NONE)
  const edited = { ...original, ...edits }
  const fields = configFields(edited)
  const readOnly = scope === 'system'

  // Only the fields on screen count: a tool row that disappeared with its tool name is not saved.
  const visible = (m: Record<string, string>) => Object.fromEntries(fields.map(f => [f.key, m[f.key] ?? '']))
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
      setSaveError(errorMessage(e))
    } finally {
      setBusy(false)
      setTick(t => t + 1) // the first writes may have happened even when a later one failed
    }
  }

  const browse = async (key: string) => {
    try {
      const p = await api.pickFile('Choose a file', '')
      if (p) setValue(key, p)
    } catch (e) { setSaveError(errorMessage(e)) }
  }

  const placeholder = (f: ConfigField): string | undefined => {
    const inh = inheritedValue(f.key, scope, lists)
    return inh ? `inherited: ${inh.value} (${inh.scope})` : undefined
  }

  const row = (f: ConfigField) => {
    const n = counts[f.key] ?? 0
    const hint = n > 1 && edited[f.key] === original[f.key] ? `(${n} values; saving replaces all)` : f.hint
    const value = edited[f.key] ?? ''
    return (
      <Field key={f.key} label={f.label} hint={hint}>
        {f.kind === 'autocrlf'
          ? <Dropdown disabled={readOnly || busy} value={value || '(not set)'} selectedOptions={[value]}
                      placeholder={placeholder(f)}
                      onOptionSelect={(_, d) => setValue(f.key, d.optionValue ?? '')}>
              <Option value="">(not set)</Option>
              {AUTOCRLF.map(o => <Option key={o} value={o}>{o}</Option>)}
              {value !== '' && !AUTOCRLF.includes(value) ? <Option value={value}>{value}</Option> : null}
            </Dropdown>
          : <Input value={value} disabled={readOnly || busy} placeholder={placeholder(f)}
                   onChange={(_, d) => setValue(f.key, d.value)}
                   contentAfter={f.kind === 'path' && !readOnly
                     ? <Button size="small" appearance="transparent" icon={<FolderOpenRegular />} title="Browse…" disabled={busy}
                               onClick={() => void browse(f.key)} />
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
        <Tab value="global" disabled={busy}>Global</Tab>
        <Tab value="local" disabled={!root || busy}>This repository</Tab>
        <Tab value="system" disabled={busy}>System (read-only)</Tab>
      </TabList>
      {!root && <Text size={200} className="muted" block>Open a repository to edit its own settings.</Text>}
      {readOnly && <Text size={200} className="muted" block>{SYSTEM_NOTE}</Text>}
      {loadError && <Text className="settings-error" block>{loadError}</Text>}
      {!loaded && !loadError && <Spinner size="tiny" label="Loading…" />}
      {loaded && <>
        <div className="settings-gitconfig-fields" onKeyDown={enterToSubmit(() => void save())}>{fields.map(row)}</div>
        {saveError && <Text className="settings-error" block>{saveError}</Text>}
        {!readOnly && (
          <div className="settings-field">
            <Button appearance="primary" disabled={busy || changes.length === 0} onClick={() => void save()}>
              {busy ? <Spinner size="extra-tiny" /> : 'Save'}
            </Button>
            <Button disabled={busy || Object.keys(edits).length === 0} onClick={() => { setEditsData(null); setSaveError('') }}>Revert</Button>
          </div>
        )}
        <div>
          <Button appearance="subtle" size="small" onClick={() => setShowAll(v => !v)}>
            {showAll ? 'Hide' : 'Show'} all entries in {scope === 'local' ? 'this repository' : scope}
          </Button>
        </div>
        {showAll && <>
          <Input placeholder="Filter" value={filter} onChange={(_, d) => setFilter(d.value)} />
          <table className="settings-config-table">
            <tbody>
              {all.map((e, i) => <tr key={i}><td>{e.key}</td><td>{e.value}</td></tr>)}
              {all.length === 0 && <tr><td colSpan={2} className="muted">No entries</td></tr>}
            </tbody>
          </table>
        </>}
      </>}
    </div>
  )
}
