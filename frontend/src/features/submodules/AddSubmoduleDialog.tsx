import { useRef, useState } from 'react'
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
    return <ProgressDialog title="Add submodule" start={id => withSubmoduleHint(api.addSubmodule(id, opts))}
      onSuccess={() => { succeeded.current = true; notify(`Added submodule ${opts.path} (staged; commit to finish)`) }}
      // a failed add returns to the form with the typed values; only success ends the dialog
      onClose={() => { if (succeeded.current) onClose(); else setRunning(false) }} />
  }
  return (
    <Dialog ignoreBackdropClick title="Add submodule" onClose={onClose}
      actions={<>
        <Button onClick={onClose}>Cancel</Button>
        <Button appearance="primary" disabled={!!error} onClick={go}>Add</Button>
      </>}>
      <div onKeyDown={enterToSubmit(go)}>
        <Field label="Repository URL">
          <Input autoFocus value={url} onChange={(_, d) => {
            setUrl(d.value)
            if (!pathEdited) setPath(defaultSubmodulePath(d.value))
          }} />
        </Field>
        <Field label="Path" hint="Relative to the repository root.">
          <Input value={path} onChange={(_, d) => { setPath(d.value); setPathEdited(true) }} />
        </Field>
        <Field label="Branch">
          <Input placeholder="Remote default" value={branch} onChange={(_, d) => setBranch(d.value)} />
        </Field>
        {error && (
          <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
