import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { api, errorMessage } from '../../api'
import type { BuildServerInfo, BuildStatus, BuildStatusPage } from '../../api/types'
import { useRepo } from '../../state/repo'
import { useIntegrations } from '../hosting/integrationsStore'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import { applyPage, hashesToQuery, pollWait, shouldQuery } from './buildModel'

const DEBOUNCE_MS = 500
const NO_STATUSES: Record<string, BuildStatus> = {}

let infoVersion = 0
const infoListeners = new Set<() => void>()
/** Called after the repository's build server setting was saved: the grid asks Go for the resolved setting again. */
export function bumpBuildInfo(): void { infoVersion++; infoListeners.forEach(l => l()) }
const subscribeInfo = (cb: () => void) => { infoListeners.add(cb); return () => { infoListeners.delete(cb) } }

function usePageVisible(): boolean {
  return useSyncExternalStore(
    cb => { document.addEventListener('visibilitychange', cb); return () => document.removeEventListener('visibilitychange', cb) },
    () => document.visibilityState !== 'hidden')
}

/**
 * Build status of the commits on screen. Nothing is requested while build status is off for the repository.
 * The visible hashes are debounced; a poll runs once a minute only while a build runs and the window is visible.
 * Everything is tagged with the repository root, so a switch never shows the previous repository's statuses.
 * `refresh()` bypasses the Go cache (it still waits for Go's 10 s minimum between fetches).
 */
export function useBuildStatuses(visibleHashes: string[]): {
  info: BuildServerInfo | null; statuses: Record<string, BuildStatus>; error: string; refresh: () => void
} {
  const { root, revision } = useRepo()
  const globalOn = useIntegrations()?.buildStatus.enabled ?? false
  const version = useSyncExternalStore(subscribeInfo, () => infoVersion)
  const visible = usePageVisible()

  const [infoS, setInfoS] = useState<Scoped<BuildServerInfo | null> | null>(null)
  const [statusesS, setStatusesS] = useState<Scoped<Record<string, BuildStatus>> | null>(null)
  const [pageS, setPageS] = useState<Scoped<BuildStatusPage | null> | null>(null)
  const [errorS, setErrorS] = useState<Scoped<string> | null>(null)
  const [tick, setTick] = useState(0) // a poll or a refresh is due
  const [attempt, setAttempt] = useState(0) // a request finished, successfully or not: the poll timer is armed again
  const lastAttempt = useRef(0)
  const forceNext = useRef(false)
  const specKey = useRef('')

  // The resolved setting: no request is made by Go for it.
  useEffect(() => {
    if (!root || !globalOn) { setInfoS(null); return }
    let alive = true
    api.buildServerInfo()
      .then(i => { if (alive) setInfoS({ root, value: i }) })
      .catch(e => { if (alive) setInfoS({ root, value: { enabled: false, type: '', label: '', error: errorMessage(e) } }) })
    return () => { alive = false }
  }, [root, globalOn, version])

  const info = scopedValue(infoS, root, null)
  const enabled = shouldQuery(root, globalOn, info)
  const spec = info ? `${info.type}\0${info.label}` : ''

  // Another setting means other builds: forget the old ones.
  useEffect(() => {
    const key = `${root}\0${enabled ? spec : ''}`
    if (specKey.current !== key) { specKey.current = key; setStatusesS(null); setPageS(null); setErrorS(null) }
  }, [root, enabled, spec])

  const visibleKey = visibleHashes.join(',')
  const haveRef = useRef<Record<string, BuildStatus>>(NO_STATUSES)
  haveRef.current = scopedValue(statusesS, root, NO_STATUSES)
  const hashesRef = useRef(visibleHashes)
  hashesRef.current = visibleHashes

  useEffect(() => {
    if (!enabled || visibleKey === '') return
    let alive = true
    const t = setTimeout(() => {
      // Only an explicit refresh forces (Go still keeps 10 s between fetches); a revision change or a poll never does.
      const force = forceNext.current
      forceNext.current = false
      lastAttempt.current = Date.now()
      api.buildStatuses(root, hashesToQuery(hashesRef.current, haveRef.current), force)
        .then(page => {
          if (!alive) return
          setStatusesS(prev => applyPage(prev, root, page))
          setPageS({ root, value: page })
          setErrorS({ root, value: '' })
          setAttempt(n => n + 1)
        })
        .catch(e => { if (alive) { setErrorS({ root, value: errorMessage(e) }); setAttempt(n => n + 1) } })
    }, forceNext.current ? 0 : DEBOUNCE_MS)
    return () => { alive = false; clearTimeout(t) }
  }, [enabled, root, revision, spec, visibleKey, tick])

  // Poll while a build runs; a new page (or becoming visible again) re-arms the timer.
  const page = scopedValue(pageS, root, null)
  useEffect(() => {
    if (!enabled) return
    // After a failed poll the page is unchanged but `attempt` moved, so the timer is armed again; a window that was hidden
    // for longer than a minute polls at once when it is shown.
    const wait = pollWait(page, visible, lastAttempt.current, Date.now())
    if (wait === null) return
    const t = setTimeout(() => setTick(n => n + 1), wait)
    return () => clearTimeout(t)
  }, [enabled, page, visible, attempt])

  const refresh = useCallback(() => { forceNext.current = true; setTick(n => n + 1) }, [])

  return {
    info, error: enabled ? scopedValue(errorS, root, '') : '', refresh,
    statuses: enabled ? scopedValue(statusesS, root, NO_STATUSES) : NO_STATUSES,
  }
}
