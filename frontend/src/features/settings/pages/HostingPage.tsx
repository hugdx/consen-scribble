import { useEffect, useRef, useState } from 'react'
import { Badge, Button, Checkbox, Dropdown, Field, Input, MessageBar, MessageBarBody, Option, Spinner, Text, Tooltip } from '@fluentui/react-components'
import { AddRegular, ArrowSyncRegular, DeleteRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, newOpId } from '../../../api'
import type { AccountInput, AccountView, HostServer, TokenKind } from '../../../api/types'
import { Dialog } from '../../../components/Dialog'
import { enterToSubmit } from '../../../components/textEntry'
import { useRepo } from '../../../state/repo'
import { useSettingsLayers } from '../../../state/settings'
import { ConfirmDialog } from '../../history/FileTreeDialogs'
import { TOKEN_KIND_LABEL, accountLabel } from '../../hosting/hostingText'
import { saveIntegrations, useIntegrations } from '../../hosting/integrationsStore'
import { isCancelledMessage } from '../../maintenance/maintenanceText'
import { useReportBusy, useReportDirty } from '../settingsBusy'
import '../../hosting/hosting.css'

const KINDS: TokenKind[] = ['github', 'gitlab', 'azure', 'jenkins']
const URL_PLACEHOLDER = {
  github: 'settings.hosting.urlGithub', gitlab: 'settings.hosting.urlGitlab', azure: 'settings.hosting.urlAzure', jenkins: 'settings.hosting.urlJenkins',
} as const satisfies Record<TokenKind, string>
const HELP = {
  github: 'settings.hosting.helpGithub', gitlab: 'settings.hosting.helpGitlab', azure: 'settings.hosting.helpAzure', jenkins: 'settings.hosting.helpJenkins',
} as const satisfies Record<TokenKind, string>

/** Add (or replace) an account: the token goes to Go, is verified for GitHub and is kept in the keyring. */
function AddAccountDialog({ onSaved, onClose }: { onSaved: (v: AccountView) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [kind, setKind] = useState<TokenKind>('github')
  const [enterprise, setEnterprise] = useState(false)
  const [url, setUrl] = useState('')
  const [user, setUser] = useState('')
  const [token, setToken] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const opId = useRef('')
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  const showUrl = kind !== 'github' || enterprise
  const needsUser = kind === 'jenkins'
  const ready = token.trim() !== '' && (!needsUser || user.trim() !== '') && (kind !== 'jenkins' || url.trim() !== '')

  const save = async () => {
    if (busy || !ready) return
    const id = newOpId('token')
    opId.current = id
    const input: AccountInput = { kind, url: showUrl ? url.trim() : '', user: needsUser ? user.trim() : '', token }
    setBusy(true); setError('')
    try {
      const v = await api.setHostToken(id, input)
      if (!alive.current) return
      onSaved(v)
      onClose()
    } catch (e) {
      if (!alive.current) return
      const msg = errorMessage(e)
      if (!isCancelledMessage(msg)) setError(msg) // a cancel by the user shows nothing
    } finally { if (alive.current) setBusy(false) }
  }
  const cancel = () => {
    if (!busy) { onClose(); return }
    api.cancelOperation(opId.current).catch(e => setError(errorMessage(e)))
  }

  return (
    <Dialog title={t('settings.hosting.addAccount')} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={cancel}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={busy || !ready} onClick={() => void save()}>{busy ? <Spinner size="extra-tiny" /> : t('common.save')}</Button>
    </>}>
      <div className="hosting-form" onKeyDown={enterToSubmit(() => void save())}>
        <Field label={t('settings.hosting.kind')}>
          <Dropdown disabled={busy} value={TOKEN_KIND_LABEL[kind]} selectedOptions={[kind]}
                    onOptionSelect={(_, d) => { if (d.optionValue) { setKind(d.optionValue as TokenKind); setError('') } }}>
            {KINDS.map(k => <Option key={k} value={k}>{TOKEN_KIND_LABEL[k]}</Option>)}
          </Dropdown>
        </Field>
        {kind === 'github' && <Checkbox disabled={busy} checked={enterprise} label={t('settings.hosting.otherGithub')}
                                        onChange={(_, d) => setEnterprise(!!d.checked)} />}
        {showUrl && (
          <Field label={kind === 'jenkins' ? t('settings.hosting.serverUrl') : t('settings.hosting.serverUrlOptional')}>
            <Input disabled={busy} value={url} placeholder={t(URL_PLACEHOLDER[kind])} onChange={(_, d) => setUrl(d.value)} />
          </Field>
        )}
        {needsUser && <Field label={t('settings.hosting.userName')}><Input disabled={busy} value={user} onChange={(_, d) => setUser(d.value)} /></Field>}
        <Field label={t('settings.hosting.token')}>
          <Input disabled={busy} type="password" autoComplete="off" value={token} onChange={(_, d) => setToken(d.value)} />
        </Field>
        <Text size={200} className="muted" block>{t(HELP[kind])}</Text>
        <Text size={200} className="muted" block>{t('settings.hosting.tokenNote')}</Text>
        {error && <Text className="settings-error" block>{error}</Text>}
      </div>
    </Dialog>
  )
}

interface ServerRow { kind: HostServer['kind']; hosts: string; webUrl: string; apiUrl: string }
const toRow = (s: HostServer): ServerRow => ({ kind: s.kind, hosts: s.hosts.join(', '), webUrl: s.webUrl, apiUrl: s.apiUrl })
const toServer = (r: ServerRow): HostServer => ({
  kind: r.kind, hosts: r.hosts.split(',').map(h => h.trim()).filter(Boolean), webUrl: r.webUrl.trim(), apiUrl: r.apiUrl.trim(),
})
const SERVER_KINDS: HostServer['kind'][] = ['github', 'gitlab', 'gitea']
const SERVER_LABEL: Record<HostServer['kind'], string> = { github: 'GitHub Enterprise', gitlab: 'GitLab', gitea: 'Gitea' }

/** Settings › Hosting: accounts and tokens, self-hosted servers. */
export function HostingPage() {
  const { t } = useTranslation()
  const { readOnly } = useSettingsLayers()
  const { notify } = useRepo()
  const integrations = useIntegrations()
  const [accounts, setAccounts] = useState<AccountView[] | null>(null)
  const [loadError, setLoadError] = useState('')
  const [tick, setTick] = useState(0)
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<AccountView | null>(null)
  const [warning, setWarning] = useState('') // from a removal the keyring could not complete
  const [accError, setAccError] = useState('')
  const [rows, setRows] = useState<ServerRow[]>([])
  const [serverError, setServerError] = useState('')
  const [busy, setBusy] = useState(false)
  useReportBusy(busy)

  useEffect(() => {
    let alive = true
    api.hostAccounts()
      .then(l => { if (alive) { setAccounts(l ?? []); setLoadError('') } })
      .catch(e => { if (alive) { setAccounts([]); setLoadError(errorMessage(e)) } })
    return () => { alive = false }
  }, [tick])

  const savedJson = integrations ? JSON.stringify(integrations.servers.map(toRow)) : null
  useEffect(() => {
    if (savedJson === null) return
    setRows(JSON.parse(savedJson) as ServerRow[])
  }, [savedJson])
  const dirty = savedJson !== null && JSON.stringify(rows) !== savedJson
  useReportDirty(dirty)

  const locked = readOnly || busy
  const patchRow = (i: number, p: Partial<ServerRow>) => setRows(rs => rs.map((r, j) => (j === i ? { ...r, ...p } : r)))

  const saveServers = async () => {
    if (!integrations || locked) return
    setBusy(true); setServerError('')
    try { await saveIntegrations({ ...integrations, servers: rows.map(toServer) }) } catch (e) { setServerError(errorMessage(e)) } finally { setBusy(false) }
  }
  const remove = async (a: AccountView) => {
    setBusy(true); setAccError(''); setWarning('')
    try {
      const w = await api.removeHostToken(a.kind, a.origin)
      if (w) setWarning(w) // the account is gone but the keyring could not be asked; never dropped silently
    } catch (e) { setAccError(errorMessage(e)) } finally { setBusy(false); setTick(n => n + 1) }
  }
  const retry = async () => {
    setBusy(true); setAccError('')
    try { await api.retryKeyring() } catch (e) { setAccError(errorMessage(e)) } finally { setBusy(false); setTick(n => n + 1) }
  }
  const keyringDown = (accounts ?? []).some(a => a.storage.where === 'session' || (!a.hasToken && a.storage.note !== ''))

  return (
    <div className="hosting-page">
      {readOnly && <Text className="settings-error" size={200}>{t('settings.hosting.readOnly')}</Text>}

      <Text as="h3" weight="semibold" size={400} block>{t('settings.hosting.accounts')}</Text>
      <Text size={200} className="muted" block>{t('settings.hosting.accountsNote')}</Text>
      {loadError && <Text className="settings-error" block>{loadError}</Text>}
      {warning && (
        <MessageBar intent="warning"><MessageBarBody>{warning}</MessageBarBody>
          <Button size="small" onClick={() => setWarning('')}>{t('settings.dismiss')}</Button></MessageBar>
      )}
      {keyringDown && (
        <MessageBar intent="warning"><MessageBarBody>
          {t('settings.hosting.keyringDown')}
          {' '}<Button size="small" icon={<ArrowSyncRegular />} disabled={busy} onClick={() => void retry()}>{t('common.retry')}</Button>
        </MessageBarBody></MessageBar>
      )}
      {accounts === null && !loadError && <Spinner size="tiny" label={t('common.loading')} />}
      {accounts !== null && accounts.length === 0 && !loadError && <Text className="muted">{t('settings.hosting.noAccounts')}</Text>}
      {accounts !== null && accounts.length > 0 && (
        <table className="hosting-table">
          <tbody>
            {accounts.map(a => (
              <tr key={`${a.kind}|${a.origin}`}>
                <td>{accountLabel(a)}</td>
                <td>
                  {a.storage.where === 'keyring' && <Tooltip content={a.storage.note || t('settings.hosting.keyringTip')} relationship="description"><Badge appearance="tint" color="success">{t('settings.hosting.keyring')}</Badge></Tooltip>}
                  {a.storage.where === 'session' && <Tooltip content={a.storage.note || t('settings.hosting.sessionTip')} relationship="description"><Badge appearance="tint" color="warning">{t('settings.hosting.sessionOnly')}</Badge></Tooltip>}
                  {a.storage.where === '' && <Tooltip content={a.storage.note || t('settings.hosting.noTokenTip')} relationship="description"><Badge appearance="tint" color="danger">{t('settings.hosting.noToken')}</Badge></Tooltip>}
                </td>
                <td className="hosting-actions">
                  <Button size="small" appearance="subtle" icon={<DeleteRegular />} disabled={locked} onClick={() => setRemoving(a)}>{t('settings.remove')}</Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {accError && <Text className="settings-error" block>{accError}</Text>}
      <div><Button icon={<AddRegular />} disabled={locked} onClick={() => setAdding(true)}>{t('settings.hosting.addAccountButton')}</Button></div>

      <Text as="h3" weight="semibold" size={400} block className="settings-h">{t('settings.hosting.servers')}</Text>
      <Text size={200} className="muted" block>{t('settings.hosting.serversNote')}</Text>
      {integrations === null && <Text className="muted">{t('settings.hosting.serversUnreadable')}</Text>}
      {integrations !== null && <>
        {rows.length === 0 && <Text className="muted">{t('settings.hosting.noServers')}</Text>}
        {rows.map((r, i) => (
          <div key={i} className="hosting-server" onKeyDown={enterToSubmit(() => void saveServers())}>
            <Field label={t('settings.hosting.kind')}>
              <Dropdown disabled={locked} value={SERVER_LABEL[r.kind]} selectedOptions={[r.kind]}
                        onOptionSelect={(_, d) => d.optionValue && patchRow(i, { kind: d.optionValue as HostServer['kind'] })}>
                {SERVER_KINDS.map(k => <Option key={k} value={k}>{SERVER_LABEL[k]}</Option>)}
              </Dropdown>
            </Field>
            <Field label={t('settings.hosting.hostNames')}><Input disabled={locked} value={r.hosts} placeholder={t('settings.hosting.hostPlaceholder')} onChange={(_, d) => patchRow(i, { hosts: d.value })} /></Field>
            <Field label={t('settings.hosting.webUrl')}><Input disabled={locked} value={r.webUrl} placeholder={t('settings.hosting.webUrlPlaceholder')} onChange={(_, d) => patchRow(i, { webUrl: d.value })} /></Field>
            <Field label={t('settings.hosting.apiUrl')}><Input disabled={locked} value={r.apiUrl} onChange={(_, d) => patchRow(i, { apiUrl: d.value })} /></Field>
            <Button appearance="subtle" icon={<DeleteRegular />} aria-label={t('settings.hosting.removeServer')} disabled={locked} onClick={() => setRows(rs => rs.filter((_, j) => j !== i))} />
          </div>
        ))}
        {serverError && <Text className="settings-error" block>{serverError}</Text>}
        <div className="settings-field">
          <Button icon={<AddRegular />} disabled={locked} onClick={() => setRows(rs => [...rs, { kind: 'github', hosts: '', webUrl: '', apiUrl: '' }])}>{t('settings.hosting.addServer')}</Button>
          <Button appearance="primary" disabled={locked || !dirty} onClick={() => void saveServers()}>{busy ? <Spinner size="extra-tiny" /> : t('settings.hosting.saveServers')}</Button>
          <Button disabled={locked || !dirty} onClick={() => { setRows(JSON.parse(savedJson ?? '[]') as ServerRow[]); setServerError('') }}>{t('settings.revert')}</Button>
        </div>
      </>}

      {adding && <AddAccountDialog onSaved={() => setTick(n => n + 1)} onClose={() => setAdding(false)} />}
      {removing && <ConfirmDialog title={t('settings.hosting.removeTokenTitle')} text={t('settings.hosting.removeTokenText', { account: accountLabel(removing) })} okLabel={t('settings.remove')} danger
                                  onOk={() => void remove(removing)} onClose={() => setRemoving(null)} />}
    </div>
  )
}
