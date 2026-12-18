import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Spinner, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'

/** Edit the message of an existing commit; the commits after it are rebased. */
export function RewordDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { status } = useRepo()
  const op = useOp()
  const [message, setMessage] = useState<string | null>(null)
  const [loadError, setLoadError] = useState('')
  const [busy, setBusy] = useState(false)
  const short = hash.slice(0, 7)

  useEffect(() => {
    let live = true
    api.getCommitDetail(hash).then(d => {
      if (live) setMessage(d.commit.subject + (d.commit.body ? '\n\n' + d.commit.body : ''))
    }, e => { if (live) setLoadError(errorMessage(e)) })
    return () => { live = false }
  }, [hash])

  const isHead = status?.headHash === hash
  const ready = message !== null
  const submit = async () => {
    if (message === null || !message.trim() || busy) return
    setBusy(true)
    const res = await op(() => api.rewordCommit(hash, message), 'Reword' /* English: opOutcome builds an English sentence */)
    setBusy(false)
    if (res !== undefined) onClose() // on a refusal the dialog stays so the typed message is kept
  }

  return (
    <Dialog wide title={t('rebase.reword.title', { short })} ignoreBackdropClick onClose={() => { if (!busy) onClose() }} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ready || !message.trim() || busy} icon={busy ? <Spinner size="tiny" /> : undefined} onClick={() => void submit()}>{t('rebase.reword.button')}</Button></>}>
      {!ready && !loadError && <Spinner size="tiny" label={t('rebase.loadingMessage')} />}
      {loadError && <Text className="muted">{loadError}</Text>}
      {ready && (
        <Field label={t('rebase.reword.message')}>
          <Textarea rows={10} autoFocus resize="vertical" style={{ fontFamily: 'var(--mono)' }}
                    value={message} onChange={(_, d) => setMessage(d.value)} />
        </Field>
      )}
      {!isHead && <Text size={200} className="muted">{t('rebase.reword.note')}</Text>}
    </Dialog>
  )
}
