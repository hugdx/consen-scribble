import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Spinner, Tab, TabList } from '@fluentui/react-components'
import { api, EMPTY_LOG_FILTERS, errorMessage, type CommitDetail, type FileContent, type FileDiff, type GraphRow } from '../../api'
import { Dialog } from '../../components/Dialog'
import { DiffView } from '../../components/DiffView'
import { DiffToolbar } from '../../components/DiffToolbar'
import { toDiffOptions } from '../../components/diffOptions'
import { useDiffPrefs } from '../../components/useDiffPrefs'
import { setSettings, useSettings } from '../../state/settings'
import { Splitter, useSplitSize } from '../../components/Splitter'
import { BlameView } from './BlameView'
import { CommitDiff } from './CommitDetails'
import { fmtSize } from './FileTreePanel'
import { CodeView } from '../../components/code/CodeView'

const PAGE = 500
type FhTab = 'view' | 'diff' | 'blame'

/**
 * "View history" (Git Extensions' File History): the commits that changed a
 * file or directory, with the file's content, diff and blame at the selected
 * commit. `isDir` restricts the tabs to the diff of the files under the folder.
 */
export function FileHistoryDialog({ path, isDir, rev, initialTab, onSelectCommit, onClose }: {
  path: string; isDir: boolean; rev: string; initialTab?: FhTab; onSelectCommit?: (hash: string) => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const [rows, setRows] = useState<GraphRow[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [err, setErr] = useState('')
  const [allRefs, setAllRefs] = useState(true)
  const { fileHistoryFollow, fileHistoryExactRenames } = useSettings()
  const follow = !isDir && fileHistoryFollow
  const followExact = follow && fileHistoryExactRenames
  const [sel, setSel] = useState<string | null>(null)
  const [tab, setTab] = useState<FhTab>(initialTab ?? (isDir ? 'diff' : 'view'))
  const [listH, setListH, listInit] = useSplitSize('layout.fileHistoryListHeight', 220)
  const gen = useRef(0)
  const pathspec = isDir ? path + '/' : path

  const load = useCallback(async (reset: boolean, skip: number) => {
    const g = reset ? ++gen.current : gen.current
    setLoading(true)
    try {
      const page = await api.getLog({ ...EMPTY_LOG_FILTERS, skip, limit: PAGE, allRefs, revision: '', path: pathspec, search: '', follow, followExact })
      if (g !== gen.current) return
      setRows(prev => reset ? page.rows : [...prev, ...page.rows])
      setHasMore(page.hasMore)
      if (reset) setSel(page.rows.find(r => r.commit.hash === rev)?.commit.hash ?? page.rows[0]?.commit.hash ?? null)
    } catch (e) {
      if (g === gen.current) setErr(errorMessage(e))
    } finally {
      if (g === gen.current) setLoading(false)
    }
  }, [allRefs, pathspec, rev, follow, followExact])

  useEffect(() => { void load(true, 0) }, [load])

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const i = rows.findIndex(r => r.commit.hash === sel)
    const n = rows[Math.min(rows.length - 1, Math.max(0, i + (e.key === 'ArrowDown' ? 1 : -1)))]
    if (n) setSel(n.commit.hash)
  }

  const selected = rows.find(r => r.commit.hash === sel)?.commit
  const selPath = selected?.path || path

  return (
    <Dialog xwide title={t('history.fileHistory.title', { path: pathspec })} onClose={onClose} actions={<>
      {onSelectCommit && <Button disabled={!sel} onClick={() => { if (sel) { onSelectCommit(sel); onClose() } }}>{t('history.fileHistory.selectInHistory')}</Button>}
      <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
      <div className="fh">
        <div className="fh-bar">
          <Checkbox label={t('history.filter.allBranches')} checked={allRefs} onChange={(_, d) => setAllRefs(!!d.checked)} />
          {!isDir && <Checkbox label={t('history.fileHistory.followRenames')} checked={fileHistoryFollow} onChange={(_, d) => setSettings({ fileHistoryFollow: !!d.checked })} />}
          {!isDir && <Checkbox label={t('history.fileHistory.exactRenames')} checked={fileHistoryExactRenames} disabled={!fileHistoryFollow}
                               onChange={(_, d) => setSettings({ fileHistoryExactRenames: !!d.checked })} />}
          {loading && <Spinner size="extra-tiny" label={t('common.loading')} />}
          <span className="spacer" />
          <span className="muted">{t('history.fileHistory.count', { count: rows.length, more: hasMore ? '+' : '' })}</span>
        </div>
        <div className="fh-list" style={{ height: listH }} tabIndex={0} onKeyDown={onKeyDown}>
          {err && <div className="history-details-empty">{err}</div>}
          {!err && !loading && rows.length === 0 && <div className="history-details-empty">{t('history.fileHistory.noCommits', { path: pathspec })}</div>}
          {rows.map(r => {
            const c = r.commit
            return (
              <div key={c.hash} className={`fh-row${c.hash === sel ? ' selected' : ''}`} onMouseDown={() => setSel(c.hash)}
                   onDoubleClick={() => { if (onSelectCommit) { onSelectCommit(c.hash); onClose() } }}>
                <span className="fh-subject" title={c.subject}>{c.subject}
                  {c.path && c.path !== path && <span className="muted"> ← {c.path}</span>}</span>
                <span className="fh-author">{c.authorName}</span>
                <span className="fh-date">{new Date(c.authorDate * 1000).toLocaleString()}</span>
                <span className="fh-hash">{c.shortHash}</span>
              </div>
            )
          })}
          {hasMore && !loading && <div className="fh-more"><Button size="small" appearance="subtle" onClick={() => load(false, rows.length)}>{t('history.fileHistory.loadMore')}</Button></div>}
        </div>
        <Splitter dir="row" size={listH} onChange={setListH} initial={listInit} min={80} minRest={160} />
        <div className="fh-detail">
          <TabList size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as FhTab)}>
            {!isDir && <Tab value="view">{t('history.fileHistory.tabView')}</Tab>}
            <Tab value="diff">{t('history.fileHistory.tabDiff')}</Tab>
            {!isDir && <Tab value="blame">{t('history.fileHistory.tabBlame')}</Tab>}
          </TabList>
          <div className="fh-pane">
            {!selected ? <div className="diff-empty">{t('history.fileHistory.selectCommit')}</div>
              : tab === 'view' ? <FileAt rev={selected.hash} path={selPath} />
              : tab === 'blame' ? <BlameView rev={selected.hash} path={selPath} onSelectCommit={h => setSel(h)} />
              : isDir ? <FolderDiff hash={selected.hash} dir={path} />
              : <FileDiffAt hash={selected.hash} path={selPath} />}
          </div>
        </div>
      </div>
    </Dialog>
  )
}

function FileAt({ rev, path }: { rev: string; path: string }) {
  const { t } = useTranslation()
  const [c, setC] = useState<FileContent | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    setC(null); setErr('')
    let live = true
    api.getFileContent(rev, path).then(x => live && setC(x)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [rev, path])
  if (err) return <div className="diff-empty">{/does not exist|exists on disk|not a file/.test(err) ? t('history.fileHistory.deleted', { path }) : err}</div>
  if (!c) return <div className="diff-empty"><Spinner size="tiny" label={t('common.loading')} /></div>
  if (c.tooLarge) return <div className="diff-empty">{t('history.fileHistory.tooLarge', { path, size: fmtSize(c.size) })}</div>
  if (c.binary) return <div className="diff-empty">{t('history.fileHistory.binary', { path, size: fmtSize(c.size) })}</div>
  return <div className="fh-scroll"><CodeView text={c.text} path={path} /></div>
}

function FileDiffAt({ hash, path }: { hash: string; path: string }) {
  const [d, setD] = useState<FileDiff | null>(null)
  const [err, setErr] = useState('')
  const [prefs] = useDiffPrefs()
  const opts = toDiffOptions(prefs, 0)
  const optsKey = JSON.stringify(opts)
  useEffect(() => {
    setD(null); setErr('')
    let live = true
    api.getCommitFileDiff(hash, path, opts).then(x => live && setD(x)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [hash, path, optsKey]) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="history-diff">
      <div className="history-diff-title"><span className="history-diff-path">{path}</span><span className="spacer" /><DiffToolbar /></div>
      {err ? <div className="diff-empty">{err}</div> : <DiffView diff={d} />}
    </div>
  )
}

function FolderDiff({ hash, dir }: { hash: string; dir: string }) {
  const { t } = useTranslation()
  const [detail, setDetail] = useState<CommitDetail | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    setDetail(null); setErr('')
    let live = true
    api.getCommitDetail(hash).then(x => live && setDetail(x)).catch(e => live && setErr(errorMessage(e)))
    return () => { live = false }
  }, [hash])
  const files = useMemo(() => (detail?.files ?? []).filter(f => f.path.startsWith(dir + '/') || f.oldPath?.startsWith(dir + '/')), [detail, dir])
  if (err) return <div className="diff-empty">{err}</div>
  if (!detail) return <div className="diff-empty"><Spinner size="tiny" label={t('common.loading')} /></div>
  return <CommitDiff source={{ kind: 'commit', hash, parents: detail.commit.parents ?? [], parent: 0 }} files={files} />
}
