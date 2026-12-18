import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Button, Checkbox, Field, Input, Radio, RadioGroup, Spinner, Text,
} from '@fluentui/react-components'
import { DocumentRegular, FolderOpenRegular, SearchRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import type { ConfirmKey } from '../../state/confirmations'
import { useDontAskAgain } from '../../state/useConfirm'
import { archivePrefix } from '../patch/patchForm'

/** Yes/No question (Git Extensions' MessageBox confirmations). */
export function ConfirmDialog({ title, text, okLabel, danger, confirmKey, disabled, onOk, onClose }: {
  title: string; text: string; okLabel?: string; danger?: boolean; disabled?: boolean; confirmKey?: ConfirmKey; onOk: () => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const { checkbox, commit } = useDontAskAgain(confirmKey ?? 'discardChanges')
  const dontAsk = confirmKey ? checkbox : null
  return (
    <Dialog title={title} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" className={danger ? 'btn-danger' : undefined} disabled={disabled}
              onClick={() => { if (confirmKey) commit(); onClose(); onOk() }}>{okLabel ?? t('common.ok')}</Button>
    </>}>
      <Text className="pre-wrap">{text}</Text>
      {dontAsk && <div style={{ marginTop: 10 }}>{dontAsk}</div>}
    </Dialog>
  )
}

/** Archive format ids; each is also the file extension. */
const FORMATS = ['zip', 'tar', 'tar.gz'] as const

/** "Archive…": `git archive` of the revision, optionally restricted to a path. */
export function ArchiveDialog({ rev, path, onClose }: { rev: string; path: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { root, run, notify } = useRepo()
  const [format, setFormat] = useState<(typeof FORMATS)[number]>('zip')
  const [restrict, setRestrict] = useState(path !== '')
  const [restrictPath, setRestrictPath] = useState(path)
  const [prefix, setPrefix] = useState('')
  const [busy, setBusy] = useState(false)
  const repoName = root.split(/[\\/]/).pop() || 'archive'

  const save = async () => {
    const what = restrict && restrictPath ? `-${restrictPath.replace(/[\\/]+$/, '').split('/').pop()}` : ''
    let out = ''
    try {
      out = await api.pickSaveFile(t('history.archive.saveAs'), `${repoName}${what}-${rev.slice(0, 8)}.${format}`, t('history.archive.filterName', { format }), `*.${format}`)
    } catch (e) { notify(errorMessage(e), 'error'); return }
    if (!out) return
    setBusy(true)
    const ok = await run(() => api.archive({ revision: rev, path: restrict ? restrictPath.trim() : '', format, output: out, prefix: archivePrefix(prefix) }).then(() => true), false)
    setBusy(false)
    if (ok) { notify(t('history.archive.saved', { path: out })); onClose() }
  }

  return (
    <Dialog ignoreBackdropClick title={t('history.archive.title')} onClose={busy ? () => {} : onClose} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={busy || (restrict && !restrictPath.trim())} onClick={save}>
        {busy ? <Spinner size="extra-tiny" /> : t('history.archive.saveAsButton')}
      </Button></>}>
      <Field label={t('history.archive.revision')}><Input readOnly value={rev} /></Field>
      <Field label={t('history.archive.format')}>
        <RadioGroup layout="horizontal" value={format} onChange={(_, d) => setFormat(d.value as typeof format)}>
          {FORMATS.map(f => <Radio key={f} value={f} label={f} />)}
        </RadioGroup>
      </Field>
      <Checkbox label={t('history.archive.restrict')} checked={restrict} onChange={(_, d) => setRestrict(!!d.checked)} />
      <Input disabled={!restrict} value={restrictPath} onChange={(_, d) => setRestrictPath(d.value)} placeholder={t('history.archive.pathPlaceholder')} />
      <Field label={t('history.archive.prefix')}>
        <Input value={prefix} onChange={(_, d) => setPrefix(d.value)} placeholder={`${repoName}/`} />
      </Field>
    </Dialog>
  )
}

const MAX_MATCHES = 500

/** "Find file…": search the tree's paths, Enter selects the file in the tree. */
export function FindFileDialog({ paths, onPick, onClose }: { paths: string[]; onPick: (path: string) => void; onClose: () => void }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const [active, setActive] = useState(0)
  const listRef = useRef<HTMLDivElement>(null)

  const matches = useMemo(() => {
    const s = q.trim().toLowerCase()
    if (!s) return []
    const words = s.split(/\s+/)
    const out: string[] = []
    for (const p of paths) {
      const l = p.toLowerCase()
      if (words.every(w => l.includes(w))) { out.push(p); if (out.length >= MAX_MATCHES) break }
    }
    // Matches in the file name first, then by path.
    const name = (p: string) => p.slice(p.lastIndexOf('/') + 1).toLowerCase()
    return out.sort((a, b) => Number(!name(a).includes(words[0])) - Number(!name(b).includes(words[0])) || a.localeCompare(b))
  }, [paths, q])

  useEffect(() => { setActive(0) }, [q])
  useEffect(() => { listRef.current?.querySelector<HTMLElement>(`[data-idx="${active}"]`)?.scrollIntoView({ block: 'nearest' }) }, [active])

  const pick = (p: string | undefined) => { if (p) { onClose(); onPick(p) } }
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setActive(i => Math.min(matches.length - 1, i + 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActive(i => Math.max(0, i - 1)) }
    else if (e.key === 'Enter') { e.preventDefault(); pick(matches[active]) }
  }

  return (
    <Dialog wide title={t('history.findFile.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!matches[active]} onClick={() => pick(matches[active])}>{t('history.findFile.select')}</Button></>}>
      <Input autoFocus contentBefore={<SearchRegular />} placeholder={t('history.findFile.placeholder')}
             value={q} onChange={(_, d) => setQ(d.value)} onKeyDown={onKeyDown} />
      <div className="qp-list find-list" role="listbox" ref={listRef}>
        {q.trim() && matches.length === 0 && <div className="qp-empty">{t('history.findFile.none')}</div>}
        {matches.map((p, i) => {
          const slash = p.lastIndexOf('/')
          return (
            <div key={p} data-idx={i} role="option" aria-selected={i === active} className={`qp-item${i === active ? ' active' : ''}`}
                 onMouseEnter={() => setActive(i)} onClick={() => pick(p)} title={p}>
              <span className="qp-icon"><DocumentRegular /></span>
              <span className="qp-primary">{p.slice(slash + 1)}</span>
              {slash > 0 && <span className="qp-secondary"><FolderOpenRegular /> {p.slice(0, slash)}</span>}
            </div>
          )
        })}
        {matches.length >= MAX_MATCHES && <div className="qp-empty">{t('history.findFile.capped', { count: MAX_MATCHES })}</div>}
      </div>
    </Dialog>
  )
}
