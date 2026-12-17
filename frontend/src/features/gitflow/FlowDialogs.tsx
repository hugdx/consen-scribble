import { useState } from 'react'
import { Button, Checkbox, Dropdown, Field, Input, Option, Text } from '@fluentui/react-components'
import { api } from '../../api'
import type { FlowConfig, FlowFinishOptions, FlowKind } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'
import { opOutcome, type OpOutcome } from '../branches/opOutcome'
import { defaultFlowConfig, finishSteps, flowInitError, flowPrefix } from './flowText'
import '../maintenance/maintenance.css'

export interface FlowTarget { kind: FlowKind; name: string }

/** Git-flow › Initialize / Settings: stores the branch names and prefixes (develop is created from master when missing). */
export function FlowInitDialog({ cfg, branches, onClose }: { cfg: FlowConfig; branches: string[]; onClose: () => void }) {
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
      if (ok) { notify(cfg.initialized ? 'git-flow settings saved' : 'git-flow initialized'); onClose() }
    } finally { setBusy(false) }
  }
  const field = (label: string, key: keyof Omit<FlowConfig, 'initialized'>, hint?: string) => (
    <Field label={label} hint={hint}><Input value={c[key]} onChange={(_, d) => set({ [key]: d.value })} disabled={busy} /></Field>
  )
  return (
    <Dialog title={cfg.initialized ? 'Git-flow settings' : 'Initialize git-flow'} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>Cancel</Button>
      <Button appearance="primary" onClick={() => { void save() }} disabled={busy || error !== ''}>{cfg.initialized ? 'Save' : 'Initialize'}</Button></>}>
      <div className="maint-form" onKeyDown={enterToSubmit(() => { void save() })}>
        {field('Production branch', 'master')}
        {field('Development branch', 'develop', 'Created from the production branch when it does not exist.')}
        {field('Feature prefix', 'feature')}
        {field('Release prefix', 'release')}
        {field('Hotfix prefix', 'hotfix')}
        {field('Support prefix', 'support')}
        {field('Version tag prefix', 'versionTag', 'Put before the release or hotfix name in its tag, e.g. v.')}
        {error !== '' && <Text className="maint-error">{error}</Text>}
      </div>
    </Dialog>
  )
}

/** Git-flow › Start feature / release / hotfix. */
export function FlowStartDialog({ kind, cfg, onClose }: { kind: FlowKind; cfg: FlowConfig; onClose: () => void }) {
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
      if (branch) { notify(`Created ${branch}`); onClose() }
    } finally { setBusy(false) }
  }
  return (
    <Dialog title={`Start ${kind}`} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>Cancel</Button>
      <Button appearance="primary" onClick={() => { void start() }} disabled={busy || name.trim() === ''}>Start</Button></>}>
      <div className="maint-form" onKeyDown={enterToSubmit(() => { void start() })}>
        <Field label="Name" hint={`The branch will be ${prefix}${name.trim() || '<name>'}`}>
          <Input value={name} onChange={(_, d) => setName(d.value)} disabled={busy} autoFocus />
        </Field>
        <Field label="Start from (optional)" hint={`Default: ${defaultBase}`}>
          <Input value={base} onChange={(_, d) => setBase(d.value)} placeholder={defaultBase} disabled={busy} />
        </Field>
      </div>
    </Dialog>
  )
}

/** The outcome of a Finish: the step output is part of the text, so the user sees what was done. */
export function finishOutcome(res: Parameters<typeof opOutcome>[0], branch: string): OpOutcome {
  const o = opOutcome(res, `Finish ${branch}`)
  if (o.kind === 'ok' && res.output) return { kind: 'ok', text: `${o.text}\n${res.output}` }
  return o
}

/** Git-flow › Finish: lists the steps, then runs them. A merge that stops goes through the usual conflict / banner flow. */
export function FlowFinishDialog({ cfg, choices, initial, pick, onClose }: {
  cfg: FlowConfig; choices: FlowTarget[]; initial: FlowTarget; pick: boolean; onClose: () => void
}) {
  const { notify } = useRepo()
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
      const seen: { o: OpOutcome | null } = { o: null }
      const res = await runOp(() => api.flowFinish(target.kind, target.name, opts), `Finish ${branch}`, r => (seen.o = finishOutcome(r, branch)))
      if (res === undefined) return // failed before any outcome: the error was already reported, the dialog stays for a retry
      if (seen.o && seen.o.kind !== 'ok') notify('After committing the merge, run Finish again.')
      onClose()
    } finally { setBusy(false) }
  }
  const label = (t: FlowTarget) => flowPrefix(cfg, t.kind) + t.name
  return (
    <Dialog title={`Finish ${target.kind} ${target.name}`} ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>Cancel</Button>
      <Button appearance="primary" onClick={() => { void finish() }} disabled={busy}>Finish</Button></>}>
      <div className="maint-form">
        {pick && (
          <Field label="Branch">
            <Dropdown value={label(target)} selectedOptions={[label(target)]} disabled={busy}
              onOptionSelect={(_, d) => { const t = choices.find(x => label(x) === d.optionValue); if (t) setTarget(t) }}>
              {choices.map(t => <Option key={label(t)} value={label(t)}>{label(t)}</Option>)}
            </Dropdown>
          </Field>
        )}
        <Checkbox checked={keepBranch} onChange={(_, d) => setKeepBranch(!!d.checked)} disabled={busy} label="Keep branch" />
        {tags && <Checkbox checked={noTag} onChange={(_, d) => setNoTag(!!d.checked)} disabled={busy} label="No tag" />}
        {tags && !noTag && (
          <Field label="Tag message" hint="Default: the tag name">
            <Input value={tagMessage} onChange={(_, d) => setTagMessage(d.value)} disabled={busy} />
          </Field>
        )}
        <Text weight="semibold">Steps</Text>
        <ol className="maint-steps">{finishSteps(target.kind, target.name, cfg, opts).map(s => <li key={s}>{s}</li>)}</ol>
        <Text className="maint-current">Steps that are already done are skipped. If a merge stops with conflicts, resolve them, commit, and run Finish again.</Text>
      </div>
    </Dialog>
  )
}
