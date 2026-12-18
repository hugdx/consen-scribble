import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Combobox, Dropdown, Label, Option, Text } from '@fluentui/react-components'
import { DeleteRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { ProgressDialog } from '../remote/ProgressDialog'
import { useDefaultRemote } from '../remote/useDefaultRemote'
import { useRepo } from '../../state/repo'
import './branches.css'

/**
 * Deletes a tag (Git Extensions' "Delete tag"): pick any tag (preselected:
 * the one clicked), delete it locally with `git tag -d`, then optionally on
 * one remote with `git push <remote> :refs/tags/<tag>` in a progress dialog
 * (the push may ask for credentials). The dialog itself is the confirmation.
 */
export function DeleteTagDialog({ tag: initial, onClose }: { tag: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const { remotes, defaultRemote } = useDefaultRemote()
  const [tags, setTags] = useState<string[]>([])
  const [tag, setTag] = useState(initial)
  const [query, setQuery] = useState(initial)
  const [alsoRemote, setAlsoRemote] = useState(false)
  const [remote, setRemote] = useState('')
  const [busy, setBusy] = useState(false)
  const [pushing, setPushing] = useState('') // tag being deleted on the remote

  useEffect(() => {
    api.listTags().then(ts => setTags((ts ?? []).map(x => x.name))).catch(e => notify(errorMessage(e), 'error'))
  }, [notify])
  const target = remote || defaultRemote

  if (pushing) {
    return <ProgressDialog title={t('branches.deleteTag.remoteTitle')} start={id => api.deleteRemoteTag(id, target, pushing)}
                           onSuccess={() => notify(t('branches.deleteTag.deletedBoth', { tag: pushing, remote: target }))} onClose={onClose} />
  }

  const ok = tags.includes(tag) && (!alsoRemote || !!target)
  const submit = async () => {
    if (!ok || busy) return
    setBusy(true)
    try {
      await api.deleteTag(tag)
    } catch (e) {
      notify(errorMessage(e), 'error') // local delete failed: skip the remote, stay open
      setBusy(false)
      return
    }
    refresh()
    if (alsoRemote && target) setPushing(tag)
    else { notify(t('branches.deleteTag.deleted', { tag })); onClose() }
  }

  const shown = tags.filter(x => x.toLowerCase().includes(query.trim().toLowerCase()))
  return (
    <Dialog title={t('branches.deleteTag.title')} onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
      <Button appearance="primary" className="branches-danger-btn" icon={<DeleteRegular />} disabled={!ok || busy}
              onClick={() => void submit()}>{t('branches.deleteTag.delete')}</Button></>}>
      <div className="tag-delete-form">
        <Label htmlFor="del-tag">{t('branches.deleteTag.select')}</Label>
        <Combobox id="del-tag" freeform={false} value={query} selectedOptions={tag ? [tag] : []}
                  onChange={e => setQuery(e.target.value)}
                  onOptionSelect={(_, d) => { const v = d.optionValue ?? ''; setTag(v); setQuery(v) }}>
          {shown.map(x => <Option key={x} value={x}>{x}</Option>)}
        </Combobox>
      </div>
      <Text className="muted">{t('branches.deleteTag.note')}</Text>
      <div className="tag-delete-remote">
        <Checkbox label={t('branches.deleteTag.alsoRemote')} disabled={remotes.length === 0}
                  checked={alsoRemote} onChange={(_, d) => setAlsoRemote(!!d.checked)} />
        <Dropdown aria-label={t('branches.deleteTag.remote')} className="tag-delete-remote-pick" disabled={!alsoRemote}
                  value={target} selectedOptions={target ? [target] : []}
                  onOptionSelect={(_, d) => setRemote(d.optionValue ?? '')}>
          {remotes.map(r => <Option key={r} value={r}>{r}</Option>)}
        </Dropdown>
      </div>
    </Dialog>
  )
}
