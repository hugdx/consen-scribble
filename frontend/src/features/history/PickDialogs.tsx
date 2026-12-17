import { useState } from 'react'
import { Button, Checkbox, Radio, RadioGroup, Spinner, Text } from '@fluentui/react-components'
import { api, type Commit, type OpResult } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'
import { newestFirst, oldestFirst } from './selection'

/**
 * Shared layout of the cherry-pick and revert dialogs: the commits in the order
 * they will be applied, "-n", "-x" (cherry-pick only) and, when a merge commit
 * is among them, which parent is the mainline.
 */
function PickDialog({ kind, commits, onClose }: { kind: 'cherry-pick' | 'revert'; commits: Commit[]; onClose: () => void }) {
  const { status } = useRepo()
  const op = useOp()
  const [noCommit, setNoCommit] = useState(false)
  const [recordOrigin, setRecordOrigin] = useState(false)
  const [mainline, setMainline] = useState(1)
  const [busy, setBusy] = useState(false)

  // `commits` come in grid order; the order of application never follows the click order.
  const asRows = commits.map(commit => ({ commit }))
  const order = kind === 'cherry-pick' ? oldestFirst : newestFirst
  const hashes = order(asRows, commits.map(c => c.hash))
  const byHash = new Map(commits.map(c => [c.hash, c]))
  const ordered = hashes.map(h => byHash.get(h)!)
  const maxParents = commits.reduce((m, c) => Math.max(m, c.parents.length), 0)
  const hasMerge = maxParents >= 2
  const mergeCommit = commits.find(c => c.parents.length === maxParents)
  const label = kind === 'cherry-pick' ? 'Cherry-pick' : 'Revert'
  const noun = commits.length === 1 ? 'commit' : 'commits'
  const target = status && !status.detached && status.branch ? status.branch : 'HEAD (detached)'

  const submit = async () => {
    if (busy) return
    setBusy(true)
    const main = hasMerge ? mainline : 0
    const run = (): Promise<OpResult> => kind === 'cherry-pick'
      ? api.cherryPick({ commits: hashes, recordOrigin: recordOrigin && !noCommit, noCommit, mainline: main })
      : api.revert({ commits: hashes, noCommit, mainline: main })
    const res = await op(run, label)
    setBusy(false)
    if (res !== undefined) onClose() // on a refusal the dialog stays open
  }

  return (
    <Dialog wide title={`${label} ${commits.length} ${noun}`} ignoreBackdropClick onClose={() => { if (!busy) onClose() }} actions={<>
      <Button disabled={busy} onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={busy || commits.length === 0} icon={busy ? <Spinner size="tiny" /> : undefined}
              onClick={() => void submit()}>{label}</Button></>}>
      <div className="pick-list">
        {ordered.map(c => <div key={c.hash} className="pick-row"><code>{c.shortHash}</code> {c.subject}</div>)}
      </div>
      <Text size={200} className="muted">
        {kind === 'cherry-pick' ? `Applied in this order onto ${target}` : `Reverted in this order (newest first) on ${target}`}
      </Text>
      <Checkbox label="Do not commit (-n)" checked={noCommit} disabled={busy} onChange={(_, d) => setNoCommit(!!d.checked)} />
      {kind === 'cherry-pick' && (
        <Checkbox label="Add 'cherry picked from' line (-x)" checked={recordOrigin && !noCommit} disabled={noCommit || busy}
                  onChange={(_, d) => setRecordOrigin(!!d.checked)} />
      )}
      {hasMerge && mergeCommit && (
        <div>
          <Text weight="semibold" block>Parent to diff against (mainline)</Text>
          <RadioGroup value={String(mainline)} disabled={busy} onChange={(_, d) => setMainline(Number(d.value))}>
            {Array.from({ length: maxParents }, (_, i) => i + 1).map(n => (
              <Radio key={n} value={String(n)} label={`Parent ${n} — ${mergeCommit.parents[n - 1].slice(0, 7)}`} />
            ))}
          </RadioGroup>
          <Text size={200} className="muted">Used for merge commits; other commits ignore it</Text>
        </div>
      )}
    </Dialog>
  )
}

export function CherryPickDialog({ commits, onClose }: { commits: Commit[]; onClose: () => void }) {
  return <PickDialog kind="cherry-pick" commits={commits} onClose={onClose} />
}

export function RevertDialog({ commits, onClose }: { commits: Commit[]; onClose: () => void }) {
  return <PickDialog kind="revert" commits={commits} onClose={onClose} />
}
