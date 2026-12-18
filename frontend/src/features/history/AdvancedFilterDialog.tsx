import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Field, Input, Radio, RadioGroup, SpinButton, Text } from '@fluentui/react-components'
import { Dialog } from '../../components/Dialog'
import { setSettings, useSettings } from '../../state/settings'
import { EMPTY_ADVANCED, type AdvancedFilter } from './logFilter'

export function AdvancedFilterDialog({ value, path, onApply, onClose }: {
  value: AdvancedFilter; path: string; onApply: (adv: AdvancedFilter, path: string) => void; onClose: () => void
}) {
  const { t } = useTranslation()
  const s = useSettings()
  const [a, setA] = useState<AdvancedFilter>(value)
  const [p, setP] = useState(path)
  const set = (patch: Partial<AdvancedFilter>) => setA(prev => ({ ...prev, ...patch }))
  const text = (k: 'since' | 'until' | 'author' | 'committer' | 'message' | 'branchFilter' | 'revision', ph?: string) => (
    <Input value={a[k]} placeholder={ph} onChange={(_, d) => set({ [k]: d.value })} />
  )
  return (
    <Dialog wide title={t('history.advanced.title')} onClose={onClose} actions={<>
      <Button onClick={() => { setA(EMPTY_ADVANCED); setP('') }}>{t('history.advanced.reset')}</Button>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" onClick={() => onApply({
        ...a, author: a.author.trim(), committer: a.committer.trim(), message: a.message.trim(),
        branchFilter: a.branchFilter.trim(), revision: a.revision.trim(), since: a.since.trim(), until: a.until.trim(),
      }, p.trim())}>{t('history.advanced.apply')}</Button>
    </>}>
      <Text size={200} className="muted">{t('history.advanced.allMustMatch')}</Text>
      <div className="history-adv-grid">
        <Field label={t('history.advanced.since')}>{text('since', t('history.advanced.datePlaceholder'))}</Field>
        <Field label={t('history.advanced.until')}>{text('until', t('history.advanced.datePlaceholder'))}</Field>
        <Field label={t('history.advanced.author')}>{text('author')}</Field>
        <Field label={t('history.advanced.committer')}>{text('committer')}</Field>
      </div>
      <Field label={t('history.advanced.message')}>{text('message')}</Field>
      <Checkbox label={t('history.advanced.regex')} checked={a.regex} onChange={(_, d) => set({ regex: !!d.checked })} />
      <Field label={t('history.advanced.diffContains')}>
        <Input value={a.pickaxe} onChange={(_, d) => set({ pickaxe: d.value })} />
      </Field>
      <Checkbox label={t('history.advanced.regexG')} checked={a.pickaxeRegex} onChange={(_, d) => set({ pickaxeRegex: !!d.checked })} />
      <Field label={t('history.advanced.path')}><Input value={p} onChange={(_, d) => setP(d.value)} /></Field>
      <Field label={t('history.advanced.branchFilter')} hint={t('history.advanced.branchFilterHint')}>{text('branchFilter')}</Field>
      <Field label={t('history.advanced.revision')}>{text('revision')}</Field>
      <RadioGroup layout="horizontal" value={a.merges} onChange={(_, d) => set({ merges: d.value as AdvancedFilter['merges'] })}>
        <Radio value="all" label={t('history.advanced.mergesAll')} />
        <Radio value="no" label={t('history.advanced.mergesNo')} />
        <Radio value="only" label={t('history.advanced.mergesOnly')} />
      </RadioGroup>
      <Field label={t('history.advanced.limit')}>
        <SpinButton value={a.maxCount} min={0} max={1_000_000}
                    onChange={(_, d) => {
                      const n = Math.round(d.value ?? Number(d.displayValue))
                      set({ maxCount: Number.isFinite(n) ? Math.min(1_000_000, Math.max(0, n)) : a.maxCount })
                    }} />
      </Field>
      <Checkbox label={t('history.advanced.firstParent')} checked={s.graphFirstParent} onChange={(_, d) => setSettings({ graphFirstParent: !!d.checked })} />
      <Checkbox label={t('history.advanced.simplifyDecoration')} checked={s.graphSimplifyByDecoration} onChange={(_, d) => setSettings({ graphSimplifyByDecoration: !!d.checked })} />
    </Dialog>
  )
}
