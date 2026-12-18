import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Button, Spinner, Text, Textarea, Tooltip } from '@fluentui/react-components'
import { ArrowDownRegular, ArrowUpRegular, MergeRegular } from '@fluentui/react-icons'
import { useTranslation } from 'react-i18next'
import { api, errorMessage } from '../../api'
import type { MergeDocument } from '../../api/types'
import { CodeLine, CodeView, splitLines } from '../../components/code/CodeView'
import { useHighlight, useHighlightLang, type LineHtml } from '../../components/code/useHighlight'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { useCloseOnRootChange } from '../hosting/hostingHooks'
import { scopedValue, type Scoped } from '../submodules/submoduleText'
import {
  choose, chooseAllUnresolved, chunkResult, collapseText, conflictIndexes, detectEol, editChunk, initMerge, isDirty,
  nextConflict, resetChunk, resultText, unresolvedCount, type Choice, type MergeState,
} from './mergeModel'
import { altNavDirection, needsDiscardConfirm, shownLines, unsupportedRoute } from './mergeRoute'
import './mergeeditor.css'

type Loaded = { doc: MergeDocument; error: '' } | { doc: null; error: string }

const CTX = 3

/** The lines of a side (none for an empty side), without line ends. */
function sideLines(text: string): string[] {
  return text === '' ? [] : splitLines(text).map(l => l.replace(/\r$/, ''))
}

const CAP = 500 // lines of one side or text chunk drawn before "show all"

function Lines({ lines, html, from = 0, to = lines.length }: { lines: string[]; html: LineHtml; from?: number; to?: number }) {
  return <>{lines.slice(from, to).map((l, k) => <div key={from + k} className="me-line"><CodeLine html={html(from + k)} text={l} /></div>)}</>
}

function ShowAll({ total, shown, onClick }: { total: number; shown: number; onClick: () => void }) {
  const { t } = useTranslation()
  return shown < total ? <button type="button" className="me-expand" onClick={onClick}>{t('mergeEditor.showAll', { count: total - shown })}</button> : null
}

function SideColumn({ title, text, lang, cls }: { title: string; text: string; lang: string; cls: string }) {
  const lines = useMemo(() => sideLines(text), [text])
  const [pages, setPages] = useState(1)
  const n = shownLines(lines.length, CAP, pages)
  const html = useHighlight(lines, lang, [0, n])
  return (
    <div className={`me-col ${cls}`}>
      <div className="me-col-title">{title}</div>
      <div className="me-col-body"><Lines lines={lines} html={html} to={n} /><ShowAll total={lines.length} shown={n} onClick={() => setPages(p => p + 1)} /></div>
    </div>
  )
}

function TextRow({ text, position, lang }: { text: string; position: 'before' | 'after' | 'between' | 'all'; lang: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [pages, setPages] = useState(1)
  const lines = useMemo(() => sideLines(text), [text])
  const c = useMemo(() => collapseText(text, CTX, position), [text, position])
  const collapsed = !open && c.hidden > 0
  // Collapsed: only the visible head and tail are highlighted (as one text); expanded: the lines drawn so far.
  const view = useMemo(() => (collapsed ? [...c.head, ...c.tail] : lines), [collapsed, c, lines])
  const n = collapsed ? view.length : shownLines(lines.length, CAP, pages)
  const html = useHighlight(view, lang, [0, n])
  if (collapsed) {
    return (
      <div className="me-text">
        <Lines lines={view} html={html} from={0} to={c.head.length} />
        <button type="button" className="me-expand" onClick={() => setOpen(true)}>{t('mergeEditor.unchanged', { count: c.hidden })}</button>
        <Lines lines={view} html={html} from={c.head.length} />
      </div>
    )
  }
  return <div className="me-text"><Lines lines={lines} html={html} to={n} /><ShowAll total={lines.length} shown={n} onClick={() => setPages(p => p + 1)} /></div>
}

const CHOICES: { choice: Exclude<Choice, 'manual'>; key: 'local' | 'remote' | 'localRemote' | 'remoteLocal' | 'base' }[] = [
  { choice: 'local', key: 'local' }, { choice: 'remote', key: 'remote' },
  { choice: 'localRemote', key: 'localRemote' }, { choice: 'remoteLocal', key: 'remoteLocal' }, { choice: 'base', key: 'base' },
]

/**
 * The 3-way merge editor: the three stages of a conflicted file, a choice (or an edit) per conflict hunk and the
 * resulting file in a read-only code view. Saving writes the result; "Save and mark resolved" also stages it.
 */
export function MergeEditorDialog({ path, onClose, onSaved, onExternal, onUnsupported }: {
  path: string
  onClose: () => void
  onSaved: () => void
  onExternal: () => void
  /** Binary and deleted conflicts have their own dialogs: the owner closes the editor and opens that one. */
  onUnsupported: (reason: string) => void
}) {
  const { t } = useTranslation()
  const { root, run, notify } = useRepo()
  const openedFor = useRef(root).current
  const rootNow = useRef(root)
  rootNow.current = root
  useCloseOnRootChange(onClose)

  const [loaded, setLoaded] = useState<Scoped<Loaded> | null>(null)
  const [state, setState] = useState<MergeState | null>(null)
  const [tool, setTool] = useState('')
  const [busy, setBusy] = useState(false)
  const [editing, setEditing] = useState<{ index: number; draft: string } | null>(null)
  const [confirmClose, setConfirmClose] = useState(false)
  const [focus, setFocus] = useState(-1)
  const rows = useRef(new Map<number, HTMLElement>())
  const askDiscard = useConfirm('discardMergeEdits')
  const saving = useRef(false)

  useEffect(() => {
    let alive = true
    api.mergeDocument(openedFor, path).then(doc => {
      if (!alive) return
      setLoaded({ root: openedFor, value: { doc, error: '' } })
      if (doc.supported) setState(initMerge(doc.chunks))
    }).catch(e => {
      if (alive) setLoaded({ root: openedFor, value: { doc: null, error: errorMessage(e) } })
    })
    return () => { alive = false }
  }, [openedFor, path])

  useEffect(() => {
    let alive = true
    api.mergeToolName().then(n => { if (alive) setTool(n) }).catch(e => {
      if (!alive) return
      setTool('')
      notify(errorMessage(e), 'error')
    })
    return () => { alive = false }
  }, [notify])

  const data = scopedValue(loaded, root, null)
  const doc = data?.doc ?? null
  const unsupportedReason = doc && !doc.supported ? doc.reason : null

  // Binary and deleted conflicts go to the existing dialogs of the conflict list.
  const reported = useRef<MergeDocument | null>(null)
  useEffect(() => {
    if (unsupportedReason === null || reported.current === doc) return
    reported.current = doc
    if (unsupportedRoute(unsupportedReason) !== 'external') onUnsupported(unsupportedReason)
  }, [unsupportedReason, doc, onUnsupported])

  const result = useMemo(() => (state ? resultText(state) : ''), [state])
  const resultLinesAll = useMemo(() => sideLines(result), [result])
  const lang = useHighlightLang(path, resultLinesAll)
  const eol = useMemo(() => (state ? detectEol(state.chunks) : '\n'), [state])

  const total = state ? conflictIndexes(state).length : 0
  const unresolved = state ? unresolvedCount(state) : 0
  const numbers = useMemo(() => new Map((state ? conflictIndexes(state) : []).map((ci, k) => [ci, k + 1])), [state])
  const update = (fn: (s: MergeState) => MergeState) => setState(s => (s ? fn(s) : s))

  const requestClose = useCallback(() => {
    if (busy) return
    if (state && needsDiscardConfirm(isDirty(state), editing !== null)) askDiscard(() => setConfirmClose(true), onClose)
    else onClose()
  }, [busy, state, editing, askDiscard, onClose])

  const save = async (mark: boolean) => {
    if (!state || saving.current) return
    saving.current = true
    setBusy(true)
    let ok: boolean | undefined
    try {
      ok = await run(async () => { await api.saveMergeResult(openedFor, path, resultText(state), mark); return true })
    } finally {
      saving.current = false
      setBusy(false)
    }
    if (ok && rootNow.current === openedFor) onSaved()
  }

  const goto = useCallback((dir: 1 | -1) => {
    if (!state) return
    const n = state.chunks.length
    const i = nextConflict(state, focus < 0 ? (dir > 0 ? -1 : n) : focus, dir, false)
    if (i === null) return
    setFocus(i)
    rows.current.get(i)?.scrollIntoView({ block: 'nearest' })
  }, [state, focus])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const inEditable = e.target instanceof Element && e.target.closest('textarea, input, [contenteditable]:not([contenteditable="false"])') !== null
      const dir = altNavDirection({ key: e.key, altKey: e.altKey, inEditable }, editing !== null, confirmClose)
      if (dir === null) return
      e.preventDefault()
      goto(dir)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [goto, confirmClose, editing])

  const openIn = (
    <Tooltip content={tool ? t('mergeEditor.openIn', { tool }) : t('mergeEditor.noTool')} relationship="description">
      <Button icon={<MergeRegular />} disabledFocusable={!tool} onClick={() => { if (tool) onExternal() }}>
        {tool ? t('mergeEditor.openIn', { tool }) : t('mergeEditor.openInMergetool')}
      </Button>
    </Tooltip>
  )

  let body: React.ReactNode
  let actions: React.ReactNode
  if (data === null) {
    body = <div className="me-empty"><Spinner size="tiny" label={t('common.loading')} /></div>
    actions = <Button onClick={requestClose}>{t('common.cancel')}</Button>
  } else if (data.error) {
    body = <div className="me-empty">{data.error}</div>
    actions = <Button onClick={requestClose}>{t('common.close')}</Button>
  } else if (unsupportedReason !== null) {
    body = (
      <div className="me-empty">
        <Text block weight="semibold">{t('mergeEditor.unsupported')}</Text>
        <Text block>{unsupportedReason}</Text>
      </div>
    )
    actions = <>{openIn}<Button onClick={requestClose}>{t('common.close')}</Button></>
  } else if (state && doc) {
    const noBase = doc.noBase
    body = (
      <div className="me">
        <div className="me-head">
          <Text weight="semibold">{t('mergeEditor.unresolvedCount', { count: total, unresolved })}</Text>
          <span className="spacer" />
          <Button size="small" icon={<ArrowUpRegular />} disabled={busy || total === 0} title="Alt+Up" /* i18n-ignore */ onClick={() => goto(-1)}>{t('mergeEditor.previous')}</Button>
          <Button size="small" icon={<ArrowDownRegular />} disabled={busy || total === 0} title="Alt+Down" /* i18n-ignore */ onClick={() => goto(1)}>{t('mergeEditor.next')}</Button>
          <Button size="small" disabled={busy || unresolved === 0} onClick={() => update(s => chooseAllUnresolved(s, 'local'))}>{t('mergeEditor.takeAllLocal')}</Button>
          <Button size="small" disabled={busy || unresolved === 0} onClick={() => update(s => chooseAllUnresolved(s, 'remote'))}>{t('mergeEditor.takeAllRemote')}</Button>
        </div>
        <Text className="me-note" size={200}>{t('mergeEditor.note')}</Text>
        <div className="me-split">
          <div className="me-left">
            {state.chunks.map((c, i) => {
              if (!c.conflict) {
                const prev = !!state.chunks[i - 1]?.conflict, next = !!state.chunks[i + 1]?.conflict
                const position = prev && next ? 'between' : next ? 'before' : prev ? 'after' : 'all'
                return <TextRow key={i} text={c.text} position={position} lang={lang} />
              }
              const res = state.res[i]
              const shown = chunkResult(c, res, eol)
              const n = numbers.get(i) ?? 0
              return (
                <div key={i} className={`me-hunk${focus === i ? ' focused' : ''}`} ref={el => { if (el) rows.current.set(i, el); else rows.current.delete(i) }}
                     onMouseDown={() => setFocus(i)}>
                  <div className="me-hunk-title">{t('mergeEditor.conflictN', { n })}</div>
                  <div className={`me-cols${noBase ? ' two' : ''}`}>
                    <SideColumn title={t('mergeEditor.local')} text={c.local} lang={lang} cls="local" />
                    {!noBase && <SideColumn title={t('mergeEditor.base')} text={c.base} lang={lang} cls="base" />}
                    <SideColumn title={t('mergeEditor.remote')} text={c.remote} lang={lang} cls="remote" />
                  </div>
                  <div className="me-result">
                    {shown === null
                      ? <span className="me-unresolved">{t('mergeEditor.hunkUnresolved')}</span>
                      : <SideColumn title={t('mergeEditor.hunkResult')} text={shown} lang={lang} cls="result" />}
                  </div>
                  {editing?.index === i ? (
                    <div className="me-edit">
                      <Textarea className="me-textarea" resize="vertical" value={editing.draft} disabled={busy}
                                aria-label={t('mergeEditor.editLabel', { n })}
                                onChange={(_, d) => setEditing({ index: i, draft: d.value })} />
                      <div className="me-buttons">
                        <Button size="small" appearance="primary" disabled={busy} onClick={() => { update(s => editChunk(s, i, editing.draft)); setEditing(null) }}>{t('mergeEditor.apply')}</Button>
                        <Button size="small" disabled={busy} onClick={() => setEditing(null)}>{t('common.cancel')}</Button>
                      </div>
                    </div>
                  ) : (
                    <div className="me-buttons">
                      {CHOICES.filter(x => !(noBase && x.choice === 'base')).map(x => (
                        <Button key={x.choice} size="small" disabled={busy} appearance={res?.choice === x.choice ? 'primary' : 'secondary'}
                                onClick={() => { setFocus(i); update(s => choose(s, i, x.choice)) }}>{t(`mergeEditor.choice.${x.key}`)}</Button>
                      ))}
                      <Button size="small" disabled={busy} appearance={res?.choice === 'manual' ? 'primary' : 'secondary'}
                              onClick={() => { setFocus(i); setEditing({ index: i, draft: shown ?? c.local }) }}>{t('mergeEditor.edit')}</Button>
                      <Button size="small" appearance="subtle" disabled={busy || !res} onClick={() => update(s => resetChunk(s, i))}>{t('mergeEditor.reset')}</Button>
                    </div>
                  )}
                </div>
              )
            })}
          </div>
          <div className="me-right">
            <CodeView text={result} path={path} />
          </div>
        </div>
      </div>
    )
    actions = <>
      {busy && <Spinner size="tiny" />}
      <Button disabled={busy} onClick={requestClose}>{t('common.cancel')}</Button>
      <Button disabled={busy} onClick={() => { void save(false) }}>{t('common.save')}</Button>
      <Button appearance="primary" disabled={busy || unresolved > 0} onClick={() => { void save(true) }}>{t('mergeEditor.saveMark')}</Button>
    </>
  }

  return (
    <Dialog xwide ignoreBackdropClick title={t('mergeEditor.title', { path })} onClose={busy ? () => {} : requestClose} actions={actions}>
      {body}
      {confirmClose && <ConfirmDialog confirmKey="discardMergeEdits" danger title={t('mergeEditor.discardTitle')}
        text={t('mergeEditor.discardText')} okLabel={t('mergeEditor.discardOk')}
        onOk={onClose} onClose={() => setConfirmClose(false)} />}
    </Dialog>
  )
}
