import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorMessage, newOpId } from '../../api'
import { useRepo } from '../../state/repo'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { pick, type LoadResult } from './prText'

/**
 * One cancellable load that belongs to `key` (put the repository, remote and selection in it).
 * The op id is made before the request; a key change or unmount cancels a request still running, and
 * its answer is dropped (`alive`, and a result is read only when its key is the current one).
 * `load` null = nothing to load. A cancel by the user leaves value and error empty.
 */
export function useNetLoad<T>(key: string, load: ((opId: string) => Promise<T>) | null, label: string):
  { value: T | null; error: string; loading: boolean; cancel: () => void } {
  const { notify } = useRepo()
  const [result, setResult] = useState<LoadResult<T> | null>(null)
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
    setResult(r => (r && r.key === key ? null : r)) // an older result of this very key is not the answer to this load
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

  return { ...pick(result, key, enabled), cancel: () => cancelOp(current.current) }
}
