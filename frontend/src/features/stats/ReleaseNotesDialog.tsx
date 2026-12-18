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
import { useTranslation } from 'react-i18next'

/** Tools › Release notes: the commits of from..to, copied as text, Markdown or HTML. */
export function ReleaseNotesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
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
    api.latestTag().then(tag => { if (alive.current && !edited.current && tag) setFrom(tag) })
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
      notify(t('stats.notes.copied'))
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const toggle = (k: keyof NotesOptions) => (_: unknown, d: { checked: boolean | 'mixed' }) => setOpts(o => ({ ...o, [k]: !!d.checked }))

  return (
    <Dialog title={t('stats.notes.title')} xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<Button appearance="primary" disabled={busy} onClick={onClose}>{t('common.close')}</Button>}>
      <div className="stats-bar" onKeyDown={enterToSubmit(() => void generate())}>
        <Field label={t('stats.notes.from')} hint={t('stats.notes.fromHint')}>
          <Input value={from} disabled={busy} placeholder={t('stats.notes.fromPlaceholder')} onChange={(_, d) => { edited.current = true; setFrom(d.value); setResult(null) }} />
        </Field>
        <Field label={t('stats.notes.to')}><Input value={to} disabled={busy} onChange={(_, d) => { setTo(d.value); setResult(null) }} /></Field>
        <Checkbox label={t('stats.stat.noMerges')} checked={noMerges} disabled={busy} onChange={(_, d) => { setNoMerges(!!d.checked); setResult(null) }} />
        <Button appearance="primary" disabled={busy} onClick={() => void generate()}>{t('stats.notes.generate')}</Button>
      </div>
      {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
      {result && result.lines.length === 0 && <Text>{t('stats.notes.none')}</Text>}
      {result && result.lines.length > 0 && <>
        <div className="stats-bar">
          <Checkbox label={t('stats.notes.commitHash')} checked={opts.hash} onChange={toggle('hash')} />
          <Checkbox label={t('maintenance.lost.colAuthor')} checked={opts.author} onChange={toggle('author')} />
          <Checkbox label={t('stats.notes.messageBody')} checked={opts.body} onChange={toggle('body')} />
          <Button disabled={busy} onClick={() => void copy('text')}>{t('stats.notes.copyText')}</Button>
          <Button disabled={busy} onClick={() => void copy('markdown')}>{t('stats.notes.copyMarkdown')}</Button>
          <Button disabled={busy} onClick={() => void copy('html')}>{t('stats.notes.copyHtml')}</Button>
        </div>
        {result.truncated && <Text className="maint-current">{t('stats.notes.truncated')}</Text>}
        <div className="maint-tablewrap" style={{ maxHeight: '48vh' }}>
          <table className="maint-table viz-table">
            <thead><tr>{opts.hash && <th>{t('maintenance.lost.colHash')}</th>}<th>{t('maintenance.lost.colSubject')}</th>{opts.author && <th>{t('maintenance.lost.colAuthor')}</th>}{opts.body && <th>{t('stats.notes.colBody')}</th>}</tr></thead>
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
