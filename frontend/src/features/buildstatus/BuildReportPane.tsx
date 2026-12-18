import { useEffect, useRef, useState } from 'react'
import { Button, Spinner, Text } from '@fluentui/react-components'
import { ArrowSyncRegular, OpenRegular } from '@fluentui/react-icons'
import { api, errorMessage, newOpId } from '../../api'
import type { Build } from '../../api/types'
import { useRepo } from '../../state/repo'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import { BuildStatusIcon } from './BuildStatusIcon'
import { STATE_LABEL, durationText } from './buildModel'

interface Report { hash: string; builds: Build[]; error: string; cancelled: boolean }
const LOOKUP_MS = 300 // arrowing through the grid does not ask the build server for every commit

/** The Build tab: every build of the selected commit, fetched when the tab is open. */
export function BuildReportPane({ hash, onRefreshed }: { hash: string; onRefreshed?: () => void }) {
  const { root, notify } = useRepo()
  const [data, setData] = useState<Scoped<Report> | null>(null)
  const [reload, setReload] = useState(0)
  const opId = useRef('')
  const notifyRef = useRef(notify)
  notifyRef.current = notify

  useEffect(() => {
    if (!root) return
    let alive = true
    let started = false
    const id = newOpId('build')
    opId.current = id
    const t = setTimeout(() => {
      started = true
      api.buildReport(id, root, hash)
        .then(builds => { if (alive) setData({ root, value: { hash, builds: builds ?? [], error: '', cancelled: false } }) })
        .catch(e => {
          if (!alive) return
          const msg = errorMessage(e)
          setData({ root, value: { hash, builds: [], error: isCancelledMessage(msg) ? '' : msg, cancelled: isCancelledMessage(msg) } })
        })
    }, LOOKUP_MS)
    return () => {
      alive = false
      clearTimeout(t)
      // Another commit, another repository or a closed tab: a request that already started is stopped.
      if (started) api.cancelOperation(id).catch(e => notifyRef.current(errorMessage(e), 'error'))
    }
  }, [root, hash, reload])

  const rep = scopedValue(data, root, null)
  const loading = rep === null || rep.hash !== hash
  const refresh = () => { setData(null); setReload(n => n + 1); onRefreshed?.() }
  const cancel = () => { api.cancelOperation(opId.current).catch(e => notify(errorMessage(e), 'error')) }
  const now = Math.floor(Date.now() / 1000)

  return (
    <div className="build-pane">
      <div className="build-toolbar">
        {loading
          ? <><Spinner size="tiny" label="Asking the build server…" /><Button size="small" onClick={cancel}>Cancel</Button></>
          : <Button size="small" icon={<ArrowSyncRegular />} onClick={refresh}>Refresh</Button>}
      </div>
      {!loading && rep.error && <Text className="settings-error" block>{rep.error}</Text>}
      {!loading && !rep.error && !rep.cancelled && rep.builds.length === 0 && <div className="history-details-empty">No builds for this commit.</div>}
      {!loading && rep.builds.length > 0 && (
        <table className="build-table">
          <thead><tr><th /><th align="left">Name</th><th align="left">Description</th><th align="left">Started</th><th align="left">Duration</th><th /></tr></thead>
          <tbody>
            {rep.builds.map((b, i) => (
              <tr key={`${b.id}-${i}`}>
                <td title={STATE_LABEL[b.state]}><BuildStatusIcon state={b.state} /></td>
                <td>{b.name}</td>
                <td className="muted">{b.description}</td>
                <td>{b.started > 0 ? new Date(b.started * 1000).toLocaleString() : ''}</td>
                <td>{durationText(b, now)}</td>
                <td><Button size="small" appearance="subtle" icon={<OpenRegular />} disabled={b.url === ''}
                            onClick={() => { api.openUrl(b.url).catch(e => notify(errorMessage(e), 'error')) }}>Open</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}
