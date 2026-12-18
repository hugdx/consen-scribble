import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'
import { api, errorMessage } from '../../api'
import type { Integrations, RepoIntegrationsSnapshot } from '../../api/types'
import { useRepo } from '../../state/repo'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import { snapshotFor } from './hostingText'

let current: Integrations | null = null
let failed = false
const listeners = new Set<() => void>()
const emit = () => listeners.forEach(l => l())
const subscribe = (cb: () => void) => { listeners.add(cb); return () => { listeners.delete(cb) } }

/** Reads the global integrations (app start, after a save, after Settings closes). Returns the error text, or ''. */
export async function reloadIntegrations(): Promise<string> {
  try {
    current = await api.getIntegrations()
    failed = false
    emit()
    return ''
  } catch (e) {
    current = null
    failed = true
    emit()
    return errorMessage(e)
  }
}

/** The saved global integrations; null until the first load and when the settings file is damaged. */
export function useIntegrations(): Integrations | null { return useSyncExternalStore(subscribe, () => current) }

/** True once reading the global integrations failed (null integrations before that just means still loading). */
export function useIntegrationsFailed(): boolean { return useSyncExternalStore(subscribe, () => failed) }

/** Validates and saves through Go (which keeps the stored accounts), then re-reads. Rejects with Go's validation message. */
export async function saveIntegrations(next: Integrations): Promise<void> {
  await api.saveIntegrations(next)
  await reloadIntegrations()
}

const NONE: RepoIntegrationsSnapshot | null = null

/** The open repository's integrations section. Tagged with its root: after a switch the old one is never shown. */
export function useRepoIntegrations(): { data: RepoIntegrationsSnapshot | null; loading: boolean; reload: () => void } {
  const { root, notify } = useRepo()
  const [data, setData] = useState<Scoped<RepoIntegrationsSnapshot | null> | null>(null)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    if (!root) return
    let alive = true
    api.getRepoIntegrations()
      .then(s => { if (alive) { const t = snapshotFor(root, s.root, s); if (t) setData(t) } }) // Go read it for another repository: still loading
      .catch(e => { if (alive) { setData({ root, value: null }); notify(errorMessage(e), 'error') } })
    return () => { alive = false }
  }, [root, tick, notify])
  const reload = useCallback(() => setTick(t => t + 1), [])
  const loading = !!root && !(data && data.root === root) // no answer for this repository yet
  return { data: scopedValue(data, root, NONE), loading, reload }
}

let linksVersion = 0
const bumpListeners = new Set<() => void>()
/** Called after revision-link rules are saved: mounted commit messages re-ask Go for their links. */
export function bumpRevisionLinks(): void { linksVersion++; bumpListeners.forEach(l => l()) }
/** Changes whenever revision-link rules were saved in this session. */
export function useRevisionLinksVersion(): number {
  return useSyncExternalStore(cb => { bumpListeners.add(cb); return () => { bumpListeners.delete(cb) } }, () => linksVersion)
}
