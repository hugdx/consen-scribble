import { useEffect, useRef, useState } from 'react'
import { Button, MessageBar, MessageBarBody, ProgressBar } from '@fluentui/react-components'
import { api, errorMessage, newOpId, onProgress } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import './remote.css'

const MAX_LINES = 200

/**
 * Runs a long git operation (started by `start(opId)`), shows live progress
 * and a Cancel button. Closes itself shortly after success; stays open on error.
 */
export function ProgressDialog<R>({ title, start, onSuccess, onClose }: {
  title: string
  start: (opId: string) => Promise<R>
  onSuccess?: (result: R) => void
  onClose: () => void
}) {
  const { refresh } = useRepo()
  const opId = useRef(newOpId(title.toLowerCase().replace(/\W+/g, '')))
  const started = useRef(false)
  const logRef = useRef<HTMLDivElement>(null)
  const [lines, setLines] = useState<string[]>([])
  const [percent, setPercent] = useState(-1)
  const [state, setState] = useState<'running' | 'ok' | 'failed'>('running')
  const [error, setError] = useState('')

  useEffect(() => {
    return onProgress(e => {
      if (e.opId !== opId.current) return
      if (e.line) setLines(l => [...l, e.line].slice(-MAX_LINES))
      if (e.percent >= 0) setPercent(e.percent)
    })
  }, [])

  useEffect(() => {
    if (started.current) return
    started.current = true
    let timer: number | undefined
    start(opId.current).then(res => {
      setState('ok'); setPercent(100)
      refresh()
      onSuccess?.(res)
      timer = window.setTimeout(onClose, 700)
    }).catch(e => {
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
  const value = state === 'failed' ? 1 : percent >= 0 ? Math.min(percent, 100) / 100 : running ? undefined : 0
  return (
    <Dialog title={title} wide onClose={running ? () => {} : onClose}
      actions={running
        ? <Button onClick={() => api.cancelOperation(opId.current)}>Cancel</Button>
        : <Button appearance="primary" onClick={onClose}>Close</Button>}>
      <div className="remote-progress">
        <ProgressBar thickness="large" value={value}
          color={state === 'ok' ? 'success' : state === 'failed' ? 'error' : 'brand'} />
        <div className="remote-log" ref={logRef}>{lines.join('\n')}</div>
        {state === 'failed' && (
          <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>
        )}
      </div>
    </Dialog>
  )
}
