import { useState, type ReactElement, type ReactNode } from 'react'
import {
  Button, Checkbox, CounterBadge, Dropdown, Field as FField, Input, MessageBar, MessageBarBody, Option, SplitButton, Tooltip,
} from '@fluentui/react-components'
import { ArrowDownRegular, ArrowSyncRegular, ArrowUpRegular, CloudRegular } from '@fluentui/react-icons'
import { api, type FetchOptions, type OpResult, type PullOptions, type PushOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useCommand } from '../../state/hotkeys'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from './ProgressDialog'
import { RemotesDialog } from './RemotesDialog'
import { opOutcome } from '../branches/opOutcome'
import { reportOutcome } from '../branches/useOp'
import { FetchDialog } from './FetchDialog'
import { PullDialog } from './PullDialog'
import { pullTitle } from './pullForm'
import { useRemotes } from './remoteControls'
import './remote.css'

type Job = { title: string; start: (opId: string) => Promise<unknown>; onSuccess?: (r: any) => void }
type Panel = 'fetch' | 'pull' | 'push' | 'remotes' | null

function Field({ label, children }: { label: string; children: ReactElement }) {
  return <FField label={label}>{children}</FField>
}

function Check({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode }) {
  return <Checkbox checked={checked} onChange={(_, d) => onChange(!!d.checked)} label={<>{children}</>} />
}

const quickPushBase: PushOptions = {
  remote: '', branch: '', refspecs: [], allBranches: false, allTags: false, tagName: '',
  setUpstream: false, force: false, forceIfIncludes: false, tags: false, recurseSubmodules: '',
}

function PushOptionsDialog({ onClose, onGo }: { onClose: () => void; onGo: (o: PushOptions) => void }) {
  const { status } = useRepo()
  const remotes = useRemotes()
  const upstream = status?.upstream ?? ''
  const upstreamRemote = remotes.map(r => r.name).filter(n => upstream.startsWith(n + '/')).sort((a, b) => b.length - a.length)[0]
  const [o, setO] = useState<PushOptions>({
    remote: '', branch: status?.branch ?? '', refspecs: [], allBranches: false, allTags: false, tagName: '',
    setUpstream: !upstream, force: false, forceIfIncludes: false, tags: false, recurseSubmodules: '',
  })
  const remote = o.remote || upstreamRemote || (remotes.find(r => r.name === 'origin') ?? remotes[0])?.name || ''
  return (
    <Dialog title="Push" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" className={o.force ? 'remote-danger' : undefined} disabled={!remote} onClick={() => onGo({ ...o, remote })}>
        {o.force ? 'Force push' : 'Push'}</Button></>}>
      <div className="remote-form">
        <Field label="Remote">
          <Dropdown value={remote} selectedOptions={remote ? [remote] : []} onOptionSelect={(_, d) => setO({ ...o, remote: d.optionValue ?? '' })}>
            {remotes.map(r => <Option key={r.name} value={r.name}>{r.name}</Option>)}
          </Dropdown>
        </Field>
        <Field label="Branch"><Input value={o.branch} onChange={(_, d) => setO({ ...o, branch: d.value })} /></Field>
        <Check checked={o.setUpstream} onChange={setUpstream => setO({ ...o, setUpstream })}>Set as upstream (track) branch</Check>
        <Check checked={o.tags} onChange={tags => setO({ ...o, tags })}>Push tags</Check>
        <Check checked={o.force} onChange={force => setO({ ...o, force })}>Force with lease</Check>
        {o.force && <MessageBar intent="warning"><MessageBarBody>Overwrites the remote branch if it only contains commits you have seen. Use with care.</MessageBarBody></MessageBar>}
        {remotes.length === 0 && <MessageBar intent="error"><MessageBarBody>No remotes configured. Use “Remotes…” to add one.</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}

function Split({ label, title, icon, onMain, onOptions, badge = 0 }: {
  label: string; title: string; icon: ReactElement; onMain: () => void; onOptions: () => void; badge?: number
}) {
  return (
    <Tooltip content={title} relationship="description">
      <SplitButton appearance="subtle" icon={icon}
        primaryActionButton={{ onClick: onMain, 'aria-label': label }}
        menuButton={{ onClick: onOptions, title: `${label} options…`, 'aria-label': `${label} options…` }}>
        {badge > 0 && <CounterBadge size="small" count={badge} overflowCount={999} color="informative" />}
      </SplitButton>
    </Tooltip>
  )
}

export function RemoteToolbar() {
  const { status, notify } = useRepo()
  const [panel, setPanel] = useState<Panel>(null)
  const [job, setJob] = useState<Job | null>(null)

  const fetch = (o: FetchOptions) => setJob({ title: 'Fetch', start: id => api.fetch(id, o) })
  const pull = (o: PullOptions) => {
    const what = pullTitle(o.mode)
    setJob({ title: what, start: id => api.pull(id, o), onSuccess: (r: OpResult) => reportOutcome(notify, opOutcome(r, what)) })
  }
  const push = (o: PushOptions) => setJob({ title: 'Push', start: id => api.push(id, o) })
  const go = <O,>(fn: (o: O) => void) => (o: O) => { setPanel(null); fn(o) }
  const quickPush = () => push(status?.upstream
    ? { ...quickPushBase, remote: '', setUpstream: false }
    : { ...quickPushBase, remote: '', setUpstream: true })
  const quickPull = () => pull({ remote: '', url: '', branch: '', mode: '', autostash: false, prune: false })
  const free = !job && !panel
  useCommand('pull', free ? () => setPanel('pull') : null)
  useCommand('push', free ? () => setPanel('push') : null)
  useCommand('quickFetch', free ? () => fetch({ remote: '', prune: true, tags: false, unshallow: false }) : null)
  useCommand('quickPull', free ? quickPull : null)
  // Git Extensions' default for the F8 "pull or fetch" button is pull.
  useCommand('quickPullOrFetch', free ? quickPull : null)
  useCommand('quickPush', free ? quickPush : null)

  return (
    <div className="remote-toolbar">
      <Split label="Fetch" icon={<ArrowSyncRegular />} title="Fetch all remotes (prune) — Ctrl+Shift+Down" onMain={() => fetch({ remote: '', prune: true, tags: false, unshallow: false })} onOptions={() => setPanel('fetch')} />
      <Split label="Pull" icon={<ArrowDownRegular />} title="Pull from upstream — Ctrl+Shift+P / F8 (options: Ctrl+Down)" onMain={quickPull} badge={status?.behind ?? 0} onOptions={() => setPanel('pull')} />
      <Split label="Push" icon={<ArrowUpRegular />} title={`${status?.upstream ? `Push to ${status.upstream}` : 'Push and set upstream on origin'} — Ctrl+Shift+Up (options: Ctrl+Up)`}
        onMain={quickPush} badge={status?.ahead ?? 0}
        onOptions={() => setPanel('push')} />
      <Tooltip content="Manage remotes…" relationship="label">
        <Button appearance="subtle" icon={<CloudRegular />} onClick={() => setPanel('remotes')} />
      </Tooltip>

      {panel === 'fetch' && <FetchDialog onClose={() => setPanel(null)} onGo={go(fetch)} />}
      {panel === 'pull' && <PullDialog onClose={() => setPanel(null)} onGo={go(pull)} />}
      {panel === 'push' && <PushOptionsDialog onClose={() => setPanel(null)} onGo={go(push)} />}
      {panel === 'remotes' && <RemotesDialog onClose={() => setPanel(null)} />}
      {job && <ProgressDialog title={job.title} start={job.start} onSuccess={job.onSuccess} onClose={() => setJob(null)} />}
    </div>
  )
}
