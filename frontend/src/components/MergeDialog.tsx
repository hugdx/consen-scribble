import { useEffect, useMemo, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import {
  Button, Checkbox, Combobox, Dropdown, Field, Link, Option, OptionGroup, Radio, RadioGroup, SpinButton, Text, Textarea,
} from '@fluentui/react-components'
import { api, type Branch, type GitFeatures, type MergeOptions, type Tag } from '../api'
import { Dialog } from './Dialog'

const STRATEGIES = ['ort', 'resolve', 'recursive', 'octopus', 'ours', 'subtree'] as const
const STRATEGY_OPTIONS = ['ours', 'theirs', 'patience', 'ignore-space-change', 'ignore-all-space', 'ignore-space-at-eol',
  'ignore-cr-at-eol', 'renormalize', 'no-renames', 'find-renames']
/** Same rule as the backend: an option name, optionally `=value` (e.g. find-renames=70). */
const STRATEGY_OPTION_RE = /^[A-Za-z][A-Za-z0-9-]*(=\S+)?$/
const PREFS_KEY = 'merge.prefs'

interface Prefs { noFF: boolean; noCommit: boolean; advanced: boolean; addLog: boolean; logCount: number }
const DEFAULT_PREFS: Prefs = { noFF: false, noCommit: false, advanced: false, addLog: false, logCount: 20 }

function loadPrefs(): Prefs {
  try { return { ...DEFAULT_PREFS, ...JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') } } catch { return DEFAULT_PREFS }
}

/**
 * Git Extensions' "Merge branches" dialog: the branch (or tag / commit) to
 * merge into the current branch, fast-forward or always a merge commit, do not
 * commit, and the advanced options (squash, allow unrelated histories, merge
 * strategy, log messages, merge message). Choices are remembered like Git
 * Extensions remembers them.
 */
export function MergeDialog({ branch, label, current, onSubmit, onClose }: {
  /** Preselected branch name or commit; "" lets the user pick. */
  branch: string
  /** Display text for a commit being merged (e.g. its short hash). */
  label?: string
  current?: string
  onSubmit: (o: MergeOptions) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [prefs] = useState(loadPrefs)
  const [target, setTarget] = useState(branch)
  const [query, setQuery] = useState(label ?? branch)
  const [branches, setBranches] = useState<Branch[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const [noFF, setNoFF] = useState(prefs.noFF)
  const [noCommit, setNoCommit] = useState(prefs.noCommit)
  const [advanced, setAdvanced] = useState(prefs.advanced)
  const [squash, setSquash] = useState(false)
  const [unrelated, setUnrelated] = useState(false)
  const [useStrategy, setUseStrategy] = useState(false)
  const [strategy, setStrategy] = useState<MergeOptions['strategy']>('')
  const [useOption, setUseOption] = useState(false)
  const [option, setOption] = useState('')
  const [addLog, setAddLog] = useState(prefs.addLog)
  const [logCount, setLogCount] = useState(prefs.logCount)
  const [addMessage, setAddMessage] = useState(false)
  const [message, setMessage] = useState('')
  const [features, setFeatures] = useState<GitFeatures>({ updateRefs: false, fixupAmend: false, ort: false })

  // 'ort' needs git 2.33; until the features are known it is not offered.
  useEffect(() => {
    let live = true
    api.gitFeatures().then(f => { if (live) setFeatures(f) }).catch(() => {})
    return () => { live = false }
  }, [])
  const strategies = STRATEGIES.filter(s => s !== 'ort' || features.ort)

  useEffect(() => {
    Promise.all([api.listBranches(), api.listTags()]).then(([b, tagList]) => {
      setBranches(b ?? []); setTags(tagList ?? [])
      // Like Git Extensions, default to the current branch's upstream.
      if (!branch) {
        const up = (b ?? []).find(x => x.isCurrent)?.upstream
        if (up) { setTarget(up); setQuery(up) }
      }
    }).catch(() => {})
  }, [branch])

  const local = useMemo(() => branches.filter(b => !b.isRemote && !b.isCurrent), [branches])
  const remote = useMemo(() => branches.filter(b => b.isRemote && !b.name.endsWith('/HEAD')), [branches])
  const q = query.trim().toLowerCase()
  const match = (s: string) => !q || s.toLowerCase().includes(q) || query === (label ?? branch)

  // Hiding the advanced options turns them off (Git Extensions does the same).
  const toggleAdvanced = (on: boolean) => {
    setAdvanced(on)
    if (!on) { setSquash(false); setUnrelated(false); setUseStrategy(false); setStrategy(''); setUseOption(false); setOption(''); setAddMessage(false) }
  }

  const what = target.trim()
  const optionValue = option.trim()
  const optionBad = useOption && !STRATEGY_OPTION_RE.test(optionValue)
  const submit = () => {
    if (!what) return
    localStorage.setItem(PREFS_KEY, JSON.stringify({ noFF, noCommit, advanced, addLog, logCount } satisfies Prefs))
    onSubmit({
      branch: what, noFF, squash: !noFF && squash, noCommit,
      strategy: useStrategy ? strategy : '', strategyOption: useOption ? optionValue : '', allowUnrelated: unrelated,
      log: addLog ? Math.max(1, logCount) : 0,
      message: addMessage ? message : '',
    })
  }

  return (
    <Dialog wide title={t('mergeDialog.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!what || (useStrategy && !strategy) || optionBad} onClick={submit}>{t('mergeDialog.merge')}</Button></>}>
      <div className="merge-grid">
        <Field label={t('mergeDialog.mergeBranch')}>
          <Combobox freeform autoFocus={!branch} value={query} placeholder={t('mergeDialog.target')}
                    onChange={e => { setQuery(e.target.value); setTarget(e.target.value) }}
                    onOptionSelect={(_, d) => { if (d.optionValue) { setTarget(d.optionValue); setQuery(d.optionText ?? d.optionValue) } }}>
            {label && label !== branch && <Option value={branch} text={label}>{t('mergeDialog.commitOption', { label })}</Option>}
            {local.some(b => match(b.name)) && <OptionGroup label={t('mergeDialog.branches')}>
              {local.filter(b => match(b.name)).map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </OptionGroup>}
            {remote.some(b => match(b.name)) && <OptionGroup label={t('mergeDialog.remoteBranches')}>
              {remote.filter(b => match(b.name)).map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </OptionGroup>}
            {tags.some(tag => match(tag.name)) && <OptionGroup label={t('mergeDialog.tags')}>
              {tags.filter(tag => match(tag.name)).map(tag => <Option key={`t:${tag.name}`} value={tag.name}>{tag.name}</Option>)}
            </OptionGroup>}
          </Combobox>
        </Field>
        <div className="merge-into">
          <Trans i18nKey="mergeDialog.into" values={{ branch: current || t('mergeDialog.detached') }} components={[<b key="branch" />]} />
        </div>
      </div>

      <RadioGroup value={noFF ? 'noff' : 'ff'} onChange={(_, d) => { const v = d.value === 'noff'; setNoFF(v); if (v) setSquash(false) }}>
        <Radio value="ff" label={t('mergeDialog.fastForward')} />
        <Radio value="noff" label={t('mergeDialog.noFastForward')} />
      </RadioGroup>
      <Checkbox label={t('mergeDialog.noCommit')} checked={noCommit} onChange={(_, d) => setNoCommit(!!d.checked)} />
      <Checkbox label={t('mergeDialog.showAdvanced')} checked={advanced} onChange={(_, d) => toggleAdvanced(!!d.checked)} />

      {advanced && (
        <div className="merge-advanced">
          <Checkbox label={t('mergeDialog.squash')} disabled={noFF} checked={squash} onChange={(_, d) => setSquash(!!d.checked)} />
          <Checkbox label={t('mergeDialog.unrelated')} checked={unrelated} onChange={(_, d) => setUnrelated(!!d.checked)} />
          <div className="merge-row">
            <Checkbox label={t('mergeDialog.useStrategy')} checked={useStrategy}
                      onChange={(_, d) => { setUseStrategy(!!d.checked); if (!d.checked) setStrategy('') }} />
            {useStrategy && <>
              <Dropdown size="small" placeholder={t('mergeDialog.strategy')} value={strategy} selectedOptions={strategy ? [strategy] : []}
                        onOptionSelect={(_, d) => setStrategy((d.optionValue ?? '') as MergeOptions['strategy'])}>
                {strategies.map(s => <Option key={s} value={s}>{s}</Option>)}
              </Dropdown>
              <Link href="https://git-scm.com/docs/git-merge#_merge_strategies" target="_blank">{t('common.help')}</Link>
            </>}
          </div>
          <div className="merge-row">
            <Checkbox label={t('mergeDialog.strategyOption')} checked={useOption}
                      onChange={(_, d) => { setUseOption(!!d.checked); if (!d.checked) setOption('') }} />
            {useOption && (
              <Field validationState={optionBad && optionValue ? 'error' : 'none'}
                     validationMessage={optionBad && optionValue ? t('mergeDialog.optionHint') : undefined}>
                <Combobox freeform size="small" value={option} placeholder={t('mergeDialog.optionPlaceholder')}
                          onChange={e => setOption(e.target.value)}
                          onOptionSelect={(_, d) => setOption(d.optionValue ?? '')}>
                  {STRATEGY_OPTIONS.map(o => <Option key={o} value={o}>{o}</Option>)}
                </Combobox>
              </Field>
            )}
          </div>
          <div className="merge-row">
            <Checkbox label={t('mergeDialog.addLog')} checked={addLog} onChange={(_, d) => setAddLog(!!d.checked)} />
            <SpinButton size="small" disabled={!addLog} min={1} max={1000} value={logCount} className="merge-log"
                        onChange={(_, d) => { const v = d.value ?? Number(d.displayValue); if (Number.isFinite(v)) setLogCount(v as number) }} />
          </div>
          <Checkbox label={t('mergeDialog.specifyMessage')} checked={addMessage} onChange={(_, d) => setAddMessage(!!d.checked)} />
          <Textarea rows={4} disabled={!addMessage} value={message} onChange={(_, d) => setMessage(d.value)} placeholder={t('mergeDialog.messagePlaceholder')} />
        </div>
      )}
      {noCommit && <Text size={200} className="muted">{t('mergeDialog.noCommitNote')}</Text>}
    </Dialog>
  )
}
