import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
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
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const submit = () => onOk(text)
  return (
    <Dialog title={t('scripts.run.inputTitle', { name })} ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={submit}>{t('scripts.run.run')}</Button>
    </>}>
      <Field label={t('scripts.run.inputLabel')}>
        <Input autoFocus value={text} onChange={(_, d) => setText(d.value)} onKeyDown={enterToSubmit(submit)} />
      </Field>
    </Dialog>
  )
}

function Run({ script, hashes, input, onDone }: { script: Script; hashes: string[]; input: string; onDone: () => void }) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const started = useRef(false)
  const background = script.mode === 'background'
  useEffect(() => {
    if (!background || started.current) return
    started.current = true
    api.startScript(script.id, hashes, input)
      .then(() => notify(t('scripts.run.started', { name: script.name })))
      .catch(e => notify(errorMessage(e), 'error'))
      .finally(onDone)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  if (background) return null
  return <ProgressDialog title={script.name} start={opId => api.runScript(opId, script.id, hashes, input)} onClose={onDone} />
}

function Flow({ script, hashes, reqKey }: { script: Script; hashes: string[]; reqKey: number }) {
  const { t } = useTranslation()
  const [stage, setStage] = useState<Stage>(script.confirm ? 'confirm' : needsInput(script) ? 'input' : 'run')
  const [input, setInput] = useState('')
  const afterConfirm = () => setStage(needsInput(script) ? 'input' : 'run')
  useEffect(() => { if (stage === 'cancel') clearScriptRun(reqKey) }, [stage, reqKey])
  return <>
    {stage === 'confirm' && (
      // ConfirmDialog calls onClose and then onOk on OK: the updater keeps a later onOk's stage.
      <ConfirmDialog title={t('scripts.run.confirmTitle')} text={t('scripts.run.confirmText', { name: script.name })} okLabel={t('scripts.run.run')}
                     onOk={afterConfirm} onClose={() => setStage(s => (s === 'confirm' ? 'cancel' : s))} />
    )}
    {stage === 'input' && (
      <InputDialog name={script.name} onClose={() => setStage('cancel')} onOk={text => { setInput(text); setStage('run') }} />
    )}
    {stage === 'run' && <Run script={script} hashes={hashes} input={input} onDone={() => clearScriptRun(reqKey)} />}
  </>
}

/** Runs the script requested through requestScriptRun: confirm, input, then a progress window or the background. */
export function ScriptRunHost() {
  const { t } = useTranslation()
  const req = usePendingScriptRun()
  const { root, busy, notify } = useRepo()
  const busyRef = useRef(busy)
  busyRef.current = busy
  useEffect(() => {
    setScriptRunGate(() => {
      if (!busyRef.current) return true
      notify(t('scripts.run.busy'), 'error')
      return false
    })
    return () => setScriptRunGate(() => true)
  }, [notify, t])
  const keyRef = useRef(0)
  keyRef.current = req?.key ?? 0
  // A repository switch or close drops a request that was still being set up.
  useEffect(() => () => clearScriptRun(keyRef.current), [root])
  return req ? <Flow key={req.key} reqKey={req.key} script={req.script} hashes={req.hashes} /> : null
}
