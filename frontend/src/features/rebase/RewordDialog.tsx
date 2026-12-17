import { useEffect, useState } from 'react'
import { Button, Field, Spinner, Text, Textarea } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'

/** Edit the message of an existing commit; the commits after it are rebased. */
export function RewordDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { status } = useRepo()
  const op = useOp()
  const [message, setMessage] = useState<string | null>(null)
  const [loadError, setLoadError] = useState('')
  const short = hash.slice(0, 7)

  useEffect(() => {
    let live = true
    api.getCommitDetail(hash).then(d => {
      if (live) setMessage(d.commit.subject + (d.commit.body ? '\n\n' + d.commit.body : ''))
    }, e => { if (live) setLoadError(String(e?.message ?? e)) })
    return () => { live = false }
  }, [hash])

  const isHead = status?.headHash === hash
  const ready = message !== null
  const submit = () => {
    if (message === null || !message.trim()) return
    onClose()
    void op(() => api.rewordCommit(hash, message), 'Reword')
  }

  return (
    <Dialog wide title={`Reword ${short}`} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={!ready || !message.trim()} onClick={submit}>Reword</Button></>}>
      {!ready && !loadError && <Spinner size="tiny" label="Loading message…" />}
      {loadError && <Text className="muted">{loadError}</Text>}
      {ready && (
        <Field label="Commit message">
          <Textarea rows={10} autoFocus resize="vertical" style={{ fontFamily: 'var(--mono)' }}
                    value={message} onChange={(_, d) => setMessage(d.value)} />
        </Field>
      )}
      {!isHead && <Text size={200} className="muted">The commits after it are rebased; local changes are stashed and restored.</Text>}
    </Dialog>
  )
}
