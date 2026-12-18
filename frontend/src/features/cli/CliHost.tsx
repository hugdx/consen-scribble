import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, onCliRequest } from '../../api'
import type { CLIRequest } from '../../api/types'
import { useRepo } from '../../state/repo'
import { CloneDialog } from '../remote/CloneButton'
import { InitRepoDialog } from '../init/InitRepoDialog'
import { activeTab } from '../tabs/tabsModel'
import { getTabs } from '../tabs/tabsStore'
import { clearAllCliFollowUps, clearCliFollowUp, setCliFollowUp } from './cliFollowUp'
import { planCli } from './cliPlan'

/** Resolves after React had a frame to commit what the last state update changed (two frames, at most 500 ms: no frames in a hidden window). */
function afterRender(): Promise<void> {
  return new Promise(resolve => {
    const timer = setTimeout(resolve, 500)
    requestAnimationFrame(() => requestAnimationFrame(() => { clearTimeout(timer); resolve() }))
  })
}

/**
 * Runs the command lines the backend forwards: at mount (the startup invocation) and on each cli:request event.
 * Requests run one after another; opening a repository goes through the tabs queue (RepoProvider.openRepo).
 */
export function CliHost() {
  const { t } = useTranslation()
  const { openRepo, notify, busy } = useRepo()
  const [clone, setClone] = useState<{ url: string; parentDir: string } | null>(null)
  const [init, setInit] = useState<string | null>(null)
  const hostDialog = useRef(false)
  hostDialog.current = clone !== null || init !== null
  const chain = useRef<Promise<void>>(Promise.resolve()) // survives a StrictMode remount, so no request is dropped
  const latest = useRef({ openRepo, notify, busy, t })
  latest.current = { openRepo, notify, busy, t }

  useEffect(() => {
    const handle = async (req: CLIRequest) => {
      const { openRepo, notify, busy, t } = latest.current
      const action = planCli(req, { busy, dialogOpen: hostDialog.current || !!document.querySelector('.fui-DialogSurface') })
      switch (action.kind) {
        case 'none': return
        case 'refused': notify(t(action.reason === 'busy' ? 'cli.busy' : 'cli.refused', { command: action.command }), 'error'); return
        case 'error': notify(action.message, 'error'); return
        case 'clone': hostDialog.current = true; setClone({ url: action.url, parentDir: action.parentDir }); return
        case 'init': hostDialog.current = true; setInit(action.dir); return
        case 'open':
          clearAllCliFollowUps() // nothing left over from an earlier request
          const ran = setCliFollowUp(action.root, action.followUp)
          await openRepo(action.root, 'new')
          // Refused or failed (busy, tab limit, folder gone): the follow-up must not run in another repository later.
          if (activeTab(getTabs()).root !== action.root) clearCliFollowUp(action.root)
          // The next request is refused while this one's dialog is open, so wait until the follow-up has run (or expired).
          await ran
          await afterRender() // the dialog the follow-up opened must be in the DOM before the next request checks for one
      }
    }
    const drain = () => {
      chain.current = chain.current.then(async () => {
        let list: CLIRequest[]
        try { list = await api.takeCliRequests() } catch (e) { latest.current.notify(errorMessage(e), 'error'); return }
        for (const req of list) {
          try { await handle(req) } catch (e) { latest.current.notify(errorMessage(e), 'error') }
        }
      })
    }
    drain()
    const off = onCliRequest(drain)
    return off
  }, [])

  return <>
    {clone && <CloneDialog initialUrl={clone.url} initialParent={clone.parentDir} mode="new" onClose={() => setClone(null)} />}
    {init !== null && <InitRepoDialog initialPath={init} mode="new" onClose={() => setInit(null)} />}
  </>
}
