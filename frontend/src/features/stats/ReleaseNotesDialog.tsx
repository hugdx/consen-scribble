import { useEffect, useRef, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { ReleaseNotesResult } from '../../api/types'
import { copyText } from '../../components/code/useSelectAll'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { formatReleaseNotes, type NotesFormat, type NotesOptions } from './releaseNotes'
import './stats.css'

/** Tools › Release notes: the commits of from..to, copied as text, Markdown or HTML. */
export function ReleaseNotesDialog({ onClose }: { onClose: () => void }) {
  const { notify } = useRepo()
  const alive = useRef(true)
  const edited = useRef(false)
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('HEAD')
  const [noMerges, setNoMerges] = useState(true)
  const [opts, setOpts] = useState<NotesOptions>({ hash: true, author: true, body: false })
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<ReleaseNotesResult | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    alive.current = true
    api.latestTag().then(t => { if (alive.current && !edited.current && t) setFrom(t) })
      .catch(e => { if (alive.current) notify(errorMessage(e), 'error') })
    return () => { alive.current = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const generate = async () => {
    if (busy) return
    setBusy(true); setError('')
    try {
      const r = await api.releaseNotes(from.trim(), to.trim(), noMerges)
      if (alive.current) setResult({ lines: r.lines ?? [], truncated: r.truncated })
    } catch (e) {
      if (alive.current) { setResult(null); setError(errorMessage(e)) }
    } finally { if (alive.current) setBusy(false) }
  }

  const copy = async (format: NotesFormat) => {
    if (!result || busy) return
    try {
      await copyText(formatReleaseNotes(result.lines, format, opts))
      notify('Copied')
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const toggle = (k: keyof NotesOptions) => (_: unknown, d: { checked: boolean | 'mixed' }) => setOpts(o => ({ ...o, [k]: !!d.checked }))

  return (
    <Dialog title="Release notes" xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<Button appearance="primary" disabled={busy} onClick={onClose}>Close</Button>}>
      <div className="stats-bar" onKeyDown={enterToSubmit(() => void generate())}>
        <Field label="From" hint="Empty = the whole history up to To.">
          <Input value={from} disabled={busy} placeholder="tag, branch or commit" onChange={(_, d) => { edited.current = true; setFrom(d.value); setResult(null) }} />
        </Field>
        <Field label="To"><Input value={to} disabled={busy} onChange={(_, d) => { setTo(d.value); setResult(null) }} /></Field>
        <Checkbox label="Exclude merges" checked={noMerges} disabled={busy} onChange={(_, d) => { setNoMerges(!!d.checked); setResult(null) }} />
        <Button appearance="primary" disabled={busy} onClick={() => void generate()}>Generate</Button>
      </div>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      {result && result.lines.length === 0 && <Text>No commits in that range.</Text>}
      {result && result.lines.length > 0 && <>
        <div className="stats-bar">
          <Checkbox label="Commit hash" checked={opts.hash} onChange={toggle('hash')} />
          <Checkbox label="Author" checked={opts.author} onChange={toggle('author')} />
          <Checkbox label="Message body" checked={opts.body} onChange={toggle('body')} />
          <Button disabled={busy} onClick={() => void copy('text')}>Copy as text</Button>
          <Button disabled={busy} onClick={() => void copy('markdown')}>Copy as Markdown</Button>
          <Button disabled={busy} onClick={() => void copy('html')}>Copy as HTML</Button>
        </div>
        {result.truncated && <Text className="maint-current">Only the newest 5 000 commits are listed.</Text>}
        <div className="maint-tablewrap" style={{ maxHeight: '48vh' }}>
          <table className="maint-table viz-table">
            <thead><tr>{opts.hash && <th>Hash</th>}<th>Subject</th>{opts.author && <th>Author</th>}{opts.body && <th>Body</th>}</tr></thead>
            <tbody>{result.lines.map(l => (
              <tr key={l.hash}>
                {opts.hash && <td className="mono">{l.shortHash}</td>}
                <td>{l.subject}</td>
                {opts.author && <td>{l.author}</td>}
                {opts.body && <td title={l.body}>{l.body.split('\n')[0]}</td>}
              </tr>
            ))}</tbody>
          </table>
        </div>
      </>}
    </Dialog>
  )
}
