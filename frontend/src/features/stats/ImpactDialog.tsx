import { useEffect, useMemo, useRef, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Radio, RadioGroup, Text } from '@fluentui/react-components'
import { api, errorMessage, newOpId, onProgress } from '../../api'
import type { ImpactData } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { isCancelledMessage } from '../maintenance/maintenanceText'
import { StackedAreaChart } from './charts'
import { bucketLabel, full, stackSeries } from './statsModel'
import './stats.css'

/** Tools › Impact graph: commits or changed lines per author over time, as a stacked area. */
export function ImpactDialog({ onClose }: { onClose: () => void }) {
  const { notify } = useRepo()
  const alive = useRef(true)
  const opId = useRef('')
  const [bucket, setBucket] = useState<'week' | 'month'>('week')
  const [all, setAll] = useState(false)
  const [since, setSince] = useState('')
  const [metric, setMetric] = useState<'commits' | 'lines'>('commits')
  const [running, setRunning] = useState(false)
  const [progress, setProgress] = useState('')
  const [result, setResult] = useState<{ data: ImpactData; bucket: 'week' | 'month' } | null>(null)
  const [error, setError] = useState('')
  const [cancelled, setCancelled] = useState(false)

  useEffect(() => {
    alive.current = true
    const off = onProgress(e => { if (e.opId === opId.current && e.line && alive.current) setProgress(e.line) })
    return () => { alive.current = false; off() }
  }, [])

  const run = async () => {
    if (running) return
    const id = newOpId('impact')
    opId.current = id
    setRunning(true); setError(''); setCancelled(false); setProgress('Reading history…')
    try {
      const data = await api.impact(id, { bucket, all, since: since.trim() })
      if (alive.current) setResult({ data: { ...data, buckets: data.buckets ?? [], authors: data.authors ?? [] }, bucket })
    } catch (e) {
      if (!alive.current) return
      const msg = errorMessage(e)
      const c = isCancelledMessage(msg)
      setResult(null); setCancelled(c)
      setError(c ? 'The run was cancelled.' : msg)
    } finally { if (alive.current) setRunning(false) }
  }

  const series = useMemo(() => (result ? stackSeries(result.data, metric) : []), [result, metric])
  const labels = useMemo(() => (result ? result.data.buckets.map(b => bucketLabel(b, result.bucket)) : []), [result])
  const empty = !!result && (result.data.authors.length === 0 || result.data.buckets.length === 0)

  return (
    <Dialog title="Impact graph" xwide ignoreBackdropClick onClose={running ? () => {} : onClose} actions={<>
      {running && <Button onClick={() => { api.cancelOperation(opId.current).catch(e => notify(errorMessage(e), 'error')) }}>Cancel</Button>}
      <Button appearance={running ? 'secondary' : 'primary'} disabled={running} onClick={onClose}>Close</Button></>}>
      <div className="stats-bar" onKeyDown={enterToSubmit(() => void run())}>
        <Field label="Group by">
          <RadioGroup layout="horizontal" value={bucket} disabled={running} onChange={(_, d) => setBucket(d.value as 'week' | 'month')}>
            <Radio value="week" label="Week" /><Radio value="month" label="Month" />
          </RadioGroup>
        </Field>
        <Checkbox label="All branches" checked={all} disabled={running} onChange={(_, d) => setAll(!!d.checked)} />
        <Field label="Since" hint="Any date git accepts, e.g. 1 year ago. Empty = all history.">
          <Input value={since} disabled={running} onChange={(_, d) => setSince(d.value)} />
        </Field>
        <Button appearance="primary" disabled={running} onClick={() => void run()}>Run</Button>
      </div>
      {running && <Text className="maint-current">{progress}</Text>}
      {error && <MessageBar intent={cancelled ? 'info' : 'error'}><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      {result && empty && <Text>No commits to show.</Text>}
      {result && !empty && (
        <div className="stats-pane">
          <div className="stats-bar">
            <Field label="Show">
              <RadioGroup layout="horizontal" value={metric} onChange={(_, d) => setMetric(d.value as 'commits' | 'lines')}>
                <Radio value="commits" label="Commits" /><Radio value="lines" label="Lines changed" />
              </RadioGroup>
            </Field>
            <Text className="stats-total">{full(result.data.commits)} commits by {full(result.data.authors.length)} authors</Text>
          </div>
          {result.data.truncated && <Text className="maint-current">Only the newest 200 000 commits are counted.</Text>}
          <div className={running ? 'viz-busy' : undefined}>
            <StackedAreaChart labels={labels} series={series} ariaLabel={`${metric === 'commits' ? 'Commits' : 'Lines changed'} per ${result.bucket} by author`} />
          </div>
          <div className="maint-tablewrap">
            <table className="maint-table viz-table">
              <thead><tr><th>Author</th><th className="num">Commits</th><th className="num">Added</th><th className="num">Deleted</th><th className="num">Lines changed</th></tr></thead>
              <tbody>{result.data.authors.map((a, i) => (
                <tr key={`${i}:${a.email}`}><td>{a.name}</td><td className="num">{full(a.commits)}</td><td className="num">{full(a.added)}</td>
                  <td className="num">{full(a.deleted)}</td><td className="num">{full(a.added + a.deleted)}</td></tr>
              ))}</tbody>
            </table>
          </div>
        </div>
      )}
    </Dialog>
  )
}
