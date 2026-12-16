import { useState } from 'react'
import { Button, Checkbox, Dropdown, Input, Label, Option, Textarea } from '@fluentui/react-components'
import { TagRegular } from '@fluentui/react-icons'
import { api, errorMessage, type TagKind } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useDefaultRemote } from '../remote/useDefaultRemote'
import { useRepo } from '../../state/repo'

const KINDS: { kind: TagKind; label: string }[] = [
  { kind: 'lightweight', label: 'Lightweight tag' },
  { kind: 'annotated', label: 'Annotated tag' },
  { kind: 'signed', label: 'Sign with default GPG' },
  { kind: 'signedKey', label: 'Sign with specific GPG' },
]

/**
 * Create a tag at the commit picked in the history (Git Extensions layout):
 * name, kind (lightweight / annotated / GPG-signed), optional key id and
 * message, and optionally push the new tag to the default remote.
 */
export function CreateTagDialog({ hash, onClose }: { hash: string; onClose: () => void }) {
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
    return <ProgressDialog title="Push tag" start={id => api.pushTag(id, remote, pushing)}
                           onSuccess={() => notify(`Tag ${pushing} pushed to ${remote}`)} onClose={onClose} />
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
    else { notify(`Created tag ${tag}`); onClose() }
  }

  return (
    <Dialog title="Create tag" onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>Cancel</Button>
      <Button appearance="primary" icon={<TagRegular />} disabled={!ok || busy} onClick={() => void submit()}>Create tag</Button></>}>
      <div className="tag-form">
        <Label htmlFor="tag-name">Tag name</Label>
        <Input id="tag-name" autoFocus value={name} onChange={(_, d) => setName(d.value)}
               onKeyDown={e => e.key === 'Enter' && void submit()} />

        <Label htmlFor="tag-rev">Create tag at this revision</Label>
        <Input id="tag-rev" className="tag-rev" readOnly value={hash.slice(0, 8)} title={hash} />

        <span />
        <Checkbox label={`Push tag to '${remote || 'origin'}'`} disabled={!remote}
                  checked={push && !!remote} onChange={(_, d) => setPush(!!d.checked)} />

        <span />
        <Dropdown className="tag-kind" aria-label="Tag kind" value={KINDS.find(k => k.kind === kind)?.label}
                  selectedOptions={[kind]} onOptionSelect={(_, d) => setKind((d.optionValue as TagKind) ?? 'lightweight')}>
          {KINDS.map(k => <Option key={k.kind} value={k.kind}>{k.label}</Option>)}
        </Dropdown>

        <Label htmlFor="tag-key" disabled={kind !== 'signedKey'}>Specific Key Id</Label>
        <Input id="tag-key" className="tag-key" disabled={kind !== 'signedKey'} value={keyId}
               onChange={(_, d) => setKeyId(d.value)} />

        <Label htmlFor="tag-msg" disabled={!needsMessage} className="tag-msg-label">Message</Label>
        <Textarea id="tag-msg" rows={4} disabled={!needsMessage} value={message}
                  onChange={(_, d) => setMessage(d.value)} />
      </div>
    </Dialog>
  )
}
