import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Dropdown, Field, Input, Option, Text } from '@fluentui/react-components'
import { api } from '../../api'
import type { FlowConfig, FlowFinishOptions, FlowKind } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'
import { defaultFlowConfig, finishOutcome, flowInitError, flowPrefix } from './flowText'
import '../maintenance/maintenance.css'

export interface FlowTarget { kind: FlowKind; name: string }

/** Git-flow › Initialize / Settings: stores the branch names and prefixes (develop is created from master when missing). */
export function FlowInitDialog({ cfg, branches, onClose }: { cfg: FlowConfig; branches: string[]; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [c, setC] = useState<FlowConfig>(cfg.initialized ? cfg : defaultFlowConfig(branches))
  const [busy, setBusy] = useState(false)
  const error = flowInitError(c)
  const set = (patch: Partial<FlowConfig>) => setC(prev => ({ ...prev, ...patch }))
  const save = async () => {
    if (busy || error !== '') return
    setBusy(true)
    try {
      const ok = await run(() => api.flowInit({ ...c, initialized: true }).then(() => true))
      if (ok) { notify(cfg.initialized ? t('gitflow.init.saved') : t('gitflow.init.done')); onClose() }
    } finally { setBusy(false) }
  }
  const field = (label: string, key: keyof Omit<FlowConfig, 'initialized'>, hint?: string) => (
    <Field label={label} hint={hint}><Input value={c[key]} onChange={(_, d) => set({ [key]: d.value })} disabled={busy} /></Field>
  )
  return (
    <Dialog title={cfg.initialized ? t('gitflow.init.settingsTitle') : t('gitflow.init.title')} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => { void save() }} disabled={busy || error !== ''}>{cfg.initialized ? t('common.save') : t('gitflow.init.initialize')}</Button></>}>
      <div className="maint-form" onKeyDown={enterToSubmit(() => { void save() })}>
        {field(t('gitflow.init.master'), 'master')}
        {field(t('gitflow.init.develop'), 'develop', t('gitflow.init.developHint'))}
        {field(t('gitflow.init.feature'), 'feature')}
        {field(t('gitflow.init.release'), 'release')}
        {field(t('gitflow.init.hotfix'), 'hotfix')}
        {field(t('gitflow.init.support'), 'support')}
        {field(t('gitflow.init.versionTag'), 'versionTag', t('gitflow.init.versionTagHint'))}
        {error !== '' && <Text className="maint-error">{error}</Text>}
      </div>
    </Dialog>
  )
}

/** Git-flow › Start feature / release / hotfix. */
export function FlowStartDialog({ kind, cfg, onClose }: { kind: FlowKind; cfg: FlowConfig; onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [name, setName] = useState('')
  const [base, setBase] = useState('')
  const [busy, setBusy] = useState(false)
  const defaultBase = kind === 'hotfix' ? cfg.master : cfg.develop
  const prefix = flowPrefix(cfg, kind)
  const start = async () => {
    const n = name.trim()
    if (busy || n === '') return
    setBusy(true)
    try {
      const branch = await run(() => api.flowStart(kind, n, base.trim()))
      if (branch) { notify(t('gitflow.start.created', { branch })); onClose() }
    } finally { setBusy(false) }
  }
  return (
    <Dialog title={t('gitflow.start.title', { kind })} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => { void start() }} disabled={busy || name.trim() === ''}>{t('gitflow.start.start')}</Button></>}>
      <div className="maint-form" onKeyDown={enterToSubmit(() => { void start() })}>
        <Field label={t('gitflow.start.name')} hint={t('gitflow.start.nameHint', { branch: `${prefix}${name.trim() || t('gitflow.start.namePlaceholder')}` })}>
          <Input value={name} onChange={(_, d) => setName(d.value)} disabled={busy} autoFocus />
        </Field>
        <Field label={t('gitflow.start.from')} hint={t('gitflow.start.defaultBase', { base: defaultBase })}>
          <Input value={base} onChange={(_, d) => setBase(d.value)} placeholder={defaultBase} disabled={busy} />
        </Field>
      </div>
    </Dialog>
  )
}

/** Git-flow › Finish: lists the steps, then runs them. A merge that stops goes through the usual conflict / banner flow. */
export function FlowFinishDialog({ cfg, choices, initial, pick, onClose }: {
  cfg: FlowConfig; choices: FlowTarget[]; initial: FlowTarget; pick: boolean; onClose: () => void
}) {
  const { t } = useTranslation()
  const runOp = useOp()
  const [target, setTarget] = useState<FlowTarget>(initial)
  const [keepBranch, setKeepBranch] = useState(false)
  const [noTag, setNoTag] = useState(false)
  const [tagMessage, setTagMessage] = useState('')
  const [busy, setBusy] = useState(false)
  const tags = target.kind !== 'feature'
  const opts: FlowFinishOptions = { tagMessage: tags ? tagMessage : '', noTag: tags && noTag, keepBranch }
  const branch = flowPrefix(cfg, target.kind) + target.name
  const finish = async () => {
    if (busy) return
    setBusy(true)
    try {
      const res = await runOp(() => api.flowFinish(target.kind, target.name, opts), `Finish ${branch}` /* English: opOutcome builds an English sentence */, r => finishOutcome(r, branch))
      if (res === undefined) return // failed before any outcome: the error was already reported, the dialog stays for a retry
      onClose()
    } finally { setBusy(false) }
  }
  const label = (x: FlowTarget) => flowPrefix(cfg, x.kind) + x.name
  // The steps of finishSteps (flowText), rendered translated.
  const steps = [
    ...(target.kind === 'feature'
      ? [t('gitflow.finish.stepMerge', { from: branch, into: cfg.develop })]
      : [t('gitflow.finish.stepMerge', { from: branch, into: cfg.master }),
        ...(opts.noTag ? [] : [t('gitflow.finish.stepTag', { name: `${cfg.versionTag}${target.name}` })]),
        t('gitflow.finish.stepMerge', { from: cfg.master, into: cfg.develop })]),
    ...(opts.keepBranch ? [] : [t('gitflow.finish.stepDelete', { branch })]),
  ]
  return (
    <Dialog title={t('gitflow.finish.title', { kind: target.kind, name: target.name })} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => { void finish() }} disabled={busy}>{t('gitflow.finish.finish')}</Button></>}>
      <div className="maint-form">
        {pick && (
          <Field label={t('gitflow.finish.branch')}>
            <Dropdown value={label(target)} selectedOptions={[label(target)]} disabled={busy}
              onOptionSelect={(_, d) => { const c = choices.find(x => label(x) === d.optionValue); if (c) setTarget(c) }}>
              {choices.map(c => <Option key={label(c)} value={label(c)}>{label(c)}</Option>)}
            </Dropdown>
          </Field>
        )}
        <Checkbox checked={keepBranch} onChange={(_, d) => setKeepBranch(!!d.checked)} disabled={busy} label={t('gitflow.finish.keepBranch')} />
        {tags && <Checkbox checked={noTag} onChange={(_, d) => setNoTag(!!d.checked)} disabled={busy} label={t('gitflow.finish.noTag')} />}
        {tags && !noTag && (
          <Field label={t('gitflow.finish.tagMessage')} hint={t('gitflow.finish.tagMessageHint')}>
            <Input value={tagMessage} onChange={(_, d) => setTagMessage(d.value)} disabled={busy} />
          </Field>
        )}
        <Text weight="semibold">{t('gitflow.finish.steps')}</Text>
        <ol className="maint-steps">{steps.map(s => <li key={s}>{s}</li>)}</ol>
        <Text className="maint-current">{t('gitflow.finish.stepsNote')}</Text>
      </div>
    </Dialog>
  )
}
