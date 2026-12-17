import { useEffect, useState } from 'react'
import { Button, Field, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage, type Branch } from '../../api'
import { Dialog } from '../../components/Dialog'
import { UpstreamCombobox } from '../remote/UpstreamCombobox'
import { useRepo } from '../../state/repo'

/** Sets the upstream of a local branch (`git branch --set-upstream-to`); the value may be typed freely. */
export function UpstreamDialog({ branch, onClose }: { branch: string; onClose: () => void }) {
  const { refresh, notify } = useRepo()
  const [current, setCurrent] = useState<string | null>(null)
  const [draft, setDraft] = useState('')
  const [options, setOptions] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    api.listBranches().then(list => {
      if (!alive) return
      const all: Branch[] = list ?? []
      const cur = all.find(b => !b.isRemote && b.name === branch)?.upstream ?? ''
      setCurrent(cur); setDraft(cur)
      setOptions(all.filter(b => b.isRemote && !b.name.endsWith('/HEAD')).map(b => b.name))
    }).catch(e => { if (alive) { setCurrent(''); setError(errorMessage(e)) } })
    return () => { alive = false }
  }, [branch])

  const value = draft.trim()
  const valid = current !== null && value !== '' && value !== current
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (!valid || busy) return
    setBusy(true); setError('')
    try {
      await api.setUpstream(branch, value)
      notify(`${branch} now tracks ${value}`)
      refresh()
      onClose()
    } catch (e) {
      setError(errorMessage(e))
    } finally { setBusy(false) }
  }

  return (
    <Dialog title={`Set upstream of ${branch}`} ignoreBackdropClick onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>Cancel</Button>
        <Button appearance="primary" disabled={!valid || busy} onClick={() => void submit()}>Set</Button>
      </>}>
      <Field label="Upstream (remote-tracking branch)">
        {current !== null && (
          <UpstreamCombobox value={draft} options={options} disabled={busy} ariaLabel="Upstream" placeholder="origin/main"
                            onCommit={async v => { setDraft(v); return true }} />)}
      </Field>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}
