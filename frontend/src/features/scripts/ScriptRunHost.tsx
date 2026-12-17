import { useEffect, useRef, useState } from 'react'
import { Button, Field, Input } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { Script } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { clearScriptRun, setScriptRunGate, usePendingScriptRun } from './scriptStore'
import { needsInput } from './scriptText'

type Stage = 'confirm' | 'input' | 'run' | 'cancel'

function InputDialog({ name, onOk, onClose }: { name: string; onOk: (text: string) => void; onClose: () => void }) {
  const [text, setText] = useState('')
  const submit = () => onOk(text)
  return (
    <Dialog title={`Input for ${name}`} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={submit}>Run</Button>
    </>}>
      <Field label="Text passed to the script">
        <Input autoFocus value={text} onChange={(_, d) => setText(d.value)} onKeyDown={enterToSubmit(submit)} />
      </Field>
    </Dialog>
  )
}

function Run({ script, hashes, input, onDone }: { script: Script; hashes: string[]; input: string; onDone: () => void }) {
  const { notify } = useRepo()
  const started = useRef(false)
  const background = script.mode === 'background'
  useEffect(() => {
    if (!background || started.current) return
    started.current = true
    api.startScript(script.id, hashes, input)
      .then(() => notify(`Started ${script.name}`))
      .catch(e => notify(errorMessage(e), 'error'))
      .finally(onDone)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  if (background) return null
  return <ProgressDialog title={script.name} start={opId => api.runScript(opId, script.id, hashes, input)} onClose={onDone} />
}

function Flow({ script, hashes, reqKey }: { script: Script; hashes: string[]; reqKey: number }) {
  const [stage, setStage] = useState<Stage>(script.confirm ? 'confirm' : needsInput(script) ? 'input' : 'run')
  const [input, setInput] = useState('')
  const afterConfirm = () => setStage(needsInput(script) ? 'input' : 'run')
  useEffect(() => { if (stage === 'cancel') clearScriptRun(reqKey) }, [stage, reqKey])
  return <>
    {stage === 'confirm' && (
      // ConfirmDialog calls onClose and then onOk on OK: the updater keeps a later onOk's stage.
      <ConfirmDialog title="Run script" text={`Run "${script.name}"?`} okLabel="Run"
                     onOk={afterConfirm} onClose={() => setStage(s => (s === 'confirm' ? 'cancel' : s))} />
    )}
    {stage === 'input' && (
      <InputDialog name={script.name} onClose={() => setStage('cancel')} onOk={t => { setInput(t); setStage('run') }} />
    )}
    {stage === 'run' && <Run script={script} hashes={hashes} input={input} onDone={() => clearScriptRun(reqKey)} />}
  </>
}

/** Runs the script requested through requestScriptRun: confirm, input, then a progress window or the background. */
export function ScriptRunHost() {
  const req = usePendingScriptRun()
  const { root, busy, notify } = useRepo()
  const busyRef = useRef(busy)
  busyRef.current = busy
  useEffect(() => {
    setScriptRunGate(() => {
      if (!busyRef.current) return true
      notify('Another git command is still running; wait for it to finish.', 'error')
      return false
    })
    return () => setScriptRunGate(() => true)
  }, [notify])
  const keyRef = useRef(0)
  keyRef.current = req?.key ?? 0
  // A repository switch or close drops a request that was still being set up.
  useEffect(() => () => clearScriptRun(keyRef.current), [root])
  return req ? <Flow key={req.key} reqKey={req.key} script={req.script} hashes={req.hashes} /> : null
}
