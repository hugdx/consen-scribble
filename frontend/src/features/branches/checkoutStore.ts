import { useCallback, useSyncExternalStore } from 'react'
import { api } from '../../api'
import { useRepo } from '../../state/repo'
import { requestSubmoduleAutoUpdate } from '../submodules/SubmodulesShared'
import { hasTrackedChanges } from './checkoutForm'

export interface CheckoutRequest { ref: string; after?: () => void }

let state: CheckoutRequest | null = null
const listeners = new Set<() => void>()
function set(v: CheckoutRequest | null) { state = v; listeners.forEach(l => l()) }

/** Open the "checkout with local changes" dialog (rendered by <CheckoutHost/>). */
export function requestCheckout(ref: string, after?: () => void): void { set({ ref, after }) }
export const closeCheckoutRequest = () => set(null)

export function useCheckoutRequest(): CheckoutRequest | null {
  return useSyncExternalStore(l => { listeners.add(l); return () => { listeners.delete(l) } }, () => state)
}

/**
 * Checks out a branch, tag or commit. With changes to tracked files it asks
 * what to do with them first; otherwise it checks out at once. `after` runs
 * once the checkout succeeded.
 */
export function useCheckout(): (ref: string, after?: () => void) => void {
  const { status, run } = useRepo()
  return useCallback((ref, after) => {
    if (status && hasTrackedChanges(status)) { requestCheckout(ref, after); return }
    const before = status?.headHash ?? ''
    void run(async () => { await api.checkout(ref); return true }).then(ok => { if (ok) { requestSubmoduleAutoUpdate(before); after?.() } })
  }, [status, run])
}
