import { useEffect, useRef, useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Tab, TabList, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { AuthorCount, LanguageLines } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { BarChart } from './charts'
import { foldTop } from './statsModel'
import './stats.css'

const TOP_AUTHORS = 20
const DEFAULT_IGNORE = 'node_modules vendor dist build target bin obj .venv'
const full = (n: number) => n.toLocaleString('en-US')

/** Tools › Statistics: commits by author and lines of code by language. */
export function StatisticsDialog({ onClose }: { onClose: () => void }) {
  const alive = useRef(true)
  const authorsReq = useRef(0)
  const linesReq = useRef(0)
  const [tab, setTab] = useState<'authors' | 'lines'>('authors')
  const [all, setAll] = useState(false)
  const [noMerges, setNoMerges] = useState(false)
  const [authors, setAuthors] = useState<AuthorCount[] | null>(null)
  const [authorsError, setAuthorsError] = useState('')
  const [ignore, setIgnore] = useState(DEFAULT_IGNORE)
  const [langs, setLangs] = useState<LanguageLines[] | null>(null)
  const [langsError, setLangsError] = useState('')
  const [loadingAuthors, setLoadingAuthors] = useState(false)
  const [loadingLangs, setLoadingLangs] = useState(false)
  const busy = loadingAuthors || loadingLangs

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])

  useEffect(() => {
    const id = ++authorsReq.current
    setLoadingAuthors(true); setAuthorsError('')
    api.authorStats(all, noMerges).then(r => { if (alive.current && id === authorsReq.current) setAuthors(r ?? []) })
      .catch(e => { if (alive.current && id === authorsReq.current) { setAuthors(null); setAuthorsError(errorMessage(e)) } })
      .finally(() => { if (alive.current && id === authorsReq.current) setLoadingAuthors(false) })
  }, [all, noMerges])

  const loadLines = () => {
    const id = ++linesReq.current
    setLoadingLangs(true); setLangsError('')
    api.linesByLanguage({ extensions: [], ignoreDirs: ignore.split(/\s+/).filter(Boolean) })
      .then(r => { if (alive.current && id === linesReq.current) setLangs(r ?? []) })
      .catch(e => { if (alive.current && id === linesReq.current) { setLangs(null); setLangsError(errorMessage(e)) } })
      .finally(() => { if (alive.current && id === linesReq.current) setLoadingLangs(false) })
  }
  const linesStarted = useRef(false)
  useEffect(() => {
    if (tab === 'lines' && !linesStarted.current) { linesStarted.current = true; loadLines() }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab])

  const totalCommits = (authors ?? []).reduce((s, a) => s + a.commits, 0)
  const bars = foldTop(authors ?? [], TOP_AUTHORS, a => a.commits,
    rest => ({ name: `Other (${rest.length} authors)`, email: '', commits: rest.reduce((s, a) => s + a.commits, 0) }))
  const totalLines = (langs ?? []).reduce((s, l) => s + l.lines, 0)

  return (
    <Dialog title="Statistics" xwide ignoreBackdropClick onClose={busy ? () => {} : onClose}
      actions={<Button appearance="primary" disabled={busy} onClick={onClose}>Close</Button>}>
      <TabList selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as 'authors' | 'lines')}>
        <Tab value="authors">Commits by author</Tab>
        <Tab value="lines">Lines of code</Tab>
      </TabList>
      {tab === 'authors' && (
        <div className="stats-pane">
          <div className="stats-bar">
            <Checkbox label="All branches" checked={all} onChange={(_, d) => setAll(!!d.checked)} />
            <Checkbox label="Exclude merges" checked={noMerges} onChange={(_, d) => setNoMerges(!!d.checked)} />
            {authors && <Text className="stats-total">{full(totalCommits)} commits by {full(authors.length)} authors</Text>}
          </div>
          {authorsError && <MessageBar intent="error"><MessageBarBody className="remote-error">{authorsError}</MessageBarBody></MessageBar>}
          {loadingAuthors && !authors && <Text className="maint-current">Loading…</Text>}
          {authors && authors.length === 0 && <Text>No commits to count.</Text>}
          {authors && authors.length > 0 && (
            <div className={loadingAuthors ? 'viz-busy' : undefined}>
              <BarChart ariaLabel="Commits by author"
                rows={bars.map((a, i) => ({ key: `${i}:${a.email}`, label: a.name, value: a.commits }))} />
            </div>
          )}
        </div>
      )}
      {tab === 'lines' && (
        <div className="stats-pane">
          <div className="stats-bar">
            <Field label="Ignore folders" hint="Folder names separated by spaces, not paths: a folder with that name is skipped at any depth.">
              <Input value={ignore} disabled={loadingLangs} style={{ minWidth: 380 }}
                     onChange={(_, d) => setIgnore(d.value)} onKeyDown={enterToSubmit(loadLines)} />
            </Field>
            <Button disabled={loadingLangs} onClick={loadLines}>Refresh</Button>
            {langs && <Text className="stats-total">{full(totalLines)} lines in {full(langs.reduce((s, l) => s + l.files, 0))} files</Text>}
          </div>
          {langsError && <MessageBar intent="error"><MessageBarBody className="remote-error">{langsError}</MessageBarBody></MessageBar>}
          {loadingLangs && !langs && <Text className="maint-current">Counting lines…</Text>}
          {langs && langs.length === 0 && <Text>No files to count.</Text>}
          {langs && langs.length > 0 && (
            <div className={loadingLangs ? 'viz-busy' : undefined}>
              <BarChart ariaLabel="Lines of code by language"
                rows={langs.map(l => ({ key: l.language, label: l.language, value: l.lines }))} />
              <div className="maint-tablewrap">
                <table className="maint-table viz-table">
                  <thead><tr><th>Language</th><th className="num">Files</th><th className="num">Lines</th><th className="num">Test lines</th></tr></thead>
                  <tbody>{langs.map(l => (
                    <tr key={l.language}><td>{l.language}</td><td className="num">{full(l.files)}</td><td className="num">{full(l.lines)}</td><td className="num">{full(l.testLines)}</td></tr>
                  ))}</tbody>
                </table>
              </div>
            </div>
          )}
        </div>
      )}
    </Dialog>
  )
}
