import { useEffect, useMemo, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Select, Spinner, Text, Textarea } from '@fluentui/react-components'
import { api, EMPTY_LOG_FILTERS, errorMessage } from '../../api'
import type { Branch, Outgoing, PullRequest, PullRequestInput, RepoInfo } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { PushDialog } from '../remote/PushDialog'
import { accountForApi, accountLabel, baseRefFor, defaultPrTitle, fetchSourceFor, prHeadState } from './hostingText'
import { useAccounts, useCancellableOp, useCloseOnRootChange } from './hostingHooks'
import { OutgoingPreview } from './OutgoingPreview'
import { repoChoices } from './prText'
import { useHostedRemotes } from './useHostedRemotes'
import { useNetLoad } from './useNetLoad'
import './hosting.css'
import { Trans, useTranslation } from 'react-i18next'

/** Create a pull request in two steps: the form, then the exact request for review. */
export function CreatePullRequestDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { root, status, notify } = useRepo()
  useCloseOnRootChange(onClose)
  const { list, current } = useHostedRemotes()
  const { accounts, loaded: accountsLoaded, error: accountsError } = useAccounts()
  const remotes = useMemo(() => list.filter(h => h.repo.kind === 'github' && h.api), [list])
  const [remoteSel, setRemoteSel] = useState('')
  const hosted = remotes.find(h => h.remote === remoteSel) ?? remotes.find(h => h.remote === current?.remote) ?? remotes[0] ?? null
  const remote = hosted?.remote ?? ''
  const own = hosted ? `${hosted.repo.owner}/${hosted.repo.name}` : ''

  const info = useNetLoad<RepoInfo>(`${root}|${remote}|info`, remote ? opId => api.repositoryInfo(opId, remote) : null, 'prinfo')
  const choices = repoChoices(own, info.value)
  const [baseRepoSel, setBaseRepoSel] = useState('')
  const baseRepo = choices.includes(baseRepoSel) ? baseRepoSel : own
  const baseInfo = info.value && info.value.fullName.toLowerCase() === baseRepo.toLowerCase() ? info.value : info.value?.parent ?? null
  const [baseSel, setBaseSel] = useState<{ repo: string; branch: string } | null>(null)
  const base = baseSel && baseSel.repo === baseRepo ? baseSel.branch : baseInfo?.defaultBranch ?? ''

  const [branches, setBranches] = useState<Branch[] | null>(null)
  const [branchTick, setBranchTick] = useState(0)
  const [branchError, setBranchError] = useState('')
  useEffect(() => {
    let alive = true
    api.listBranches()
      .then(b => { if (alive) { setBranches(b ?? []); setBranchError('') } })
      .catch(e => { if (alive) { setBranches([]); setBranchError(errorMessage(e)) } })
    return () => { alive = false }
  }, [root, branchTick])
  const locals = useMemo(() => (branches ?? []).filter(b => !b.isRemote).map(b => b.name), [branches])
  const [headSel, setHeadSel] = useState('')
  const head = locals.includes(headSel) ? headSel : status && !status.detached && locals.includes(status.branch) ? status.branch : locals[0] ?? ''

  // The title is only a suggestion: the commits of head that base does not have, else the branch name.
  const baseRemote = baseRepo === own ? remote : fetchSourceFor(baseRepo, remotes)
  const baseRef = baseRemote ? baseRefFor(branches ?? [], baseRemote, base) : ''
  const [suggest, setSuggest] = useState<{ key: string; title: string } | null>(null)
  const suggestKey = `${root}|${head}|${baseRef}`
  useEffect(() => {
    if (!head || branches === null) return
    let alive = true
    const fallback = defaultPrTitle(head, [])
    const done = (title: string) => { if (alive) setSuggest({ key: suggestKey, title }) }
    if (!baseRef) { done(fallback); return () => { alive = false } }
    api.getLog({ ...EMPTY_LOG_FILTERS, skip: 0, limit: 20, allRefs: false, revision: `${baseRef}..${head}`, path: '', search: '' })
      .then(page => done(defaultPrTitle(head, page.rows.map(r => r.commit.subject))))
      .catch(() => done(fallback)) // a suggestion only: the title field stays editable
    return () => { alive = false }
  }, [suggestKey, head, baseRef, branches])
  const [titleSel, setTitleSel] = useState<{ key: string; value: string } | null>(null)
  const title = titleSel && titleSel.key === `${root}|${head}` ? titleSel.value : suggest && suggest.key === suggestKey ? suggest.title : ''
  const [body, setBody] = useState('')
  const [draft, setDraft] = useState(false)

  const headState = branches && head && remote ? prHeadState(branches, head, remote) : null
  const [pushing, setPushing] = useState(false)

  const [plan, setPlan] = useState<{ remote: string; input: PullRequestInput; outgoing: Outgoing } | null>(null)
  const [error, setError] = useState('')
  const [planning, setPlanning] = useState(false)
  const [created, setCreated] = useState<PullRequest | null>(null)
  const op = useCancellableOp()

  const account = hosted ? accountForApi(accounts, hosted.repo.apiUrl) : null
  const [baseOwner, baseName] = baseRepo.split('/')
  const input: PullRequestInput = { baseOwner: baseOwner ?? '', baseName: baseName ?? '', title, body, head, base, draft }
  const ready = !!remote && !!head && !!base && !!title.trim() && !planning && !info.loading

  const next = async () => {
    if (!ready) return
    setError(''); setPlanning(true)
    try { setPlan({ remote, input, outgoing: await api.planPullRequest(remote, input) }) } catch (e) { setError(errorMessage(e)) } finally { setPlanning(false) }
  }
  const create = async () => {
    if (!plan || op.busy) return
    setError('')
    const res = await op.send('createpr', opId => api.createPullRequest(opId, plan.remote, plan.input, plan.outgoing))
    if (res.ok) setCreated(res.value)
    else setError(res.error)
  }
  const open = (url: string) => { api.openUrl(url).catch(e => notify(errorMessage(e), 'error')) }
  const guard = op.busy ? () => {} : onClose

  if (created) {
    return (
      <Dialog title={t('hosting.create.doneTitle')} ignoreBackdropClick onClose={onClose} actions={<>
        <Button onClick={() => open(created.url)}>{t('hosting.openInBrowser')}</Button>
        <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
        <Text><Trans i18nKey="hosting.create.created" values={{ number: created.number }} components={[<b key="number" />]} /></Text>
        <Text className="muted">{created.title}</Text>
      </Dialog>
    )
  }

  if (plan) {
    const noToken = accountsLoaded && !account
    return (
      <Dialog title={t('hosting.create.reviewTitle')} ignoreBackdropClick onClose={guard} actions={<>
        {op.busy && <Spinner size="tiny" />}
        {op.busy ? <Button onClick={op.cancel}>{t('common.cancel')}</Button> : <Button onClick={() => { setPlan(null); setError('') }}>{t('hosting.back')}</Button>}
        <Button appearance="primary" disabled={op.busy || !account} onClick={create}
                title={noToken ? t('hosting.addTokenFirstTip') : undefined}>{t('hosting.menu.createButton')}</Button></>}>
        <Text>{t('hosting.fork.sentToGithub')}</Text>
        <OutgoingPreview outgoing={plan.outgoing} account={account ? accountLabel(account) : ''} />
        {noToken && <MessageBar intent="warning"><MessageBarBody>{t('hosting.addTokenFirst')}</MessageBarBody></MessageBar>}
        {accountsError && <MessageBar intent="warning"><MessageBarBody className="remote-error">{accountsError}</MessageBarBody></MessageBar>}
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      </Dialog>
    )
  }

  return (
    <Dialog title={t('hosting.create.title')} ignoreBackdropClick onClose={planning ? () => {} : onClose} actions={<>
      <Button disabled={planning} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ready} onClick={next}>{t('hosting.next')}</Button></>}>
      <div className="remote-form">
        {remotes.length === 0 && <MessageBar intent="info"><MessageBarBody>{t('hosting.noGithubRemote')}</MessageBarBody></MessageBar>}
        <div className="pr-bar">
          <Field label={t('hosting.create.remoteField')}>
            <Select value={remote} onChange={(_, d) => { setRemoteSel(d.value); setBaseRepoSel('') }}>
              {remotes.map(h => <option key={h.remote} value={h.remote}>{h.remote}</option>)}
            </Select>
          </Field>
          <Field label={t('hosting.create.baseRepo')}>
            <Select value={baseRepo} onChange={(_, d) => setBaseRepoSel(d.value)}>
              {choices.map(c => <option key={c} value={c}>{c}</option>)}
            </Select>
          </Field>
          <Field label={t('hosting.create.baseBranch')}>
            <Input value={base} onChange={(_, d) => setBaseSel({ repo: baseRepo, branch: d.value })} onKeyDown={enterToSubmit(next)} />
          </Field>
          <Field label={t('hosting.create.headBranch')}>
            <Select value={head} onChange={(_, d) => setHeadSel(d.value)}>
              {locals.map(b => <option key={b} value={b}>{b}</option>)}
            </Select>
          </Field>
        </div>
        {info.loading && <Spinner size="tiny" label={t('hosting.create.loadingRepo')} />}
        {info.error && <MessageBar intent="warning"><MessageBarBody className="remote-error">{info.error}</MessageBarBody></MessageBar>}
        {branchError && <MessageBar intent="error"><MessageBarBody className="remote-error">{branchError}</MessageBarBody></MessageBar>}
        {headState && headState.kind !== 'ok' && (
          <MessageBar intent="warning"><MessageBarBody>
            {headState.kind === 'missing' ? t('hosting.create.notOnRemote', { head, remote }) : t('hosting.create.notPushed', { count: headState.ahead, head, remote })}
          </MessageBarBody></MessageBar>
        )}
        <div className="pr-actions">
          <Button disabled={!head || !remote} onClick={() => setPushing(true)}>{t('hosting.create.push')}</Button>
          <Button onClick={() => setBranchTick(n => n + 1)}>{t('hosting.refresh')}</Button>
        </div>
        <Field label={t('hosting.create.titleField')}>
          <Input value={title} onChange={(_, d) => setTitleSel({ key: `${root}|${head}`, value: d.value })} onKeyDown={enterToSubmit(next)} />
        </Field>
        <Field label={t('hosting.create.description')}>
          <Textarea rows={6} value={body} onChange={(_, d) => setBody(d.value)} />
        </Field>
        <Checkbox label={t('hosting.create.draft')} checked={draft} onChange={(_, d) => setDraft(!!d.checked)} />
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      </div>
      {pushing && <PushDialog initial={{ remote, branch: head }} onClose={() => { setPushing(false); setBranchTick(n => n + 1) }} />}
    </Dialog>
  )
}
