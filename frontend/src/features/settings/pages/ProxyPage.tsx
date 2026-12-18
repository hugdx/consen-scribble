import { useEffect, useState } from 'react'
import { Button, Dropdown, Field, Input, Option, Spinner, Tab, TabList, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../../api'
import type { ConfigValue } from '../../../api/types'
import { enterToSubmit } from '../../../components/textEntry'
import { useRepo } from '../../../state/repo'
import { scopedValue, type Scoped } from '../../submodules/submoduleText'
import { PROXY_SCHEMES, buildProxyUrl, maskProxyPassword, parseProxyUrl, type ProxyForm } from '../proxyForm'
import { useReportBusy } from '../settingsBusy'

type Values = { global: ConfigValue; local: ConfigValue }
const EMPTY_FORM: ProxyForm = { scheme: 'http', host: '', port: '', user: '' }
const KEY = 'http.proxy'

/** Settings › Proxy: http.proxy in the global or the repository's git config. */
export function ProxyPage() {
  const { t } = useTranslation()
  const { root } = useRepo()
  const [picked, setPicked] = useState<'global' | 'local'>('global')
  const scope = picked === 'local' && !root ? 'global' : picked
  const [data, setData] = useState<Scoped<Values> | null>(null)
  const [tick, setTick] = useState(0)
  const [form, setForm] = useState<ProxyForm>(EMPTY_FORM)
  const [raw, setRaw] = useState<string | null>(null) // an existing value this page cannot edit
  const [error, setError] = useState('') // of the last Apply / Remove
  const [loadError, setLoadError] = useState('')
  const [busy, setBusy] = useState(false)
  useReportBusy(busy)

  useEffect(() => {
    let alive = true
    setLoadError('')
    const none: ConfigValue = { value: '', set: false }
    Promise.all([api.gitConfigGet('global', KEY), root ? api.gitConfigGet('local', KEY) : Promise.resolve(none)])
      .then(([global, local]) => { if (alive) setData({ root, value: { global, local } }) })
      .catch(e => { if (alive) setLoadError(maskProxyPassword(errorMessage(e))) })
    return () => { alive = false }
  }, [root, tick])

  const values = scopedValue(data, root, null)
  const current = values?.[scope] ?? null
  // Fill the form from the value of the shown scope whenever it is (re)loaded or the scope changes.
  useEffect(() => {
    if (!current) return
    if (!current.set) { setForm(EMPTY_FORM); setRaw(null); return }
    const parsed = parseProxyUrl(current.value)
    setForm(parsed ?? EMPTY_FORM)
    setRaw(parsed ? null : current.value)
  }, [current])

  const effective = values ? (values.local.set ? values.local : values.global.set ? values.global : null) : null
  const patch = (p: Partial<ProxyForm>) => setForm(f => ({ ...f, ...p }))

  const run = async (op: () => Promise<void>) => {
    setBusy(true)
    setError('')
    try { await op(); setTick(n => n + 1) } catch (e) { setError(maskProxyPassword(errorMessage(e))) } finally { setBusy(false) }
  }
  const apply = async () => {
    if (busy || raw !== null) return
    const built = buildProxyUrl(form)
    if ('error' in built) { setError(built.error); return }
    await run(() => api.gitConfigSet(scope, KEY, built.url))
  }
  const remove = () => run(() => api.gitConfigUnset(scope, KEY))

  return (
    <div className="settings-gitconfig">
      <Text as="h3" weight="semibold" size={400} block>{t('settings.proxy.title')}</Text>
      <TabList size="small" selectedValue={scope} onTabSelect={(_, d) => { setPicked(d.value as 'global' | 'local'); setError('') }}>
        <Tab value="global" disabled={busy}>{t('settings.global')}</Tab>
        <Tab value="local" disabled={!root || busy}>{t('settings.scope.thisRepo')}</Tab>
      </TabList>
      {loadError && <>
        <Text className="settings-error" block>{loadError}</Text>
        <div><Button onClick={() => setTick(n => n + 1)}>{t('common.retry')}</Button></div>
      </>}
      {!values && !loadError && <Spinner size="tiny" label={t('common.loading')} />}
      {values && <>
        <Text size={200} className="muted" block>
          {effective ? t('settings.proxy.inEffect', { value: maskProxyPassword(effective.value) }) : t('settings.proxy.none')}
        </Text>
        {raw !== null
          ? <>
              <Field label={t('settings.proxy.currentValue', { scope: t(scope === 'local' ? 'settings.proxy.thisRepoLower' : 'settings.proxy.globalLower') })}>
                <Input readOnly value={maskProxyPassword(raw)} />
              </Field>
              <Text size={200} className="muted" block>{t('settings.proxy.notEditable')}</Text>
              <div className="settings-field">
                <Button disabled={busy} onClick={() => { setRaw(null); setForm(EMPTY_FORM) }}>{t('settings.proxy.replace')}</Button>
                <Button disabled={busy} onClick={() => void remove()}>{t('settings.remove')}</Button>
              </div>
            </>
          : <>
              <div className="settings-row" onKeyDown={enterToSubmit(() => void apply())}>
                <Field label={t('settings.proxy.scheme')}>
                  <Dropdown disabled={busy} value={form.scheme} selectedOptions={[form.scheme]}
                            onOptionSelect={(_, d) => d.optionValue && patch({ scheme: d.optionValue as ProxyForm['scheme'] })}>
                    {PROXY_SCHEMES.map(s => <Option key={s} value={s}>{s}</Option>)}
                  </Dropdown>
                </Field>
                <Field label={t('settings.proxy.host')}><Input disabled={busy} value={form.host} onChange={(_, d) => patch({ host: d.value })} /></Field>
                <Field label={t('settings.proxy.port')}><Input disabled={busy} value={form.port} inputMode="numeric" onChange={(_, d) => patch({ port: d.value })} /></Field>
                <Field label={t('settings.proxy.user')}><Input disabled={busy} value={form.user} onChange={(_, d) => patch({ user: d.value })} /></Field>
              </div>
              <Text size={200} className="muted" block>{t('settings.proxy.passwordNote')}</Text>
              <div className="settings-field">
                <Button appearance="primary" disabled={busy} onClick={() => void apply()}>{busy ? <Spinner size="extra-tiny" /> : t('settings.apply')}</Button>
                <Button disabled={busy || !current?.set} onClick={() => void remove()}>{t('settings.remove')}</Button>
              </div>
            </>}
      </>}
      {error && <Text className="settings-error" block>{error}</Text>}
    </div>
  )
}
