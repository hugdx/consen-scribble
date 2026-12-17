import { useState } from 'react'
import { Button, Field, Input, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from '../remote/ProgressDialog'
import { isInsideRepo, splitArgs } from './bisectText'
import { useBisectInfo } from './BisectShared'
import './bisect.css'

/** `git bisect run <script> [args]`, streamed through a ProgressDialog (cancel keeps the bisect active). */
export function BisectRunDialog({ onClose }: { onClose: () => void }) {
  const { root, notify } = useRepo()
  const info = useBisectInfo()
  const termBad = info?.termBad ?? 'bad', termGood = info?.termGood ?? 'good'
  const [script, setScript] = useState('')
  const [args, setArgs] = useState('')
  const [running, setRunning] = useState(false)
  const path = script.trim()
  const inside = path !== '' && isInsideRepo(path, root)

  const browse = async () => {
    try {
      const p = await api.pickFile('Select script', '')
      if (p) setScript(p)
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const go = () => { if (path) setRunning(true) }

  if (running) {
    return <ProgressDialog title="Bisect run" start={id => api.bisectRun(id, path, splitArgs(args))} onClose={onClose} />
  }
  return (
    <Dialog ignoreBackdropClick title="Bisect run" onClose={onClose}
      actions={<>
        <Button onClick={onClose}>Cancel</Button>
        <Button appearance="primary" disabled={!path} onClick={go}>Run</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && e.target instanceof HTMLInputElement && e.target.type === 'text' && !e.target.readOnly && path) { e.preventDefault(); go() } }}>
        <Field label="Script">
          <div className="bisect-script">
            <Input style={{ flex: 1 }} value={script} onChange={(_, d) => setScript(d.value)} />
            <Button onClick={() => { void browse() }}>Browse…</Button>
          </div>
        </Field>
        <Field label="Arguments" hint="Separated by spaces; quotes are not supported.">
          <Input value={args} onChange={(_, d) => setArgs(d.value)} />
        </Field>
        <div className="bisect-caption">
          The script runs at each step from the repository root: exit 0 = {termGood}, 125 = skip, 1–127 = {termBad}, 128 or more stops the run.
        </div>
        {inside && (
          <MessageBar intent="warning"><MessageBarBody>
            The script is inside the repository. Bisect checks out other commits, which may change or remove it: copy it outside the repository first.
          </MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
