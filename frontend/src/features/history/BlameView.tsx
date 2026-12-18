import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Dropdown, Option, Spinner, ToggleButton } from '@fluentui/react-components'
import { ArrowLeftRegular } from '@fluentui/react-icons'
import { api, errorMessage, type Blame } from '../../api'
import { CodeLine } from '../../components/code/CodeView'
import { useLineLayout } from '../../components/code/lineLayout'
import { DiffWrapToggle, useDiffWrap } from '../../components/DiffView'
import { setSettings, useSettings } from '../../state/settings'
import { codeRowHeight } from '../../state/themePalette'
import { ContextMenu } from '../../components/ContextMenu'
import { useRepo } from '../../state/repo'
import { useSelectAll } from '../../components/code/useSelectAll'
import { useHighlight, useHighlightLang } from '../../components/code/useHighlight'

const ROW_H = 18
const OVERSCAN = 20
/** Indexed by `blameDetectMoves` (0..3). */
const MOVE_OPTIONS = ['off', 'file', 'sameCommit', 'anyCommit'] as const

/**
 * `git blame` of one file at a revision: the commit (hash, author, date,
 * summary) on the first line of every run of lines from the same commit, the
 * line number and the text. Clicking the commit selects it in the history.
 */
export function BlameView({ rev: baseRev, path: basePath, onSelectCommit }: { rev: string; path: string; onSelectCommit?: (hash: string) => void }) {
  const { t } = useTranslation()
  // "Blame previous revision" stacks {rev, path} entries on top of the props; Back pops.
  const [stack, setStack] = useState<{ rev: string; path: string }[]>([])
  useEffect(() => setStack([]), [baseRev, basePath])
  const top = stack[stack.length - 1]
  const rev = top?.rev ?? baseRev, path = top?.path ?? basePath
  const { blameIgnoreWhitespace, blameDetectMoves } = useSettings()
  const { notify } = useRepo()
  const [menu, setMenu] = useState<{ x: number; y: number; hash: string } | null>(null)
  const [blame, setBlame] = useState<Blame | null>(null)
  const [err, setErr] = useState('')
  const [scrollTop, setScrollTop] = useState(0)
  const [viewH, setViewH] = useState(400)
  const scroller = useRef<HTMLDivElement>(null)

  useEffect(() => {
    setBlame(null); setErr('')
    let live = true
    api.getBlame(rev, path, { ignoreWhitespace: blameIgnoreWhitespace, detectMoves: blameDetectMoves })
      .then(b => live && setBlame(b)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [rev, path, blameIgnoreWhitespace, blameDetectMoves])

  useEffect(() => {
    const el = scroller.current
    if (!el) return
    const ro = new ResizeObserver(() => setViewH(el.clientHeight))
    ro.observe(el); setViewH(el.clientHeight)
    return () => ro.disconnect()
  }, [blame])

  // Index of the run (block of consecutive lines from one commit) of every line.
  const { runStart, runIndex, maxLen } = useMemo(() => {
    const lines = blame?.lines ?? []
    const runStart: boolean[] = [], runIndex: number[] = []
    let run = -1, maxLen = 0
    lines.forEach((l, i) => {
      const start = i === 0 || lines[i - 1].hash !== l.hash
      if (start) run++
      runStart.push(start); runIndex.push(run)
      maxLen = Math.max(maxLen, l.text.length + (l.text.split('\t').length - 1) * 3)
    })
    return { runStart, runIndex, maxLen }
  }, [blame])

  const texts = useMemo(() => (blame?.lines ?? []).map(l => l.text), [blame])
  const lang = useHighlightLang(path, texts)
  const { tabSize, codeFontSize } = useSettings()
  const rowH = codeRowHeight(codeFontSize, ROW_H)
  const [wrap] = useDiffWrap()
  const layout = useLineLayout(texts, { wrap, rowH, tabSize, scroller })
  const [first, last] = layout.range(scrollTop, viewH, OVERSCAN)
  const html = useHighlight(texts, lang, [first, last])
  const sel = useSelectAll(() => texts.join('\n') + '\n', texts)

  const bar = (
    <div className="code-bar">
      {stack.length > 0 && (
        <Button size="small" appearance="subtle" icon={<ArrowLeftRegular />} onClick={() => setStack(s => s.slice(0, -1))}>{t('history.blame.back')}</Button>
      )}
      <span className="code-bar-title" title={path}>
        {stack.length > 0 ? t('history.blame.titleOf', { rev: rev.slice(0, 7), path }) : t('history.blame.title', { path })}
      </span>
      <ToggleButton size="small" checked={blameIgnoreWhitespace}
                    onClick={() => setSettings({ blameIgnoreWhitespace: !blameIgnoreWhitespace })}>{t('history.blame.ignoreWhitespace')}</ToggleButton>
      <Dropdown size="small" aria-label={t('history.blame.detectMoves')} style={{ minWidth: 0, width: 190 }}
                value={t(`history.blame.move.${MOVE_OPTIONS[blameDetectMoves]}`)} selectedOptions={[String(blameDetectMoves)]}
                onOptionSelect={(_, d) => d.optionValue && setSettings({ blameDetectMoves: Number(d.optionValue) as 0 | 1 | 2 | 3 })}>
        {MOVE_OPTIONS.map((name, i) => <Option key={name} value={String(i)}>{t(`history.blame.move.${name}`)}</Option>)}
      </Dropdown>
      <DiffWrapToggle />
    </div>
  )
  const message = err ? err
    : !blame ? null
    : blame.tooLarge ? t('history.blame.tooLarge', { path })
    : blame.binary ? t('history.blame.binary', { path }) : ''
  if (err || !blame || message) {
    return (
      <div className="code-host">
        {bar}
        <div className="diff-empty">{!err && !blame ? <Spinner size="tiny" label={t('history.blame.loading')} /> : message}</div>
      </div>
    )
  }

  const lines = blame.lines
  const digits = String(lines.length).length
  const menuCommit = menu ? blame.commits[menu.hash] : undefined

  return (
    <div className="code-host">
    {bar}
    <div className={`blame${wrap ? ' wrap' : ''}${sel.className}`} {...sel.props} style={{ lineHeight: `${rowH}px` }} ref={scroller} onScroll={e => setScrollTop(e.currentTarget.scrollTop)}>
      <div style={{ height: layout.total, position: 'relative', minWidth: wrap ? undefined : `calc(${maxLen + digits + 4}ch + var(--blame-gutter))` }}>
        {lines.slice(first, last).map((l, k) => {
          const i = first + k
          const c = blame.commits[l.hash]
          const title = c ? `${c.hash.slice(0, 10)}  ${c.author} <${c.authorEmail}>\n${new Date(c.authorTime * 1000).toLocaleString()}\n\n${c.summary}${c.filename && c.filename !== path ? `\n\n(${c.filename})` : ''}` : ''
          return (
            <div key={i} className={`blame-row${runIndex[i] % 2 ? ' odd' : ''}${runStart[i] ? ' start' : ''}`} style={{ top: layout.top(i), height: layout.height(i) }}>
              <span className="blame-commit" title={title} onClick={() => onSelectCommit?.(l.hash)}
                    onContextMenu={e => { e.preventDefault(); e.stopPropagation(); setMenu({ x: e.clientX, y: e.clientY, hash: l.hash }) }}>
                {runStart[i] && c && <>
                  <span className="blame-hash">{c.hash.slice(0, 7)}</span>
                  <span className="blame-author">{c.author}</span>
                  <span className="blame-date">{new Date(c.authorTime * 1000).toLocaleDateString()}</span>
                  <span className="blame-summary">{c.summary}</span>
                </>}
              </span>
              <span className="blame-ln" style={{ width: `${digits + 1}ch` }}>{i + 1}</span>
              <CodeLine html={html(i)} text={l.text} />
            </div>
          )
        })}
      </div>
    </div>
    {menu && <ContextMenu x={menu.x} y={menu.y} onClose={() => setMenu(null)} items={[
      { label: t('history.blame.selectCommit'), disabled: !onSelectCommit, onClick: () => onSelectCommit?.(menu.hash) },
      ...(menuCommit?.previous ? [{
        label: t('history.blame.blamePrevious'),
        onClick: () => setStack(s => [...s, { rev: menuCommit.previous, path: menuCommit.previousFilename || path }]),
      }] : []),
      { label: t('history.blame.copyHash'), onClick: () => {
        navigator.clipboard?.writeText(menu.hash).then(() => notify(t('history.blame.hashCopied')), () => notify(t('history.copyFailed'), 'error'))
      } },
    ]} />}
    </div>
  )
}
