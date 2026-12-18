import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorMessage, newOpId } from '../../api'
import type { AccountView } from '../../api/types'
import { useRepo } from '../../state/repo'
import { isCancelledMessage } from '../maintenance/maintenanceText'

/** Closes a dialog when another repository is opened (what it showed belonged to the first one). */
export function useCloseOnRootChange(onClose: () => void): void {
  const { root } = useRepo()
  const openedFor = useRef(root)
  useEffect(() => { if (root !== openedFor.current) onClose() }, [root, onClose])
}

/** The saved accounts (no secrets). `error` is the reason they could not be read; `loaded` is false until the first answer. */
export function useAccounts(): { accounts: AccountView[]; loaded: boolean; error: string } {
  const [state, setState] = useState<{ accounts: AccountView[]; loaded: boolean; error: string }>({ accounts: [], loaded: false, error: '' })
  useEffect(() => {
    let alive = true
    api.hostAccounts()
      .then(a => { if (alive) setState({ accounts: a ?? [], loaded: true, error: '' }) })
      .catch(e => { if (alive) setState({ accounts: [], loaded: true, error: errorMessage(e) }) })
    return () => { alive = false }
  }, [])
  return state
}

/** What a send finished with: `error` is '' for a cancel by the user (nothing to show). */
export type SendResult<R> = { ok: true; value: R } | { ok: false; error: string }

/**
 * One cancellable request at a time. The op id exists before the request starts; leaving (unmount) cancels a
 * request still running. `send` never rejects, it returns a result object.
 */
export function useCancellableOp(): { busy: boolean; send: <R>(label: string, fn: (opId: string) => Promise<R>) => Promise<SendResult<R>>; cancel: () => void } {
  const { notify } = useRepo()
  const current = useRef('')
  const mounted = useRef(true)
  const [busy, setBusy] = useState(false)
  const cancel = useCallback(() => {
    if (current.current) api.cancelOperation(current.current).catch(e => notify(errorMessage(e), 'error'))
  }, [notify])
  useEffect(() => {
    mounted.current = true
    return () => { mounted.current = false; cancel() }
  }, [cancel])
  const send = useCallback(async <R,>(label: string, fn: (opId: string) => Promise<R>): Promise<SendResult<R>> => {
    const opId = newOpId(label)
    current.current = opId
    setBusy(true)
    try {
      return { ok: true, value: await fn(opId) }
    } catch (e) {
      const m = errorMessage(e)
      return { ok: false, error: isCancelledMessage(m) ? '' : m }
    } finally {
      current.current = ''
      if (mounted.current) setBusy(false)
    }
  }, [])
  return { busy, send, cancel }
}
