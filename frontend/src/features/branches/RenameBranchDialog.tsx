import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Input, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'

/** Renames a local branch (`git branch -m`). */
export function RenameBranchDialog({ branch, onClose }: { branch: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const [name, setName] = useState(branch)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const next = name.trim()
  const valid = next !== '' && next !== branch
  const close = () => { if (!busy) onClose() }
  const submit = async () => {
    if (!valid || busy) return
    setBusy(true); setError('')
    try {
      await api.renameBranch(branch, next)
      notify(t('branches.rename.renamed', { from: branch, to: next }))
      refresh()
      onClose()
    } catch (e) {
      setError(errorMessage(e))
    } finally { setBusy(false) }
  }

  return (
    <Dialog title={t('branches.rename.title', { branch })} ignoreBackdropClick onClose={close}
      actions={<>
        <Button disabled={busy} onClick={close}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!valid || busy} onClick={() => void submit()}>{t('branches.rename.rename')}</Button>
      </>}>
      <Field label={t('branches.rename.newName')}>
        <Input autoFocus value={name} disabled={busy} onChange={(_, d) => setName(d.value)}
               onKeyDown={e => { if (e.key === 'Enter') void submit() }} />
      </Field>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
    </Dialog>
  )
}
