import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Input, MessageBar, MessageBarBody } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { isTextEntry } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from '../remote/ProgressDialog'
import { isInsideRepo, splitArgs } from './bisectText'
import './bisect.css'

/** `git bisect run <script> [args]`, streamed through a ProgressDialog (cancel keeps the bisect active). */
export function BisectRunDialog({ termBad, termGood, onClose }: { termBad: string; termGood: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { root, notify } = useRepo()
  const [script, setScript] = useState('')
  const [args, setArgs] = useState('')
  const [running, setRunning] = useState(false)
  const path = script.trim()
  const inside = path !== '' && isInsideRepo(path, root)

  const browse = async () => {
    try {
      const p = await api.pickFile(t('bisect.run.selectScript'), '')
      if (p) setScript(p)
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const go = () => { if (path) setRunning(true) }

  if (running) {
    return <ProgressDialog title={t('bisect.run.title')} start={id => api.bisectRun(id, path, splitArgs(args))} onClose={onClose} />
  }
  return (
    <Dialog ignoreBackdropClick title={t('bisect.run.title')} onClose={onClose}
      actions={<>
        <Button onClick={onClose}>{t('common.cancel')}</Button>
        <Button appearance="primary" disabled={!path} onClick={go}>{t('bisect.run.run')}</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && isTextEntry(e.target as HTMLElement) && path) { e.preventDefault(); go() } }}>
        <Field label={t('bisect.run.script')}>
          <div className="bisect-script">
            <Input style={{ flex: 1 }} value={script} onChange={(_, d) => setScript(d.value)} />
            <Button onClick={() => { void browse() }}>{t('common.browse')}</Button>
          </div>
        </Field>
        <Field label={t('bisect.run.arguments')} hint={t('bisect.run.argsHint')}>
          <Input value={args} onChange={(_, d) => setArgs(d.value)} />
        </Field>
        <div className="bisect-caption">
          {t('bisect.run.caption', { good: termGood, bad: termBad })}
        </div>
        {inside && (
          <MessageBar intent="warning"><MessageBarBody>
            {t('bisect.run.insideWarning')}
          </MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
