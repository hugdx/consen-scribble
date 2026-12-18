import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorMessage, newOpId } from '../../api'
import { useRepo } from '../../state/repo'
import { isCancelledMessage } from '../maintenance/maintenanceText'

interface Result<T> { key: string; value: T | null; error: string }

/**
 * One cancellable load that belongs to `key` (put the repository, remote and selection in it).
 * The op id is made before the request; a key change or unmount cancels a request still running, and
 * its answer is dropped (`alive`, and a result is read only when its key is the current one).
 * `load` null = nothing to load. A cancel by the user leaves value and error empty.
 */
export function useNetLoad<T>(key: string, load: ((opId: string) => Promise<T>) | null, label: string):
  { value: T | null; error: string; loading: boolean; cancel: () => void } {
  const { notify } = useRepo()
  const [result, setResult] = useState<Result<T> | null>(null)
  const loadRef = useRef(load)
  loadRef.current = load
  const current = useRef<{ opId: string; done: boolean } | null>(null)
  const enabled = load !== null

  const cancelOp = useCallback((op: { opId: string; done: boolean } | null) => {
    if (op && !op.done) api.cancelOperation(op.opId).catch(e => notify(errorMessage(e), 'error'))
  }, [notify])

  useEffect(() => {
    if (!enabled || !loadRef.current) return
    const op = { opId: newOpId(label), done: false }
    current.current = op
    let alive = true
    loadRef.current(op.opId)
      .then(v => { if (alive) setResult({ key, value: v, error: '' }) })
      .catch(e => {
        if (!alive) return
        const msg = errorMessage(e)
        setResult({ key, value: null, error: isCancelledMessage(msg) ? '' : msg })
      })
      .finally(() => { op.done = true })
    return () => { alive = false; cancelOp(op) }
  }, [key, enabled, label, cancelOp])

  const mine = result !== null && result.key === key
  return {
    value: mine ? result.value : null,
    error: mine ? result.error : '',
    loading: enabled && !mine,
    cancel: () => {
      cancelOp(current.current)
    },
  }
}
