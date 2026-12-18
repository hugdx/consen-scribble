import { useCallback, useSyncExternalStore } from 'react'
import { useTranslation } from 'react-i18next'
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
  const { status, statusReady, run, notify } = useRepo()
  const { t } = useTranslation()
  return useCallback((ref, after) => {
    // Without this repository's status the dirty-tree check below would be skipped: wait for it.
    if (!statusReady) { notify(t('app.statusLoading'), 'error'); return }
    if (status && hasTrackedChanges(status)) { requestCheckout(ref, after); return }
    const before = status?.headHash ?? ''
    void run(async () => { await api.checkout(ref); return true }).then(ok => { if (ok) { requestSubmoduleAutoUpdate(before); after?.() } })
  }, [status, statusReady, run, notify, t])
}
