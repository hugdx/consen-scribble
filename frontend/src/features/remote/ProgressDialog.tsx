import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, MessageBar, MessageBarBody, ProgressBar } from '@fluentui/react-components'
import { api, errorMessage, newOpId, onProgress } from '../../api'
import { Dialog } from '../../components/Dialog'
import { progressAfter, type OpOutcome } from '../branches/opOutcome'
import { useRepo } from '../../state/repo'
import './remote.css'

const MAX_LINES = 200

/**
 * Runs a long git operation (started by `start(opId)`), shows live progress
 * and a Cancel button. Closes itself shortly after success; stays open on error.
 * onSuccess may return the outcome kind of a merge-like result: 'conflicts' closes the dialog at once
 * (the resolver takes over); 'stopped' and 'failed' are not shown as success and stay open.
 */
export function ProgressDialog<R>({ title, start, onSuccess, onClose }: {
  title: string
  start: (opId: string) => Promise<R>
  onSuccess?: (result: R) => OpOutcome['kind'] | void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const { refresh, notify } = useRepo()
  const opId = useRef(newOpId(title.toLowerCase().replace(/\W+/g, '')))
  const started = useRef(false)
  const live = useRef(true) // false once start() settled
  const mounted = useRef(true)
  const logRef = useRef<HTMLDivElement>(null)
  const [lines, setLines] = useState<string[]>([])
  const [percent, setPercent] = useState(-1)
  const [state, setState] = useState<'running' | 'ok' | 'attention' | 'failed'>('running')
  const [error, setError] = useState('')

  useEffect(() => {
    return onProgress(e => {
      if (e.opId !== opId.current) return
      if (e.line) setLines(l => [...l, e.line].slice(-MAX_LINES))
      if (e.percent >= 0) setPercent(e.percent)
    })
  }, [])

  // Unmounting while the operation still runs (the owner went away) cancels it. StrictMode's simulated
  // unmount re-mounts at once, so the check waits one tick and cancels only when still unmounted.
  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      window.setTimeout(() => {
        if (!mounted.current && live.current) {
          live.current = false
          api.cancelOperation(opId.current).catch(e => notify(errorMessage(e), 'error'))
        }
      }, 0)
    }
  }, [])

  useEffect(() => {
    if (started.current) return
    started.current = true
    let timer: number | undefined
    start(opId.current).then(res => {
      live.current = false
      refresh()
      const after = progressAfter(onSuccess?.(res))
      // Conflicts: the resolver opens on its own, so this dialog gets out of its way.
      if (after === 'close') { onClose(); return }
      if (after === 'stay') { setState('attention'); return }
      setState('ok'); setPercent(100)
      timer = window.setTimeout(onClose, 700)
    }).catch(e => {
      live.current = false
      setState('failed'); setError(errorMessage(e)); refresh()
    })
    return () => { if (timer) window.clearTimeout(timer) }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    const el = logRef.current
    if (el) el.scrollTop = el.scrollHeight
  }, [lines])

  const running = state === 'running'
  // undefined value → indeterminate bar (running with no known percent)
  const value = state === 'failed' || state === 'attention' ? 1 : percent >= 0 ? Math.min(percent, 100) / 100 : running ? undefined : 0
  return (
    <Dialog title={title} wide onClose={running ? () => {} : onClose}
      actions={running
        ? <Button onClick={() => api.cancelOperation(opId.current)}>{t('common.cancel')}</Button>
        : <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button>}>
      <div className="remote-progress">
        <ProgressBar thickness="large" value={value}
          color={state === 'ok' ? 'success' : state === 'failed' ? 'error' : state === 'attention' ? 'warning' : 'brand'} />
        <div className="remote-log" ref={logRef}>{lines.join('\n')}</div>
        {state === 'attention' && (
          <MessageBar intent="warning"><MessageBarBody>{t('remote.progress.attention')}</MessageBarBody></MessageBar>
        )}
        {state === 'failed' && (
          <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
