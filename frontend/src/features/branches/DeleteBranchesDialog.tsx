import { useEffect, useState } from 'react'
import { Button, Checkbox, MessageBar, MessageBarBody, Spinner } from '@fluentui/react-components'
import { api, errorMessage, type BranchDeleteFailure } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import './branches.css'

/**
 * Deletes several local branches. `merged` badges come from `git branch --merged` and are information
 * only: the UI never decides force. Without the Force box git decides; branches it refuses as unmerged
 * stay checked and the Force box is offered. Only a forced delete goes through the btn-danger confirm,
 * which lists the selected branches that are unmerged (badge, or refused by git in the previous round).
 */
export function DeleteBranchesDialog({ initial, onClose }: { initial: string[]; onClose: () => void }) {
  const { refresh, notify } = useRepo()
  const [names, setNames] = useState<string[] | null>(null)
  const [merged, setMerged] = useState<Set<string>>(new Set())
  const [checked, setChecked] = useState<Set<string>>(new Set(initial))
  const [force, setForce] = useState(false)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [loadError, setLoadError] = useState('')
  const [failed, setFailed] = useState<BranchDeleteFailure[]>([])
  const askForce = useConfirm('forceDeleteBranch')
  const dontAskForce = useDontAskAgain('forceDeleteBranch')

  useEffect(() => {
    let alive = true
    api.listBranches().then(list => {
      if (!alive) return
      const local = (list ?? []).filter(b => !b.isRemote && !b.isCurrent).map(b => b.name)
      setNames(local)
      setChecked(c => new Set([...c].filter(n => local.includes(n))))
    }).catch(e => { if (alive) { setNames([]); setLoadError(errorMessage(e)) } })
    loadMerged(() => alive)
    return () => { alive = false }
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  // Badges only; a failure leaves the list without them.
  const loadMerged = (alive: () => boolean) => {
    api.mergedBranches('').then(m => { if (alive()) setMerged(new Set(m ?? [])) }).catch(() => { if (alive()) setMerged(new Set()) })
  }

  const selected = (names ?? []).filter(n => checked.has(n))
  const refused = new Set(failed.filter(f => f.unmerged).map(f => f.name))
  const unmerged = selected.filter(n => !merged.has(n) || refused.has(n))
  const valid = selected.length > 0
  const close = () => { if (!busy) onClose() }
  const toggle = (n: string, on: boolean) => setChecked(c => { const s = new Set(c); if (on) s.add(n); else s.delete(n); return s })

  const submit = async () => {
    if (!valid || busy) return
    const useForce = force
    setBusy(true)
    try {
      const res = await api.deleteBranches(selected, useForce)
      const deleted = res.deleted ?? [], fails = res.failed ?? []
      if (deleted.length > 0) notify(`Deleted ${deleted.length} branch${deleted.length === 1 ? '' : 'es'}`)
      refresh()
      if (deleted.length > 0) loadMerged(() => true)
      if (fails.length === 0) { onClose(); return }
      const gone = new Set(deleted)
      setNames(ns => (ns ?? []).filter(n => !gone.has(n)))
      const stillUnmerged = fails.filter(f => f.unmerged).map(f => f.name)
      setChecked(new Set(!useForce && stillUnmerged.length > 0 ? stillUnmerged : fails.map(f => f.name)))
      setFailed(fails)
      setConfirm(false)
    } catch (e) {
      setFailed([{ name: '', error: errorMessage(e), unmerged: false }])
      setConfirm(false)
    } finally { setBusy(false) }
  }

  if (confirm) return (
    <Dialog title="Delete branches" wide ignoreBackdropClick onClose={close}
      actions={<>
        <Button disabled={busy} onClick={() => setConfirm(false)}>Back</Button>
        <Button appearance="primary" className="btn-danger" disabled={busy} onClick={() => { dontAskForce.commit(); void submit() }}>Force delete</Button>
      </>}>
      {unmerged.length > 0
        ? <>
            <div>These branches are not merged; their unmerged commits will be lost:</div>
            <ul className="delete-branches-list">{unmerged.map(n => <li key={n}>{n}</li>)}</ul>
          </>
        : <div>Force delete {selected.length} branch{selected.length === 1 ? '' : 'es'} (-D)?</div>}
      {dontAskForce.checkbox && <div style={{ marginTop: 10 }}>{dontAskForce.checkbox}</div>}
    </Dialog>)

  return (
    <Dialog title="Delete branches" wide ignoreBackdropClick onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>Cancel</Button>
        <Button appearance="primary" className="btn-danger" disabled={!valid || busy}
                onClick={() => force ? askForce(() => setConfirm(true), () => void submit()) : void submit()}>Delete</Button>
      </>}>
      {names === null && <Spinner size="small" label="Loading branches…" />}
      {loadError && <MessageBar intent="error"><MessageBarBody className="remote-error">{loadError}</MessageBarBody></MessageBar>}
      {failed.length > 0 && (
        <MessageBar intent="error"><MessageBarBody className="remote-error">
          {failed.map(f => f.name ? `${f.name}: ${f.error}` : f.error).join('\n')}
        </MessageBarBody></MessageBar>)}
      {names !== null && names.length === 0 && !loadError && <div>No other local branches.</div>}
      <div className="delete-branches-pick">
        {(names ?? []).map(n => (
          <Checkbox key={n} checked={checked.has(n)} disabled={busy} onChange={(_, d) => toggle(n, !!d.checked)}
                    label={<span className="delete-branches-name">{n}{merged.has(n) && <span className="delete-branches-merged">merged</span>}</span>} />))}
      </div>
      <Checkbox checked={force} disabled={busy} onChange={(_, d) => setForce(!!d.checked)}
                label="Force delete unmerged branches (-D)" />
    </Dialog>
  )
}
