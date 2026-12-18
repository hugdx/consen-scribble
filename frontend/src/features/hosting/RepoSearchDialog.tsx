import { useEffect, useMemo, useState } from 'react'
import { Badge, Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Select, Spinner, Tab, TabList, Text } from '@fluentui/react-components'
import { api } from '../../api'
import type { RepoInfo } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { accountForApi, accountLabel, cloneUrlOf, searchServers } from './hostingText'
import { useAccounts } from './hostingHooks'
import { useIntegrations } from './integrationsStore'
import { nextPage } from './prText'
import { accumulateRepos, type RepoList } from './repoSearch'
import { useNetLoad } from './useNetLoad'
import './hosting.css'
import { useTranslation } from 'react-i18next'

/** Search GitHub (github.com or a configured Enterprise server), or list your own repositories; `onPick` gets the clone address. */
export function RepoSearchDialog({ onPick, onClose }: { onPick: (url: string) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const integrations = useIntegrations()
  const { accounts } = useAccounts()
  const servers = useMemo(() => searchServers(integrations?.servers ?? []), [integrations])
  const [serverSel, setServerSel] = useState('')
  const apiUrl = servers.some(s => s.apiUrl === serverSel) ? serverSel : ''
  const account = accountForApi(accounts, apiUrl)

  const [tab, setTab] = useState<'search' | 'mine'>('search')
  const mine = tab === 'mine' && !!account
  const [typed, setTyped] = useState('')
  const [submitted, setSubmitted] = useState({ q: '', seq: 0 })
  const [ssh, setSsh] = useState(false)
  const [selected, setSelected] = useState('')

  const enabled = mine || submitted.q !== ''
  const listKey = `${mine ? 'mine' : 'search'}|${apiUrl}|${mine ? '' : submitted.q}|${submitted.seq}`
  // Everything about the list is dropped in the render where its key changed, so a list starts at page 1.
  const [more, setMore] = useState<{ page: number; seq: number } | null>(null)
  const [acc, setAcc] = useState<RepoList | null>(null)
  const [seenKey, setSeenKey] = useState(listKey)
  if (seenKey !== listKey) { setSeenKey(listKey); setMore(null); setAcc(null); setSelected('') }
  const page = seenKey === listKey && more ? more.page : 1
  const pageKey = `${listKey}|p${page}|${seenKey === listKey && more ? more.seq : 0}`
  const load = useNetLoad(pageKey, enabled
    ? (opId => (mine ? api.userRepositories(opId, apiUrl, page) : api.searchRepositories(opId, apiUrl, submitted.q, page)))
    : null, 'reposearch')
  useEffect(() => {
    if (load.value) setAcc(prev => accumulateRepos(prev, listKey, page, load.value!))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load.value])
  const items: RepoInfo[] = acc && acc.key === listKey ? acc.items : []
  const hasMore = acc !== null && acc.key === listKey && acc.hasMore

  const search = () => { if (typed.trim()) setSubmitted(s => ({ q: typed.trim(), seq: s.seq + 1 })) }
  const chosen = items.find(r => r.fullName === selected) ?? null
  const url = chosen ? cloneUrlOf(chosen, ssh) : ''
  const use = () => { if (url) onPick(url) }

  return (
    <Dialog wide title={t('hosting.search.title')} ignoreBackdropClick onClose={onClose} actions={<>
      {load.loading && <Button onClick={load.cancel}>{t('hosting.cancelLoading')}</Button>}
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!url} onClick={use}
              title={chosen && !url ? t('hosting.search.noAddress') : undefined}>{t('hosting.search.use')}</Button></>}>
      <div className="remote-form">
        <Field label={t('hosting.search.server')}>
          <Select value={apiUrl} onChange={(_, d) => setServerSel(d.value)}>
            {servers.map(s => <option key={s.apiUrl} value={s.apiUrl}>{s.label}</option>)}
          </Select>
        </Field>
        {account && (
          <TabList selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as 'search' | 'mine')}>
            <Tab value="search">{t('hosting.search.search')}</Tab>
            <Tab value="mine">{t('hosting.search.mine')}</Tab>
          </TabList>
        )}
        {account && mine && <Text className="muted">{accountLabel(account)}</Text>}
        {!mine && (
          <div className="remote-row">
            <Input className="grow" autoFocus placeholder={t('hosting.search.placeholder')} value={typed}
                   onChange={(_, d) => setTyped(d.value)} onKeyDown={enterToSubmit(search)} />
            <Button appearance="primary" disabled={!typed.trim()} onClick={search}>{t('hosting.search.search')}</Button>
          </div>
        )}
        <Checkbox label={t('hosting.search.ssh')} checked={ssh} onChange={(_, d) => setSsh(!!d.checked)} />
        {load.error && <MessageBar intent="error"><MessageBarBody className="remote-error">{load.error}</MessageBarBody></MessageBar>}
        <div className="repo-results" role="listbox" aria-label={t('hosting.search.repositories')}>
          {enabled && !load.loading && !load.error && acc?.key === listKey && items.length === 0 && <Text className="muted">{t('hosting.search.none')}</Text>}
          {items.map(r => (
            <div key={r.fullName} role="option" tabIndex={0} aria-selected={r.fullName === selected}
                 className={`repo-item${r.fullName === selected ? ' selected' : ''}`}
                 onClick={() => setSelected(r.fullName)}
                 onKeyDown={e => {
                   if (e.key === ' ') { e.preventDefault(); setSelected(r.fullName) }
                   else if (e.key === 'Enter') { e.preventDefault(); setSelected(r.fullName); const u = cloneUrlOf(r, ssh); if (u) onPick(u) }
                 }} onDoubleClick={() => { const u = cloneUrlOf(r, ssh); if (u) onPick(u) }}>
              <div><Text weight="semibold">{r.fullName}</Text> <span className="muted">★ {r.stars}</span> {r.private && <Badge size="small" appearance="tint">{t('hosting.search.private')}</Badge>}</div>
              {r.description && <div className="repo-item-desc muted">{r.description}</div>}
            </div>
          ))}
          {load.loading && <Spinner size="tiny" label={t('common.loading')} />}
          {hasMore && !load.loading && <Button onClick={() => setMore(m => ({ page: nextPage(acc, listKey), seq: (m?.seq ?? 0) + 1 }))}>{t('hosting.prs.loadMore')}</Button>}
        </div>
      </div>
    </Dialog>
  )
}
