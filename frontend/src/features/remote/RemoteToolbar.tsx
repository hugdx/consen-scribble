import { useRef, useState, type ReactElement } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, CounterBadge, SplitButton, Tooltip } from '@fluentui/react-components'
import { bgFetchLabel } from './bgFetchText'
import { ArrowDownRegular, ArrowSyncRegular, ArrowUpRegular, CloudRegular } from '@fluentui/react-icons'
import { api, errorMessage, type FetchOptions, type OpResult, type PullOptions, type PushOptions } from '../../api'
import { useCommand } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from './ProgressDialog'
import { RemotesDialog } from './RemotesDialog'
import { requestSubmoduleAutoUpdate } from '../submodules/SubmodulesShared'
import { opOutcome, type OpOutcome } from '../branches/opOutcome'
import { reportOutcome } from '../branches/useOp'
import { FetchDialog } from './FetchDialog'
import { PullDialog } from './PullDialog'
import { pullTitle } from './pullForm'
import { PushDialog } from './PushDialog'
import { pickDefaultRemote, useDefaultRemote } from './useDefaultRemote'
import './remote.css'

type Job = { title: string; start: (opId: string) => Promise<unknown>; onSuccess?: (r: any) => OpOutcome['kind'] | void }
type Panel = 'fetch' | 'pull' | 'push' | 'remotes' | null

const quickPushBase: PushOptions = {
  remote: '', branch: '', refspecs: [], allBranches: false, allTags: false, tagName: '',
  setUpstream: false, force: false, forceIfIncludes: false, tags: false, recurseSubmodules: '',
}

function Split({ label, title, icon, onMain, onOptions, badge = 0 }: {
  label: string; title: ReactElement; icon: ReactElement; onMain: () => void; onOptions: () => void; badge?: number
}) {
  const { t } = useTranslation()
  return (
    <Tooltip content={title} relationship="description">
      <SplitButton appearance="subtle" icon={icon}
        primaryActionButton={{ onClick: onMain, 'aria-label': label }}
        menuButton={{ onClick: onOptions, title: t('remote.toolbar.options', { label }), 'aria-label': t('remote.toolbar.options', { label }) }}>
        {badge > 0 && <CounterBadge size="small" count={badge} overflowCount={999} color="informative" />}
      </SplitButton>
    </Tooltip>
  )
}

export function RemoteToolbar() {
  const { t } = useTranslation()
  const { status, notify, bgFetch } = useRepo()
  const { defaultRemote } = useDefaultRemote()
  const [panel, setPanel] = useState<Panel>(null)
  const [job, setJob] = useState<Job | null>(null)

  const fetch = (o: FetchOptions) => setJob({ title: t('remote.fetch.title'), start: id => api.fetch(id, o) })
  const pull = (opts: PullOptions) => {
    const what = pullTitle(opts.mode) // English: opOutcome builds an English sentence
    const before = status?.headHash ?? ''
    setJob({ title: opts.mode === 'fetch' ? t('remote.fetch.title') : t('remote.pull.title'), start: id => api.pull(id, opts), onSuccess: (r: OpResult) => {
      const o = opOutcome(r, what)
      reportOutcome(notify, o)
      if (o.kind === 'ok' && opts.mode !== 'fetch') requestSubmoduleAutoUpdate(before)
      return o.kind
    } })
  }
  const push = (o: PushOptions) => setJob({ title: t('remote.push.title'), start: id => api.push(id, o) })
  const go = <O,>(fn: (o: O) => void) => (o: O) => { setPanel(null); fn(o) }
  // Plain `git push` when the branch has an upstream; otherwise push to the default remote and set the upstream.
  const pushing = useRef(false)
  const quickPush = async () => {
    if (pushing.current) return
    pushing.current = true
    try { await quickPushNow() } finally { pushing.current = false }
  }
  const quickPushNow = async () => {
    if (status?.detached) { notify(t('remote.toolbar.checkoutToPush'), 'error'); return }
    if (status?.upstream) { push(quickPushBase); return }
    try {
      const remote = pickDefaultRemote((await api.listRemotes() ?? []).map(r => r.name), '')
      if (!remote) { notify(t('remote.toolbar.noRemotes'), 'error'); return }
      push({ ...quickPushBase, remote, setUpstream: true })
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const quickPull = () => pull({ remote: '', url: '', branch: '', mode: '', autostash: false, prune: false })
  const bgText = bgFetchLabel(bgFetch, Math.floor(Date.now() / 1000))
  const fetchTitle = <span style={{ whiteSpace: 'pre-line' }}>{t('remote.toolbar.fetchTip') + (bgText ? '\n' + bgText : '')}</span>
  const free = !job && !panel
  useCommand('pull', free ? () => setPanel('pull') : null)
  useCommand('push', free ? () => setPanel('push') : null)
  useCommand('quickFetch', free ? () => fetch({ remote: '', prune: true, tags: false, unshallow: false }) : null)
  useCommand('quickPull', free ? quickPull : null)
  // Git Extensions' default for the F8 "pull or fetch" button is pull.
  useCommand('quickPullOrFetch', free ? quickPull : null)
  useCommand('quickPush', free ? () => { void quickPush() } : null)

  return (
    <div className="remote-toolbar">
      <Split label={t('remote.fetch.title')} title={fetchTitle}
        icon={<span className="remote-fetch-icon"><ArrowSyncRegular />{bgFetch?.error && <span className="remote-bg-error" />}</span>} onMain={() => fetch({ remote: '', prune: true, tags: false, unshallow: false })} onOptions={() => setPanel('fetch')} />
      <Split label={t('remote.pull.title')} icon={<ArrowDownRegular />} title={<>{t('remote.toolbar.pullTip')}</>} onMain={quickPull} badge={status?.behind ?? 0} onOptions={() => setPanel('pull')} />
      <Split label={t('remote.push.title')} icon={<ArrowUpRegular />} title={<>{status?.upstream ? t('remote.toolbar.pushTo', { upstream: status.upstream }) : t('remote.toolbar.pushSetUpstream', { remote: defaultRemote || t('remote.toolbar.defaultRemote') })}</>}
        onMain={() => { void quickPush() }} badge={status?.ahead ?? 0}
        onOptions={() => setPanel('push')} />
      <Tooltip content={t('remote.toolbar.manage')} relationship="label">
        <Button appearance="subtle" icon={<CloudRegular />} onClick={() => setPanel('remotes')} />
      </Tooltip>

      {panel === 'fetch' && <FetchDialog onClose={() => setPanel(null)} onGo={go(fetch)} />}
      {panel === 'pull' && <PullDialog onClose={() => setPanel(null)} onGo={go(pull)} />}
      {panel === 'push' && <PushDialog onClose={() => setPanel(null)} />}
      {panel === 'remotes' && <RemotesDialog onClose={() => setPanel(null)} />}
      {job && <ProgressDialog title={job.title} start={job.start} onSuccess={job.onSuccess} onClose={() => setJob(null)} />}
    </div>
  )
}
