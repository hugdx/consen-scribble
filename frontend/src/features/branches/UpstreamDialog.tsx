import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage, type Branch } from '../../api'
import { Dialog } from '../../components/Dialog'
import { UpstreamCombobox } from '../remote/UpstreamCombobox'
import { useRepo } from '../../state/repo'

/** Sets the upstream of a local branch (`git branch --set-upstream-to`); the value may be typed freely. */
export function UpstreamDialog({ branch, onClose }: { branch: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const [current, setCurrent] = useState<string | null>(null)
  const [draft, setDraft] = useState('')
  // Text as typed (not only committed on blur/Enter/select); Set acts on this.
  const typed = useRef('')
  const [text, setText] = useState('')
  const edit = (t: string) => { typed.current = t; setText(t) }
  const [options, setOptions] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    api.listBranches().then(list => {
      if (!alive) return
      const all: Branch[] = list ?? []
      const cur = all.find(b => !b.isRemote && b.name === branch)?.upstream ?? ''
      setCurrent(cur); setDraft(cur); edit(cur)
      setOptions(all.filter(b => b.isRemote && !b.name.endsWith('/HEAD')).map(b => b.name))
    }).catch(e => { if (alive) { setCurrent(''); setError(errorMessage(e)) } })
    return () => { alive = false }
  }, [branch])

  const value = text.trim()
  const valid = current !== null && value !== '' && value !== current
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    const value = typed.current.trim()
    if (current === null || value === '' || value === current || busy) return
    setBusy(true); setError('')
    try {
      await api.setUpstream(branch, value)
      notify(t('branches.upstream.tracks', { branch, value }))
      refresh()
      onClose()
    } catch (e) {
      setError(errorMessage(e))
    } finally { setBusy(false) }
  }

  return (
    <Dialog title={t('branches.upstream.title', { branch })} ignoreBackdropClick onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!valid || busy} onClick={() => void submit()}>{t('branches.upstream.set')}</Button>
      </>}>
      {/* Enter picks a listbox option first; read the typed text after that has settled. */}
      <Field label={t('branches.upstream.label')} onKeyDown={e => { if (e.key === 'Enter') setTimeout(() => void submit(), 0) }}>
        {current !== null && (
          <UpstreamCombobox value={draft} options={options} disabled={busy} ariaLabel={t('branches.upstream.ariaLabel')} placeholder="origin/main" /* i18n-ignore */
                            onQueryChange={edit} onCommit={async v => { setDraft(v); edit(v); return true }} />)}
      </Field>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}
