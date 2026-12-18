import { useMemo, useState } from 'react'
import { Button, Field, MessageBar, MessageBarBody, Select, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { UpstreamPlan } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useCloseOnRootChange } from './hostingHooks'
import { useHostedRemotes } from './useHostedRemotes'
import { useNetLoad } from './useNetLoad'
import './hosting.css'

/** Adds the "upstream" remote that points to the parent of a fork. */
export function AddUpstreamDialog({ onClose }: { onClose: () => void }) {
  const { root, run } = useRepo()
  useCloseOnRootChange(onClose)
  const { list, current } = useHostedRemotes()
  const github = useMemo(() => list.filter(h => h.repo.kind === 'github' && h.api), [list])
  const [remoteSel, setRemoteSel] = useState('')
  const remote = (github.find(h => h.remote === remoteSel) ?? github.find(h => h.remote === current?.remote) ?? github[0])?.remote ?? ''
  const plan = useNetLoad<UpstreamPlan>(`${root}|${remote}|upstream`, remote ? opId => api.upstreamPlan(opId, remote) : null, 'upstream')
  const [adding, setAdding] = useState(false)
  const [error, setError] = useState('')
  const p = plan.value

  const add = async () => {
    if (!p || p.exists || adding) return
    setError(''); setAdding(true)
    const res = await run(async () => {
      try { await api.addRemote(p.name, p.url); return { error: '' } } catch (e) { return { error: errorMessage(e) } }
    })
    setAdding(false)
    if (!res) return // refused while another command runs (already shown)
    if (res.error) setError(res.error)
    else onClose()
  }

  return (
    <Dialog title="Add upstream remote" ignoreBackdropClick onClose={adding ? () => {} : onClose} actions={<>
      {plan.loading && <Button onClick={plan.cancel}>Cancel loading</Button>}
      <Button onClick={onClose} disabled={adding}>{p && !p.exists ? 'Cancel' : 'Close'}</Button>
      {p && !p.exists && <Button appearance="primary" disabled={adding} onClick={add}>Add</Button>}</>}>
      <div className="remote-form">
        {github.length === 0 && <MessageBar intent="info"><MessageBarBody>No GitHub remote with API access.</MessageBarBody></MessageBar>}
        {github.length > 1 && (
          <Field label="Remote">
            <Select value={remote} onChange={(_, d) => { setRemoteSel(d.value); setError('') }}>
              {github.map(h => <option key={h.remote} value={h.remote}>{h.remote}</option>)}
            </Select>
          </Field>
        )}
        {plan.loading && <Spinner size="tiny" label="Looking up the parent repository…" />}
        {plan.error && <MessageBar intent="error"><MessageBarBody className="remote-error">{plan.error}</MessageBarBody></MessageBar>}
        {p && p.exists && <Text>A remote already points to {p.parent}.</Text>}
        {p && !p.exists && <Text>Add remote "{p.name}" → {p.url}?</Text>}
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
