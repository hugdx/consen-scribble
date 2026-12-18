import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Dropdown, Input, Label, Option, Textarea } from '@fluentui/react-components'
import { TagRegular } from '@fluentui/react-icons'
import { api, errorMessage, type TagKind } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useDefaultRemote } from '../remote/useDefaultRemote'
import { useRepo } from '../../state/repo'

const KINDS: readonly TagKind[] = ['lightweight', 'annotated', 'signed', 'signedKey']

/**
 * Create a tag at the commit picked in the history (Git Extensions layout):
 * name, kind (lightweight / annotated / GPG-signed), optional key id and
 * message, and optionally push the new tag to the default remote.
 */
export function CreateTagDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const { defaultRemote: remote } = useDefaultRemote()
  const [name, setName] = useState('')
  const [kind, setKind] = useState<TagKind>('lightweight')
  const [keyId, setKeyId] = useState('')
  const [message, setMessage] = useState('')
  const [push, setPush] = useState(false)
  const [busy, setBusy] = useState(false)
  const [pushing, setPushing] = useState('') // name of the created tag being pushed

  if (pushing) {
    return <ProgressDialog title={t('history.tag.pushTitle')} start={id => api.pushTag(id, remote, pushing)}
                           onSuccess={() => notify(t('history.tag.pushed', { tag: pushing, remote }))} onClose={onClose} />
  }

  const needsMessage = kind !== 'lightweight'
  const ok = name.trim() !== '' && (!needsMessage || message.trim() !== '') && (kind !== 'signedKey' || keyId.trim() !== '')

  const submit = async () => {
    if (!ok || busy) return
    const tag = name.trim()
    setBusy(true)
    try {
      await api.createTag({ name: tag, ref: hash, kind, keyId: keyId.trim(), message: needsMessage ? message : '' })
    } catch (e) {
      notify(errorMessage(e), 'error') // stay open: fix the name / key and retry
      setBusy(false)
      return
    }
    refresh()
    if (push && remote) setPushing(tag)
    else { notify(t('history.tag.created', { tag })); onClose() }
  }

  return (
    <Dialog title={t('history.tag.title')} onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
      <Button appearance="primary" icon={<TagRegular />} disabled={!ok || busy} onClick={() => void submit()}>{t('history.tag.create')}</Button></>}>
      <div className="tag-form">
        <Label htmlFor="tag-name">{t('history.tag.name')}</Label>
        <Input id="tag-name" autoFocus value={name} onChange={(_, d) => setName(d.value)}
               onKeyDown={e => e.key === 'Enter' && void submit()} />

        <Label htmlFor="tag-rev">{t('history.tag.atRevision')}</Label>
        <Input id="tag-rev" className="tag-rev" readOnly value={hash.slice(0, 8)} title={hash} />

        <span />
        <Checkbox label={t('history.tag.pushTo', { remote: remote || 'origin' })} disabled={!remote}
                  checked={push && !!remote} onChange={(_, d) => setPush(!!d.checked)} />

        <span />
        <Dropdown className="tag-kind" aria-label={t('history.tag.kindLabel')} value={t(`history.tag.kind.${kind}`)}
                  selectedOptions={[kind]} onOptionSelect={(_, d) => setKind((d.optionValue as TagKind) ?? 'lightweight')}>
          {KINDS.map(k => <Option key={k} value={k}>{t(`history.tag.kind.${k}`)}</Option>)}
        </Dropdown>

        <Label htmlFor="tag-key" disabled={kind !== 'signedKey'}>{t('history.tag.keyId')}</Label>
        <Input id="tag-key" className="tag-key" disabled={kind !== 'signedKey'} value={keyId}
               onChange={(_, d) => setKeyId(d.value)} />

        <Label htmlFor="tag-msg" disabled={!needsMessage} className="tag-msg-label">{t('history.tag.message')}</Label>
        <Textarea id="tag-msg" rows={4} disabled={!needsMessage} value={message}
                  onChange={(_, d) => setMessage(d.value)} />
      </div>
    </Dialog>
  )
}
