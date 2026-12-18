import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import {
  Badge, Button, Checkbox, Combobox, Dropdown, Field, Input, MessageBar, MessageBarBody, Option, Radio, RadioGroup, Spinner, Tab, TabList,
} from '@fluentui/react-components'
import { api, errorMessage, newOpId, type Branch, type PushOptions, type Tag } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm, useDontAskAgain } from '../../state/useConfirm'
import { ProgressDialog } from './ProgressDialog'
import { useDefaultRemote } from './useDefaultRemote'
import {
  applyHeads, dangerLines, initialRows, pushFormError, pushOptions, refreshRows, remoteNameFor, type PushMode, type PushRow,
} from './pushForm'
import './remote.css'

const RECURSE: { value: PushOptions['recurseSubmodules']; key: 'remote.push.recurseNone' | 'remote.push.recurseCheck' | 'remote.push.recurseOnDemand' }[] = [
  { value: '', key: 'remote.push.recurseNone' }, { value: 'check', key: 'remote.push.recurseCheck' }, { value: 'on-demand', key: 'remote.push.recurseOnDemand' },
]

const short = (h: string) => h.slice(0, 8)

/**
 * Git Extensions' "Push" dialog: remote, then the current branch under another name, several branches
 * (with delete and per-row force), all branches, or tags. Force pushes and deletions ask for confirmation.
 * `initial.branch` (a non-current branch) opens "Several branches" with just that row checked;
 * `initial.commit` pushes that commit to a remote branch name.
 */
export function PushDialog({ initial, onClose }: {
  initial?: Partial<Pick<PushOptions, 'remote' | 'branch' | 'tagName'>> & { commit?: string }
  onClose: () => void
}) {
  const { t } = useTranslation()
  const { status } = useRepo()
  const askForce = useConfirm('forcePush')
  const dontAskForce = useDontAskAgain('forcePush')
  const { remotes, defaultRemote } = useDefaultRemote()
  const [remote, setRemote] = useState(initial?.remote ?? '')
  const remoteTouched = useRef(!!initial?.remote)
  const [branches, setBranches] = useState<Branch[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const commit = initial?.commit ?? ''
  const current = branches.find(b => !b.isRemote && b.isCurrent)
  const pick = !commit && initial?.branch && initial.branch !== status?.branch ? initial.branch : ''

  const [tab, setTab] = useState<'branches' | 'tags'>(initial?.tagName ? 'tags' : 'branches')
  const [branchMode, setBranchMode] = useState<'current' | 'several' | 'all'>(commit || pick ? 'several' : 'current')
  const [tagMode, setTagMode] = useState<'tag' | 'tags'>(initial?.tagName ? 'tag' : 'tags')
  const mode: PushMode = tab === 'branches' ? branchMode : tagMode

  const [remoteBranch, setRemoteBranch] = useState('')
  const rbTouched = useRef(false)
  const [rows, setRows] = useState<PushRow[]>(() => commit
    ? [{ local: commit, remote: '', push: true, force: false, del: false, isNew: false }] : [])
  const [heads, setHeads] = useState<string[] | null>(null)
  const [headsBusy, setHeadsBusy] = useState(false)
  const [headsError, setHeadsError] = useState('')
  const [loadError, setLoadError] = useState('')
  const headsOp = useRef('')
  const remoteRef = useRef('')
  const [tagName, setTagName] = useState(initial?.tagName ?? '')
  const [setUpstream, setSetUpstream] = useState(!status?.upstream)
  const [alsoTags, setAlsoTags] = useState(false)
  const [force, setForce] = useState(false)
  const [forceIfIncludes, setForceIfIncludes] = useState(false)
  const [recurse, setRecurse] = useState<PushOptions['recurseSubmodules']>('')
  const [confirm, setConfirm] = useState<PushOptions | null>(null)
  const [job, setJob] = useState<PushOptions | null>(null)

  useEffect(() => {
    let live = true
    api.listBranches().then(bs => { if (live) setBranches(bs ?? []) }).catch(e => { if (live) setLoadError(errorMessage(e)) })
    api.listTags().then(ts => { if (live) setTags(ts ?? []) }).catch(e => { if (live) setLoadError(errorMessage(e)) })
    return () => { live = false }
  }, [])
  useEffect(() => { if (!remoteTouched.current && defaultRemote) setRemote(defaultRemote) }, [defaultRemote])

  const remoteName = remote.trim()
  remoteRef.current = remoteName
  // Rows follow the remote: the remote names (and which branches are new) depend on it. The commit row stays as is.
  useEffect(() => {
    setHeads(null); setHeadsError('')
    if (commit) return
    setRows(prev => {
      const fresh = initialRows(branches, remoteName, null)
      const seeded = prev.length === 0 && pick ? fresh.map(r => ({ ...r, push: r.local === pick })) : fresh
      return refreshRows(prev, seeded)
    })
  }, [branches, remoteName, commit, pick])
  useEffect(() => {
    if (current && !rbTouched.current) setRemoteBranch(remoteNameFor(current, remoteName))
  }, [current, remoteName])

  const form = {
    remote, mode, branch: current?.name ?? '', remoteBranch, rows, tagName, setUpstream, tags: alsoTags,
    force, forceIfIncludes, recurseSubmodules: recurse,
  }
  const opts = useMemo(() => pushOptions(form), [remote, mode, current, remoteBranch, rows, tagName, setUpstream, alsoTags, force, forceIfIncludes, recurse]) // eslint-disable-line react-hooks/exhaustive-deps
  const error = pushFormError(opts, mode, branches.filter(b => !b.isRemote).map(b => b.name))
  const anyRowForce = mode === 'several' && rows.some(r => r.push && !r.del && r.force)
  const lines = dangerLines(opts, remoteName)

  const patchRow = (i: number, p: Partial<PushRow>) => setRows(rs => rs.map((r, j) => (j === i ? { ...r, ...p } : r)))
  const getHeads = async () => {
    const asked = remoteName
    const id = newOpId('lsremote')
    headsOp.current = id
    setHeadsBusy(true); setHeadsError('')
    try {
      const hs = await api.listRemoteBranches(id, asked)
      if (remoteRef.current !== asked) return // the remote changed meanwhile
      const names = (hs ?? []).map(h => h.name)
      setHeads(names)
      setRows(rs => applyHeads(rs, names))
    } catch (e) {
      if (remoteRef.current === asked) setHeadsError(errorMessage(e))
    } finally { setHeadsBusy(false); headsOp.current = '' }
  }

  const submit = () => (lines.length > 0 ? askForce(() => setConfirm(opts), () => setJob(opts)) : setJob(opts))

  if (job) return <ProgressDialog title={t('remote.push.title')} start={id => api.push(id, job)} onClose={onClose} />
  if (confirm) {
    return (
      <Dialog title={t('remote.push.title')} ignoreBackdropClick onClose={() => setConfirm(null)} actions={<>
        <Button onClick={() => setConfirm(null)}>{t('common.cancel')}</Button>
        <Button appearance="primary" className="btn-danger" onClick={() => { dontAskForce.commit(); setJob(confirm); setConfirm(null) }}>{t('remote.push.pushAnyway')}</Button></>}>
        <div className="remote-form">
          <div>{t('remote.push.dangerIntro', { remote: remoteName })}</div>
          <ul className="push-danger">{dangerLines(confirm, remoteName).map(l => <li key={l}>{l}</li>)}</ul>
          {dontAskForce.checkbox}
        </div>
      </Dialog>
    )
  }

  const rowsTable: ReactNode = (
    <div className="push-rows">
      <div className="remote-row">
        <Button size="small" disabled={headsBusy || !remoteName} onClick={getHeads}>{t('remote.push.getBranches')}</Button>
        {headsBusy && <Spinner size="tiny" />}
        {headsBusy && <Button size="small" onClick={() => { void api.cancelOperation(headsOp.current).catch(() => {}) }}>{t('common.cancel')}</Button>}
        {heads && !headsBusy && <span className="push-muted">{t('remote.push.headsCount', { n: heads.length, remote: remoteName })}</span>}
      </div>
      {headsError && <MessageBar intent="error"><MessageBarBody className="remote-error">{headsError}</MessageBarBody></MessageBar>}
      <div className="push-table-scroll">
        <table className="remote-table push-table">
          <thead><tr><th className="c-chk">{t('remote.push.colPush')}</th><th>{t('remote.push.colLocal')}</th><th>{t('remote.push.colRemote')}</th><th className="c-new">{t('remote.push.colNew')}</th><th className="c-chk">{t('remote.push.colForce')}</th><th className="c-chk">{t('remote.push.colDelete')}</th></tr></thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={r.local}>
                <td className="c-chk"><Checkbox aria-label={t('remote.push.rowPush', { name: r.local })} checked={r.push && !r.del} disabled={r.del} onChange={(_, d) => patchRow(i, { push: !!d.checked })} /></td>
                <td className="push-local">{commit && r.local === commit ? <code title={commit}>{short(commit)}</code> : r.local}</td>
                <td><Input size="small" aria-label={t('remote.push.rowRemote', { name: r.local })} value={r.remote} placeholder={commit && r.local === commit ? t('remote.push.remoteBranchName') : undefined}
                           onChange={(_, d) => patchRow(i, { remote: d.value, isNew: false, edited: true })} /></td>
                <td className="c-new">{r.isNew && !r.del && <Badge appearance="tint" color="success" size="small">{t('remote.push.new')}</Badge>}</td>
                <td className="c-chk"><Checkbox aria-label={t('remote.push.rowForce', { name: r.local })} checked={r.force && !r.del} disabled={r.del || !r.push} onChange={(_, d) => patchRow(i, { force: !!d.checked })} /></td>
                <td className="c-chk"><Checkbox aria-label={t('remote.push.rowDelete', { name: r.local })} checked={r.del} onChange={(_, d) => patchRow(i, { del: !!d.checked })} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )

  return (
    <Dialog title={t('remote.push.title')} xwide ignoreBackdropClick onClose={headsBusy ? () => {} : onClose} actions={<>
      <Button disabled={headsBusy} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" className={lines.length > 0 ? 'btn-danger' : undefined} disabled={error !== null || headsBusy} onClick={submit}>{t('remote.push.title')}</Button></>}>
      <div className="remote-form">
        <Field label={t('remote.push.remote')}>
          <Combobox freeform disabled={headsBusy} placeholder={t('remote.push.remotePlaceholder')} value={remote} selectedOptions={remote ? [remote] : []}
                    onChange={e => { remoteTouched.current = true; setRemote(e.target.value) }}
                    onOptionSelect={(_, d) => { remoteTouched.current = true; setRemote(d.optionValue ?? '') }}>
            {remotes.map(n => <Option key={n} value={n}>{n}</Option>)}
          </Combobox>
        </Field>
        <TabList size="small" selectedValue={tab} onTabSelect={(_, d) => setTab(d.value as 'branches' | 'tags')}>
          <Tab value="branches" disabled={headsBusy}>{t('remote.push.tabBranches')}</Tab>
          <Tab value="tags" disabled={headsBusy}>{t('remote.push.tabTags')}</Tab>
        </TabList>

        {tab === 'branches' && <>
          <RadioGroup value={branchMode} onChange={(_, d) => setBranchMode(d.value as typeof branchMode)}>
            <Radio value="current" label={t('remote.push.currentBranch')} disabled={!current || headsBusy} />
            {branchMode === 'current' && current && (
              <div className="remote-row push-indent">
                <Field label={t('remote.push.branch')}><span className="remote-name">{current.name}</span></Field>
                <Field label={t('remote.push.toRemoteBranch')} className="grow">
                  <Input value={remoteBranch} onChange={(_, d) => { rbTouched.current = true; setRemoteBranch(d.value) }} />
                </Field>
              </div>
            )}
            <Radio value="several" label={t('remote.push.several')} disabled={headsBusy} />
            {branchMode === 'several' && rowsTable}
            <Radio value="all" label={t('remote.push.allBranches')} disabled={headsBusy} />
          </RadioGroup>
        </>}
        {tab === 'tags' && (
          <RadioGroup value={tagMode} onChange={(_, d) => setTagMode(d.value as typeof tagMode)}>
            <Radio value="tag" label={t('remote.push.oneTag')} disabled={headsBusy} />
            {tagMode === 'tag' && (
              <div className="push-indent">
                <Combobox freeform placeholder={t('remote.push.tagPlaceholder')} value={tagName} selectedOptions={tagName ? [tagName] : []}
                          onChange={e => setTagName(e.target.value)} onOptionSelect={(_, d) => setTagName(d.optionValue ?? '')}>
                  {tags.map(tg => <Option key={tg.name} value={tg.name}>{tg.name}</Option>)}
                </Combobox>
              </div>
            )}
            <Radio value="tags" label={t('remote.push.allTags')} disabled={headsBusy} />
          </RadioGroup>
        )}

        <div className="push-options">
          {tab === 'branches' && <Checkbox label={t('remote.push.setUpstream')} disabled={mode !== 'current'} checked={mode === 'current' && setUpstream}
                                           onChange={(_, d) => setSetUpstream(!!d.checked)} />}
          {tab === 'branches' && <Checkbox label={t('remote.push.alsoTags')} disabled={mode === 'all'} checked={mode !== 'all' && alsoTags}
                                           onChange={(_, d) => setAlsoTags(!!d.checked)} />}
          <Checkbox label={t('remote.push.forceLease')} checked={force} onChange={(_, d) => setForce(!!d.checked)} />
          <Checkbox label={t('remote.push.forceIncludes')} disabled={!force && !anyRowForce} checked={forceIfIncludes && (force || anyRowForce)}
                    onChange={(_, d) => setForceIfIncludes(!!d.checked)} />
          <Field label={t('remote.push.recurse')}>
            <Dropdown value={t(RECURSE.find(r => r.value === recurse)?.key ?? 'remote.push.recurseNone')} selectedOptions={[recurse]}
                      onOptionSelect={(_, d) => setRecurse((d.optionValue ?? '') as PushOptions['recurseSubmodules'])}>
              {RECURSE.map(r => <Option key={r.value} value={r.value}>{t(r.key)}</Option>)}
            </Dropdown>
          </Field>
        </div>
        {loadError && <MessageBar intent="error"><MessageBarBody className="remote-error">{loadError}</MessageBarBody></MessageBar>}
        {remotes.length === 0 && <MessageBar intent="warning"><MessageBarBody>{t('remote.push.noRemotes')}</MessageBarBody></MessageBar>}
        {error && <MessageBar intent="error"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
