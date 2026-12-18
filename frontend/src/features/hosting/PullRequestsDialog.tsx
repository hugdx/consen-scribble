import { useEffect, useMemo, useRef, useState } from 'react'
import { Badge, Button, Field, Input, Link, MessageBar, MessageBarBody, Select, Spinner, Tab, TabList, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { Branch, PullComment, PullRequest, PullRequestDetail, RepoInfo } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { DiffView } from '../../components/DiffView'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from '../remote/ProgressDialog'
import { fetchSourceFor } from './hostingText'
import { accumulate, branchProblem, cloneUrlFor, defaultPrBranch, nextPage, prStateLabel, repoChoices, reviewLocation, type PrList } from './prText'
import { useHostedRemotes } from './useHostedRemotes'
import { useNetLoad } from './useNetLoad'
import './hosting.css'
import { useTranslation } from 'react-i18next'
import type { TFunction } from 'i18next'

type PrState = 'open' | 'closed' | 'all'
type PrTab = 'description' | 'files' | 'comments'

const when = (secs: number) => (secs > 0 ? new Date(secs * 1000).toLocaleString() : '')
/** The badge text of a pull request, translated by its state (the English label from prText stays the identifier). */
const prBadge = (t: TFunction, p: Pick<PullRequest, 'state' | 'draft'>): string =>
  t(`hosting.prs.badge.${p.state === 'merged' ? 'merged' : p.state === 'closed' ? 'closed' : p.draft ? 'draft' : 'open'}`)
const stateColor = (l: string) => (l === 'Open' ? 'success' : l === 'Merged' ? 'brand' : l === 'Closed' ? 'danger' : 'informative')

/** Asks for the local branch a pull request is fetched into. Free names only; Enter starts. */
function FetchBranchDialog({ number, onStart, onClose }: { number: number; onStart: (branch: string) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const { root } = useRepo()
  const [branches, setBranches] = useState<Branch[] | null>(null)
  const [error, setError] = useState('')
  const [name, setName] = useState('')
  const typed = useRef(false)
  useEffect(() => {
    let alive = true
    api.listBranches()
      .then(b => {
        if (!alive) return
        const list = b ?? []
        setBranches(list)
        if (!typed.current) setName(defaultPrBranch(number, list.filter(x => !x.isRemote).map(x => x.name)))
      })
      .catch(e => { if (alive) { setError(errorMessage(e)); setBranches([]) } })
    return () => { alive = false }
  }, [root, number])
  const existing = (branches ?? []).filter(b => !b.isRemote).map(b => b.name)
  const problem = branches === null ? t('common.loading') : branchProblem(name, existing)
  const start = () => { if (!problem) onStart(name.trim()) }
  return (
    <Dialog title={t('hosting.prs.fetchTitle', { number })} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!!problem} onClick={start}>{t('hosting.prs.fetch')}</Button></>}>
      <Field label={t('hosting.prs.localBranch')} validationState={problem && branches !== null && name.trim() ? 'error' : 'none'}
             validationMessage={branches !== null && name.trim() ? problem || undefined : undefined}>
        <Input autoFocus value={name} onChange={(_, d) => { typed.current = true; setName(d.value) }} onKeyDown={enterToSubmit(start)} />
      </Field>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}

function Comment({ c, onOpen }: { c: PullComment; onOpen: (url: string) => void }) {
  const { t } = useTranslation()
  const loc = reviewLocation(c)
  return (
    <div className="pr-comment">
      <div className="pr-comment-head">
        <Text weight="semibold">{c.author}</Text>
        <span className="muted">{when(c.created)}</span>
        {loc && <span className="mono">{loc}</span>}
        {c.url && <Link as="button" onClick={() => onOpen(c.url)}>{t('hosting.prs.open')}</Link>}
      </div>
      <pre className="pr-text">{c.body}</pre>
    </div>
  )
}

function Detail({ detail, onOpen }: { detail: PullRequestDetail; onOpen: (url: string) => void }) {
  const { t } = useTranslation()
  const [tab, setTab] = useState<PrTab>('description')
  const [fi, setFi] = useState(0)
  const info = detail.info
  const files = detail.files ?? []
  const comments = info.commentList ?? []
  const file = files[Math.min(fi, Math.max(files.length - 1, 0))] ?? null
  return (
    <div className="pr-detail">
      <div className="pr-head">
        <Text weight="bold" size={400}>{info.title} <span className="muted">#{info.number}</span></Text>
        <Text className="muted">{info.author} · {info.head} → {info.base} · {prBadge(t, info)} · +{info.additions} −{info.deletions} {t('hosting.prs.inFiles', { n: info.changedFiles })}</Text>
      </div>
      <TabList selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as PrTab)}>
        <Tab value="description">{t('hosting.create.description')}</Tab>
        <Tab value="files">{t('hosting.prs.filesTab', { n: files.length || info.changedFiles })}</Tab>
        <Tab value="comments">{t('hosting.prs.commentsTab', { n: comments.length })}</Tab>
      </TabList>
      {tab === 'description' && <pre className="pr-text">{info.body.trim() ? info.body : t('hosting.prs.noDescription')}</pre>}
      {tab === 'files' && <>
        {detail.diffError && <MessageBar intent="error"><MessageBarBody className="remote-error">{detail.diffError}</MessageBarBody></MessageBar>}
        {detail.diffTruncated && <MessageBar intent="warning"><MessageBarBody>{t('hosting.prs.diffTooLarge')}</MessageBarBody></MessageBar>}
        {files.length === 0 && !detail.diffError && <Text className="muted">{t('hosting.prs.noFiles')}</Text>}
        {files.length > 0 && (
          <div className="pr-files">
            <div className="pr-filelist">
              {files.map((f, i) => (
                <div key={i} className={`pr-fileitem${f === file ? ' selected' : ''}`} title={f.path} onClick={() => setFi(i)}>
                  <span className="pr-fileitem-path">{f.path}</span><span className="muted">{f.state}</span>
                </div>
              ))}
            </div>
            <div className="pr-diff"><DiffView diff={file} /></div>
          </div>
        )}
      </>}
      {tab === 'comments' && <div className="pr-comments">
        {comments.length === 0 && <Text className="muted">{t('hosting.prs.noComments')}</Text>}
        {comments.map((c, i) => <Comment key={i} c={c} onOpen={onOpen} />)}
        {info.commentsTruncated && (
          <Text>{t('hosting.prs.moreComments')} <Link as="button" onClick={() => onOpen(info.url)}>{t('hosting.openInBrowser')}</Link></Text>
        )}
      </div>}
    </div>
  )
}

/** Pull requests of a GitHub repository: list, description, diff and comments; fetch one into a local branch. */
export function PullRequestsDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { root, notify } = useRepo()
  const { list, current } = useHostedRemotes()
  const openedFor = useRef(root)
  useEffect(() => { if (root !== openedFor.current) onClose() }, [root, onClose])

  const remotes = useMemo(() => list.filter(h => h.repo.kind === 'github' && h.api), [list])
  const [remoteSel, setRemoteSel] = useState('')
  const hosted = remotes.find(h => h.remote === remoteSel) ?? remotes.find(h => h.remote === current?.remote) ?? remotes[0] ?? null
  const remote = hosted?.remote ?? ''

  const infoKey = `${root}|${remote}|info`
  const infoLoad = useNetLoad<RepoInfo>(infoKey, remote ? opId => api.repositoryInfo(opId, remote) : null, 'prinfo')
  const own = hosted ? `${hosted.repo.owner}/${hosted.repo.name}` : ''
  const choices = repoChoices(own, infoLoad.value)
  const [repoSel, setRepoSel] = useState('')
  const repo = choices.includes(repoSel) ? repoSel : own

  const [state, setState] = useState<PrState>('open')
  const [tick, setTick] = useState(0)
  const listKey = `${root}|${remote}|${repo}|${state}|${tick}`
  // `more` = a Load more click (page, plus a counter so the same page can be asked again after a failure).
  // Everything about the list is dropped in the render where its key changed, so a list always starts at page 1.
  const [more, setMore] = useState<{ page: number; seq: number } | null>(null)
  const [acc, setAcc] = useState<PrList | null>(null)
  const [seenKey, setSeenKey] = useState(listKey)
  if (seenKey !== listKey) { setSeenKey(listKey); setMore(null); setAcc(null) }
  const page = seenKey === listKey && more ? more.page : 1
  const pageKey = `${listKey}|p${page}|${seenKey === listKey && more ? more.seq : 0}`
  const pageLoad = useNetLoad(pageKey, remote && repo ? opId => api.listPullRequests(opId, remote, repo, state, page) : null, 'prlist')
  useEffect(() => {
    if (pageLoad.value) setAcc(prev => accumulate(prev, listKey, page, pageLoad.value!))
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pageLoad.value])
  const items: PullRequest[] = acc && acc.key === listKey ? acc.items : []
  const hasMore = acc !== null && acc.key === listKey && acc.hasMore

  const [selSel, setSelSel] = useState<{ key: string; n: number } | null>(null)
  const selKey = `${root}|${remote}|${repo}|${state}`
  const number = selSel && selSel.key === selKey ? selSel.n : 0
  const [detailTry, setDetailTry] = useState(0)
  const detailLoad = useNetLoad<PullRequestDetail>(`${root}|${remote}|${repo}|#${number}|${tick}|${detailTry}`,
    number > 0 && remote ? opId => api.getPullRequest(opId, remote, repo, number) : null, 'prdetail')
  const detail = detailLoad.value && detailLoad.value.info.number === number ? detailLoad.value : null

  const [asking, setAsking] = useState(false)
  const [fetching, setFetching] = useState<{ branch: string; number: number; source: string } | null>(null)
  const source = number > 0 ? fetchSourceFor(repo, remotes) || cloneUrlFor(repo, infoLoad.value) : ''

  const open = (url: string) => { api.openUrl(url).catch(e => notify(errorMessage(e), 'error')) }
  const loadingList = pageLoad.loading
  const cancelAll = () => { pageLoad.cancel(); detailLoad.cancel(); infoLoad.cancel() }

  return (
    <Dialog xwide title={t('hosting.prs.title')} ignoreBackdropClick onClose={onClose} actions={<>
      {(loadingList || detailLoad.loading || infoLoad.loading) && <Button onClick={cancelAll}>{t('hosting.cancelLoading')}</Button>}
      <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
      {remotes.length === 0 && <MessageBar intent="info"><MessageBarBody>{t('hosting.noGithubRemote')}</MessageBarBody></MessageBar>}
      <div className="pr-bar">
        <Field label={t('hosting.remote')}>
          <Select value={remote} onChange={(_, d) => { setRemoteSel(d.value); setRepoSel('') }}>
            {remotes.map(h => <option key={h.remote} value={h.remote}>{h.remote}</option>)}
          </Select>
        </Field>
        <Field label={t('hosting.prs.repository')}>
          <Select value={repo} onChange={(_, d) => setRepoSel(d.value)}>
            {choices.map(c => <option key={c} value={c}>{c}</option>)}
          </Select>
        </Field>
        <Field label={t('hosting.prs.state')}>
          <Select value={state} onChange={(_, d) => setState(d.value as PrState)}>
            <option value="open">{t('hosting.prs.stateOpen')}</option><option value="closed">{t('hosting.prs.stateClosed')}</option><option value="all">{t('hosting.prs.stateAll')}</option>
          </Select>
        </Field>
        <Button onClick={() => setTick(n => n + 1)}>{t('hosting.refresh')}</Button>
        {infoLoad.loading && <Spinner size="tiny" label={t('hosting.create.loadingRepo')} />}
      </div>
      {infoLoad.error && <MessageBar intent="warning"><MessageBarBody className="remote-error">{infoLoad.error}</MessageBarBody></MessageBar>}
      <div className="pr-split">
        <div className="pr-list">
          {pageLoad.error && <MessageBar intent="error"><MessageBarBody className="remote-error">{pageLoad.error}</MessageBarBody></MessageBar>}
          {!loadingList && !pageLoad.error && items.length === 0 && remote && acc?.key === listKey && <Text className="muted">{t('hosting.prs.none')}</Text>}
          {items.map(p => {
            const label = prStateLabel(p)
            return (
              <div key={p.number} className={`pr-item${p.number === number ? ' selected' : ''}`} onClick={() => setSelSel({ key: selKey, n: p.number })}>
                <div className="pr-item-title"><span className="muted">#{p.number}</span> {p.title}</div>
                <div className="pr-item-meta">
                  <Badge size="small" appearance="tint" color={stateColor(label)}>{prBadge(t, p)}</Badge>
                  <span className="muted">{p.author} · {when(p.updated)}</span>
                </div>
              </div>
            )
          })}
          {loadingList && <Spinner size="tiny" label={t('hosting.prs.loadingList')} />}
          {hasMore && !loadingList && <Button onClick={() => setMore(m => ({ page: nextPage(acc, listKey), seq: (m?.seq ?? 0) + 1 }))}>{t('hosting.prs.loadMore')}</Button>}
        </div>
        <div className="pr-main">
          {number === 0 && <Text className="muted">{t('hosting.prs.select')}</Text>}
          {number > 0 && detailLoad.loading && <Spinner size="small" label={t('hosting.prs.loadingOne')} />}
          {number > 0 && detailLoad.error && <MessageBar intent="error"><MessageBarBody className="remote-error">{detailLoad.error}</MessageBarBody></MessageBar>}
          {number > 0 && !detailLoad.loading && !detailLoad.error && !detail && (
            <div className="pr-actions"><Text className="muted">{t('hosting.prs.notLoaded')}</Text><Button onClick={() => setDetailTry(n => n + 1)}>{t('common.retry')}</Button></div>
          )}
          {number > 0 && detailLoad.error && <div className="pr-actions"><Button onClick={() => setDetailTry(n => n + 1)}>{t('common.retry')}</Button></div>}
          {detail && <>
            <div className="pr-actions">
              <Button onClick={() => open(detail.info.url)}>{t('hosting.openInBrowser')}</Button>
              <Button appearance="primary" disabled={!source} title={source ? undefined : t('hosting.prs.noSource')}
                      onClick={() => setAsking(true)}>{t('hosting.prs.fetchToBranch')}</Button>
            </div>
            <Detail key={detail.info.number} detail={detail} onOpen={open} />
          </>}
        </div>
      </div>
      {asking && number > 0 && (
        <FetchBranchDialog number={number} onClose={() => setAsking(false)}
                           onStart={branch => { setAsking(false); setFetching({ branch, number, source }) }} />
      )}
      {fetching && (
        <ProgressDialog title={t('hosting.prs.fetchTitle', { number: fetching.number })}
                        start={opId => api.fetchPullRequest(opId, remote, fetching.source, fetching.number, fetching.branch)}
                        onSuccess={() => { notify(t('hosting.prs.fetched', { number: fetching.number, branch: fetching.branch }), 'info'); setTick(n => n + 1) }}
                        onClose={() => setFetching(null)} />
      )}
    </Dialog>
  )
}
