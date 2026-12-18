import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Input, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from '../remote/ProgressDialog'
import { withSubmoduleHint } from './SubmodulesShared'
import { addSubmoduleError, addSubmoduleOptions, defaultSubmodulePath } from './submoduleText'

/** `git submodule add`, streamed through a ProgressDialog. The new submodule is staged, not committed. */
export function AddSubmoduleDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const [url, setUrl] = useState('')
  const [path, setPath] = useState('')
  const [pathEdited, setPathEdited] = useState(false)
  const [branch, setBranch] = useState('')
  const [running, setRunning] = useState(false)
  const form = { url, path, branch }
  const error = addSubmoduleError(form)
  const succeeded = useRef(false)
  const go = () => { if (!error) setRunning(true) }

  if (running) {
    const opts = addSubmoduleOptions(form)
    return <ProgressDialog title={t('submodules.add.title')} start={id => withSubmoduleHint(api.addSubmodule(id, opts))}
      onSuccess={() => { succeeded.current = true; notify(t('submodules.add.done', { path: opts.path })) }}
      // a failed add returns to the form with the typed values; only success ends the dialog
      onClose={() => { if (succeeded.current) onClose(); else setRunning(false) }} />
  }
  return (
    <Dialog ignoreBackdropClick title={t('submodules.add.title')} onClose={onClose}
      actions={<>
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!!error} onClick={go}>{t('submodules.add.button')}</Button>
      </>}>
      <div onKeyDown={enterToSubmit(go)}>
        <Field label={t('submodules.add.url')}>
          <Input autoFocus value={url} onChange={(_, d) => {
            setUrl(d.value)
            if (!pathEdited) setPath(defaultSubmodulePath(d.value))
          }} />
        </Field>
        <Field label={t('submodules.add.path')} hint={t('submodules.add.pathHint')}>
          <Input value={path} onChange={(_, d) => { setPath(d.value); setPathEdited(true) }} />
        </Field>
        <Field label={t('submodules.add.branch')}>
          <Input placeholder={t('submodules.add.branchPlaceholder')} value={branch} onChange={(_, d) => setBranch(d.value)} />
        </Field>
        {error && (
          <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
