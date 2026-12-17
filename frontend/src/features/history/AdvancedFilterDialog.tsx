import { useState } from 'react'
import { Button, Checkbox, Field, Input, Radio, RadioGroup, SpinButton, Text } from '@fluentui/react-components'
import { Dialog } from '../../components/Dialog'
import { setSettings, useSettings } from '../../state/settings'
import { EMPTY_ADVANCED, type AdvancedFilter } from './logFilter'

export function AdvancedFilterDialog({ value, path, onApply, onClose }: {
  value: AdvancedFilter; path: string; onApply: (adv: AdvancedFilter, path: string) => void; onClose: () => void
}) {
  const s = useSettings()
  const [a, setA] = useState<AdvancedFilter>(value)
  const [p, setP] = useState(path)
  const set = (patch: Partial<AdvancedFilter>) => setA(prev => ({ ...prev, ...patch }))
  const text = (k: 'since' | 'until' | 'author' | 'committer' | 'message' | 'branchFilter' | 'revision', ph?: string) => (
    <Input value={a[k]} placeholder={ph} onChange={(_, d) => set({ [k]: d.value })} />
  )
  return (
    <Dialog wide title="Advanced filter" onClose={onClose} actions={<>
      <Button onClick={() => { setA(EMPTY_ADVANCED); setP('') }}>Reset</Button>
      <Button onClick={onClose}>Cancel</Button>
      <Button appearance="primary" onClick={() => onApply({
        ...a, author: a.author.trim(), committer: a.committer.trim(), message: a.message.trim(),
        branchFilter: a.branchFilter.trim(), revision: a.revision.trim(), since: a.since.trim(), until: a.until.trim(),
      }, p.trim())}>Apply</Button>
    </>}>
      <Text size={200} className="muted">All conditions must match.</Text>
      <div className="history-adv-grid">
        <Field label="Since">{text('since', '2026-01-31 or 2.weeks.ago')}</Field>
        <Field label="Until">{text('until', '2026-01-31 or 2.weeks.ago')}</Field>
        <Field label="Author">{text('author')}</Field>
        <Field label="Committer">{text('committer')}</Field>
      </div>
      <Field label="Message">{text('message')}</Field>
      <Checkbox label="Regular expressions (author, committer, message)" checked={a.regex} onChange={(_, d) => set({ regex: !!d.checked })} />
      <Field label="Diff contains">
        <Input value={a.pickaxe} onChange={(_, d) => set({ pickaxe: d.value })} />
      </Field>
      <Checkbox label="Regular expression (-G)" checked={a.pickaxeRegex} onChange={(_, d) => set({ pickaxeRegex: !!d.checked })} />
      <Field label="Path"><Input value={p} onChange={(_, d) => setP(d.value)} /></Field>
      <Field label="Branch filter (e.g. feature/*)" hint="Used when All branches is on">{text('branchFilter')}</Field>
      <Field label="Revision range (e.g. main..feature)">{text('revision')}</Field>
      <RadioGroup layout="horizontal" value={a.merges} onChange={(_, d) => set({ merges: d.value as AdvancedFilter['merges'] })}>
        <Radio value="all" label="All commits" />
        <Radio value="no" label="No merge commits" />
        <Radio value="only" label="Merge commits only" />
      </RadioGroup>
      <Field label="Limit number of commits (0 = no limit)">
        <SpinButton value={a.maxCount} min={0} max={1_000_000}
                    onChange={(_, d) => {
                      const n = Math.round(d.value ?? Number(d.displayValue))
                      set({ maxCount: Number.isFinite(n) ? Math.min(1_000_000, Math.max(0, n)) : a.maxCount })
                    }} />
      </Field>
      <Checkbox label="First parent only" checked={s.graphFirstParent} onChange={(_, d) => setSettings({ graphFirstParent: !!d.checked })} />
      <Checkbox label="Simplify by decoration" checked={s.graphSimplifyByDecoration} onChange={(_, d) => setSettings({ graphSimplifyByDecoration: !!d.checked })} />
    </Dialog>
  )
}
