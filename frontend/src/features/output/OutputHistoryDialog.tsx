import { useEffect, useMemo, useRef, useState } from 'react'
import { Badge, Button, Checkbox, Input, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { CommandEntry } from '../../api/types'
import { copyText } from '../../components/code/useSelectAll'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import {
  durationText, entryCommand, entryDetails, entryStatus, filterLog, folderName, statusLabel, applyPage, type EntryStatus, type LogState,
} from './outputText'
import './output.css'
import { useTranslation } from 'react-i18next'

const POLL_MS = 1000

const BADGE_COLOR: Record<EntryStatus, 'success' | 'danger' | 'informative' | 'brand' | 'subtle'> = {
  ok: 'success', failed: 'danger', cancelled: 'informative', running: 'brand', exited: 'subtle',
}

/** Tools › Output history: the git commands (and scripts) the app ran, newest first, polled while open. */
export function OutputHistoryDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const [list, setList] = useState<CommandEntry[]>([])
  const [query, setQuery] = useState('')
  const [failedOnly, setFailedOnly] = useState(false)
  const [selectedId, setSelectedId] = useState<number | null>(null)
  const [busy, setBusy] = useState(false)
  // The merged log lives in a ref so a poll can compare against the latest state; `list` mirrors it for rendering.
  const logRef = useRef<LogState>({ list: [], seq: 0 })
  // Bumped by Clear (before and after the call): a poll that started before it must not bring the old entries back.
  const epochRef = useRef(0)
  const errored = useRef(false)

  useEffect(() => {
    let alive = true
    let timer: ReturnType<typeof setTimeout> | undefined
    const poll = async () => {
      const epoch = epochRef.current
      try {
        const page = await api.commandLog(logRef.current.seq)
        if (alive) {
          const next = applyPage(logRef.current, page, epoch, epochRef.current)
          if (next.list !== logRef.current.list) setList(next.list)
          logRef.current = next
          errored.current = false
        }
      } catch (e) {
        // One toast per failure streak, not one per second.
        if (alive && !errored.current) { errored.current = true; notify(errorMessage(e), 'error') }
      } finally {
        if (alive) timer = setTimeout(() => { void poll() }, POLL_MS)
      }
    }
    void poll()
    return () => { alive = false; if (timer) clearTimeout(timer) }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const rows = useMemo(() => filterLog(list, query, failedOnly).slice().reverse(), [list, query, failedOnly])
  const selected = selectedId === null ? undefined : list.find(e => e.id === selectedId)

  const clear = async () => {
    if (busy) return
    setBusy(true)
    epochRef.current++
    try {
      const seq = await api.clearCommandLog()
      epochRef.current++
      logRef.current = { list: [], seq }
      setList([]); setSelectedId(null)
    } catch (e) { notify(errorMessage(e), 'error') }
    finally { setBusy(false) }
  }

  const copyCommand = async () => {
    if (!selected) return
    try {
      await copyText(entryCommand(selected))
      notify(t('stats.notes.copied'))
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  return (
    <Dialog title={t('output.title')} xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<>
        <Button disabled={!selected} onClick={() => void copyCommand()}>{t('output.copyCommand')}</Button>
        <Button disabled={busy || list.length === 0} onClick={() => void clear()}>{t('output.clear')}</Button>
        <Button appearance="primary" disabled={busy} onClick={onClose}>{t('common.close')}</Button>
      </>}>
      <div className="output-bar">
        <Input className="output-filter" value={query} placeholder={t('output.filterPlaceholder')} aria-label={t('output.filter')}
               onChange={(_, d) => setQuery(d.value)} />
        <Checkbox label={t('output.failedOnly')} checked={failedOnly} onChange={(_, d) => setFailedOnly(!!d.checked)} />
        <Text size={200}>{rows.length === list.length ? t('output.count', { n: list.length }) : t('output.countOf', { shown: rows.length, total: list.length })}</Text>
      </div>
      <div className="output-table-wrap">
        <table className="output-table">
          <thead><tr>
            <th className="col-time">{t('maintenance.reflog.colTime')}</th><th className="col-dur">{t('build.colDuration')}</th><th className="col-status">{t('output.colStatus')}</th>
            <th className="col-dir">{t('output.colFolder')}</th><th>{t('output.colCommand')}</th>
          </tr></thead>
          <tbody>{rows.map(e => {
            const st = entryStatus(e)
            const pick = () => setSelectedId(e.id)
            return (
              <tr key={e.id} className={e.id === selectedId ? 'selected' : undefined} tabIndex={0} onClick={pick}
                  onKeyDown={ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); pick() } }}>
                <td className="col-time">{new Date(e.started).toLocaleTimeString()}</td>
                <td className="col-dur">{durationText(e.duration)}</td>
                <td className="col-status">
                  <Badge appearance="tint" size="small" color={BADGE_COLOR[st]}>{statusLabel(e)}</Badge>
                  {e.kind === 'script' && <> <Badge appearance="outline" size="small">script{/* i18n-ignore */}</Badge></>}
                  {e.kind === 'http' && <> <Badge appearance="outline" size="small">http{/* i18n-ignore */}</Badge></>}
                </td>
                <td className="col-dir" title={e.dir}>{folderName(e.dir)}</td>
                <td className="mono" title={entryCommand(e)}>{entryCommand(e).split('\n')[0]}</td>
              </tr>
            )
          })}</tbody>
        </table>
        {rows.length === 0 && <Text block style={{ padding: 8 }}>{list.length === 0 ? t('output.empty') : t('output.noMatch')}</Text>}
      </div>
      {selected
        ? <pre className="output-details">{entryDetails(selected)}</pre>
        : <Text>{t('output.select')}</Text>}
    </Dialog>
  )
}
