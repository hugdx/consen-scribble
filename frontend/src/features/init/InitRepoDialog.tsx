import { useState } from 'react'
import { Button, Field, Input, Radio, RadioGroup } from '@fluentui/react-components'
import { FolderOpenRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import '../remote/remote.css'

export function InitRepoDialog({ initialPath, onClose }: { initialPath?: string; onClose: () => void }) {
  const { openRepo, notify } = useRepo()
  const [dir, setDir] = useState(initialPath ?? '')
  const [bare, setBare] = useState(false)
  const [busy, setBusy] = useState(false)

  const browse = async () => {
    try {
      const d = await api.pickDirectory('Choose folder for new repository')
      if (d) setDir(d)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const create = async () => {
    const target = dir.trim()
    if (!target) return
    setBusy(true)
    try {
      const root = await api.initRepository(target, bare)
      if (root) await openRepo(root)
      else notify(`Created bare repository at ${target}`)
      onClose()
    } catch (e) {
      notify(errorMessage(e), 'error')
      setBusy(false)
    }
  }

  return (
    <Dialog title="Create new repository" onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={!dir.trim() || busy} onClick={create}>Create</Button></>}>
      <div className="remote-form">
        <Field label="Folder">
          <div className="remote-row">
            <Input autoFocus className="grow" value={dir} onChange={(_, d) => setDir(d.value)} />
            <Button icon={<FolderOpenRegular />} onClick={browse}>Browse…</Button>
          </div>
        </Field>
        <RadioGroup value={bare ? 'bare' : 'personal'} onChange={(_, d) => setBare(d.value === 'bare')}>
          <Radio value="personal" label="Personal repository" />
          <Radio value="bare" label="Central repository (bare, no working directory)" />
        </RadioGroup>
      </div>
    </Dialog>
  )
}
