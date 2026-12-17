import { useEffect, useMemo, useState } from 'react'
import { Button, Checkbox, Combobox, Field, Input, Option, Radio, RadioGroup } from '@fluentui/react-components'
import { api, type PullOptions } from '../../api'
import { Dialog } from '../../components/Dialog'
import { DEFAULT_PULL_FORM, pullFormError, pullOptions, pullTitle, type PullForm, type PullMode } from './pullForm'
import { RemoteSelect, useRemotes } from './remoteControls'
import './remote.css'

const PREFS_KEY = 'pull.prefs'
type Prefs = Pick<PullForm, 'mode' | 'autostash' | 'prune'>

function loadForm(): PullForm {
  try {
    const p: Partial<Prefs> = JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}')
    return { ...DEFAULT_PULL_FORM, mode: p.mode ?? '', autostash: !!p.autostash, prune: !!p.prune }
  } catch { return DEFAULT_PULL_FORM }
}

/** Git Extensions' "Pull" dialog: source (remote or URL), remote branch, merge mode, autostash, prune. */
export function PullDialog({ onClose, onGo }: { onClose: () => void; onGo: (o: PullOptions) => void }) {
  const remotes = useRemotes()
  const [form, setForm] = useState<PullForm>(loadForm)
  const [remoteBranches, setRemoteBranches] = useState<string[]>([])
  const set = (p: Partial<PullForm>) => setForm(f => ({ ...f, ...p }))

  useEffect(() => {
    let live = true
    api.listBranches().then(bs => { if (live) setRemoteBranches((bs ?? []).filter(b => b.isRemote).map(b => b.name)) }).catch(() => {})
    return () => { live = false }
  }, [])
  // Names are "<remote>/<branch>": offer the branch part for the chosen remote (any remote for "(upstream)").
  const options = useMemo(() => {
    const names = new Set<string>()
    for (const n of remoteBranches) {
      const i = n.indexOf('/')
      if (i < 0) continue
      const rem = n.slice(0, i)
      if (form.source === 'remote' && form.remote && rem !== form.remote) continue
      if (form.source === 'url') continue
      names.add(n.slice(i + 1))
    }
    return [...names].filter(n => n !== 'HEAD' && n.toLowerCase().includes(form.branch.trim().toLowerCase())).sort()
  }, [remoteBranches, form.source, form.remote, form.branch])

  const error = pullFormError(form)
  const title = pullTitle(form.mode)
  const go = () => {
    const prefs: Prefs = { mode: form.mode, autostash: form.autostash, prune: form.prune }
    localStorage.setItem(PREFS_KEY, JSON.stringify(prefs))
    const o = pullOptions(form)
    onGo(form.mode === 'fetch' ? { ...o, autostash: false } : o)
  }
  return (
    <Dialog title="Pull" wide ignoreBackdropClick onClose={onClose} actions={<>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" disabled={error !== null} onClick={go}>{title}</Button></>}>
      <div className="remote-form">
        <RadioGroup layout="horizontal" value={form.source} onChange={(_, d) => set({ source: d.value as PullForm['source'] })}>
          <Radio value="remote" label="Remote" />
          <Radio value="url" label="URL" />
        </RadioGroup>
        {form.source === 'remote'
          ? <RemoteSelect remotes={remotes} emptyLabel="(upstream)" value={form.remote} onChange={remote => set({ remote })} />
          : <Input autoFocus placeholder="https://… or path" value={form.url} onChange={(_, d) => set({ url: d.value })} />}
        <Field label="Remote branch">
          <Combobox freeform placeholder="(upstream)" value={form.branch} selectedOptions={[form.branch]}
                    onChange={e => set({ branch: e.target.value })}
                    onOptionSelect={(_, d) => set({ branch: d.optionValue ?? '' })}>
            {options.map(n => <Option key={n} value={n}>{n}</Option>)}
          </Combobox>
        </Field>
        <Field label="Merge options">
          <RadioGroup value={form.mode} onChange={(_, d) => set({ mode: d.value as PullMode })}>
            <Radio value="" label="Use git config (pull.rebase)" />
            <Radio value="merge" label="Merge" />
            <Radio value="rebase" label="Rebase" />
            <Radio value="ff-only" label="Fast-forward only" />
            <Radio value="fetch" label="Do not merge, only fetch" />
          </RadioGroup>
        </Field>
        <Checkbox label="Auto stash local changes" disabled={form.mode === 'fetch'} checked={form.autostash && form.mode !== 'fetch'}
                  onChange={(_, d) => set({ autostash: !!d.checked })} />
        <Checkbox label="Prune remote branches" checked={form.prune} onChange={(_, d) => set({ prune: !!d.checked })} />
        {error && <Field validationState="error" validationMessage={error} />}
      </div>
    </Dialog>
  )
}
