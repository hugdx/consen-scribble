import { useState } from 'react'
import { Button, Checkbox, Radio, RadioGroup, Spinner, Text } from '@fluentui/react-components'
import { api, type Commit, type OpResult } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'
import { mainlineMax, newestFirst, oldestFirst } from './selection'

/**
 * Shared layout of the cherry-pick and revert dialogs: the commits in the order
 * they will be applied, "-n", "-x" (cherry-pick only) and, when a merge commit
 * is among them, which parent is the mainline.
 */
function PickDialog({ kind, commits, onClose, onDone }: { kind: 'cherry-pick' | 'revert'; commits: Commit[]; onClose: () => void; onDone?: () => void }) {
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
  const merges = commits.filter(c => c.parents.length >= 2)
  const maxParents = merges.reduce((m, c) => Math.max(m, c.parents.length), 0)
  const allowed = mainlineMax(commits) // highest parent number valid for every selected commit
  const hasMerge = merges.length > 0
  const mixed = hasMerge && merges.length < commits.length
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
    if (res !== undefined) { onDone?.(); onClose() } // on a refusal the dialog stays open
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
      {hasMerge && (
        <div>
          <Text weight="semibold" block>Parent to diff against (mainline)</Text>
          <RadioGroup value={String(mainline)} disabled={busy} onChange={(_, d) => setMainline(Number(d.value))}>
            {Array.from({ length: maxParents }, (_, i) => i + 1).map(n => (
              <Radio key={n} value={String(n)} disabled={n > allowed}
                     label={merges.length === 1 ? `Parent ${n} — ${merges[0].parents[n - 1].slice(0, 7)}` : `Parent ${n}`} />
            ))}
          </RadioGroup>
          {allowed < maxParents && <Text size={200} className="muted">
            {mixed ? 'Only parent 1 is valid when the selection mixes merge and non-merge commits'
              : `Only parents 1 to ${allowed} exist in every selected merge commit`}</Text>}
        </div>
      )}
    </Dialog>
  )
}

export function CherryPickDialog({ commits, onClose, onDone }: { commits: Commit[]; onClose: () => void; onDone?: () => void }) {
  return <PickDialog kind="cherry-pick" commits={commits} onClose={onClose} onDone={onDone} />
}

export function RevertDialog({ commits, onClose, onDone }: { commits: Commit[]; onClose: () => void; onDone?: () => void }) {
  return <PickDialog kind="revert" commits={commits} onClose={onClose} onDone={onDone} />
}
