import { useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '../../api'
import type { HostedRemote } from '../../api/types'
import { useRepo } from '../../state/repo'
import { useDefaultRemote } from '../remote/useDefaultRemote'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import { pickHostedRemote } from './hostingText'
import { useIntegrations } from './integrationsStore'

const NONE: HostedRemote[] = []

/**
 * The remotes of the open repository that are on a known host (read from the git config; no network),
 * and the one the hosting actions use. Tagged with the repository: after a switch the old list is never offered.
 */
export function useHostedRemotes(): { list: HostedRemote[]; current: HostedRemote | null } {
  const { root, revision, notify } = useRepo()
  const { defaultRemote } = useDefaultRemote()
  const integrations = useIntegrations() // a self-hosted server added in Settings changes which remotes are known
  const [data, setData] = useState<Scoped<HostedRemote[]> | null>(null)
  const lastError = useRef<Scoped<string>>({ root: '', value: '' }) // the failure already shown, so a refresh does not repeat the toast
  useEffect(() => {
    if (!root) return
    let alive = true
    api.hostedRemotes()
      .then(l => { if (alive) { setData({ root, value: l ?? [] }); lastError.current = { root, value: '' } } })
      .catch(e => {
        if (!alive) return
        setData({ root, value: [] })
        const msg = errorMessage(e)
        if (msg !== scopedValue(lastError.current, root, '')) notify(msg, 'error')
        lastError.current = { root, value: msg }
      })
    return () => { alive = false }
  }, [root, revision, integrations, notify])
  const list = scopedValue(data, root, NONE)
  return { list, current: pickHostedRemote(list, defaultRemote) }
}
