import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Spinner, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'

/** Message for a squash! (optional) or amend! (the replacement message) fixup commit. */
export function FixupMessageDialog({ hash, kind, onClose }: { hash: string; kind: 'squash' | 'amend'; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [original, setOriginal] = useState<string | null>(kind === 'amend' ? null : '')
  const [message, setMessage] = useState('')
  const [loadError, setLoadError] = useState('')
  const [busy, setBusy] = useState(false)
  const short = hash.slice(0, 7)

  useEffect(() => {
    if (kind !== 'amend') return
    let live = true
    api.getCommitDetail(hash).then(d => {
      if (!live) return
      const m = d.commit.subject + (d.commit.body ? '\n\n' + d.commit.body : '')
      setOriginal(m); setMessage(m)
    }, e => { if (live) setLoadError(errorMessage(e)) })
    return () => { live = false }
  }, [hash, kind])

  const ready = original !== null
  const blank = kind === 'amend' && !message.trim()
  const submit = async () => {
    if (!ready || blank || busy) return
    setBusy(true)
    // An unchanged prefilled message is sent as '' (git then reuses the commit's own message).
    const sent = kind === 'amend' && message === original ? '' : message
    const ok = await run(async () => { await api.createFixupCommit(hash, kind, sent); return true })
    setBusy(false)
    if (ok) { notify(t('rebase.fixup.created', { kind })); onClose() }
  }

  return (
    <Dialog wide title={t('rebase.fixup.title', { kind, short })} ignoreBackdropClick onClose={() => { if (!busy) onClose() }} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!ready || blank || busy} icon={busy ? <Spinner size="tiny" /> : undefined} onClick={() => void submit()}>{t('rebase.fixup.create')}</Button></>}>
      {!ready && !loadError && <Spinner size="tiny" label={t('rebase.loadingMessage')} />}
      {loadError && <Text className="muted">{loadError}</Text>}
      {ready && (
        <Field label={kind === 'amend' ? t('rebase.fixup.newMessage') : t('rebase.fixup.messageOptional')}>
          <Textarea rows={kind === 'amend' ? 10 : 6} autoFocus resize="vertical" style={{ fontFamily: 'var(--mono)' }}
                    value={message} onChange={(_, d) => setMessage(d.value)} />
        </Field>
      )}
      {kind === 'amend' && !loadError && <Text size={200} className="muted">{t('rebase.fixup.note')}</Text>}
    </Dialog>
  )
}
