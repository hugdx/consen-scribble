import { useEffect, useMemo, useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { Button, Checkbox, Combobox, Field, Input, Link, Option, OptionGroup, Spinner, Text, Tooltip } from '@fluentui/react-components'
import { api, type Branch, type GitFeatures, type RebaseOptions, type Tag, type TodoItem } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useOp } from '../branches/useOp'
import { InteractiveRebaseDialog } from './InteractiveRebaseDialog'
import { DEFAULT_REBASE_FORM, rebaseFormError, rebaseOptions, type RebaseForm } from './rebaseForm'

const PREFS_KEY = 'rebase.prefs'

interface Prefs { interactive: boolean; autosquash: boolean; autostash: boolean; advanced: boolean }
const DEFAULT_PREFS: Prefs = { interactive: false, autosquash: false, autostash: false, advanced: false }

function loadPrefs(): Prefs {
  try {
    const p = JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') ?? {}
    return { interactive: p.interactive === true, autosquash: p.autosquash === true, autostash: p.autostash === true, advanced: p.advanced === true }
  } catch { return DEFAULT_PREFS }
}

const NO_FEATURES: GitFeatures = { updateRefs: false, fixupAmend: false, ort: false }
const shortRev = (s: string) => (/^([0-9a-f]{40}|[0-9a-f]{64})$/.test(s) ? s.slice(0, 10) : s)

/**
 * Git Extensions' "Rebase" dialog: the branch / commit to rebase the current branch on, interactive,
 * autosquash, autostash, and the advanced options (specific range with --onto, date handling, update refs).
 * An interactive rebase fetches its todo list first and then replaces this dialog with the list editor.
 */
export function RebaseDialog({ initialTarget, onClose }: { initialTarget: string; onClose: () => void }) {
  const { t } = useTranslation()
  const { status, run } = useRepo()
  const op = useOp()
  const [prefs] = useState(loadPrefs)
  const [form, setForm] = useState<RebaseForm>(() => ({
    ...DEFAULT_REBASE_FORM, target: initialTarget,
    interactive: prefs.interactive, autosquash: prefs.autosquash, autostash: prefs.autostash,
  }))
  const [advanced, setAdvanced] = useState(prefs.advanced)
  const [query, setQuery] = useState(initialTarget)
  const [branches, setBranches] = useState<Branch[]>([])
  const [tags, setTags] = useState<Tag[]>([])
  const [features, setFeatures] = useState<GitFeatures>(NO_FEATURES)
  const [busy, setBusy] = useState(false)
  const [editor, setEditor] = useState<{ opts: RebaseOptions; todo: TodoItem[]; title: string } | null>(null)

  useEffect(() => {
    let live = true
    api.gitFeatures().then(f => { if (live) setFeatures(f) }).catch(() => {})
    Promise.all([api.listBranches(), api.listTags()]).then(([b, tg]) => {
      if (live) { setBranches(b ?? []); setTags(tg ?? []) }
    }).catch(() => {})
    return () => { live = false }
  }, [])

  const set = (p: Partial<RebaseForm>) => setForm(f => ({ ...f, ...p }))
  const current = status && !status.detached ? status.branch : ''

  const local = useMemo(() => branches.filter(b => !b.isRemote && !b.isCurrent), [branches])
  const remote = useMemo(() => branches.filter(b => b.isRemote && !b.name.endsWith('/HEAD')), [branches])
  const q = query.trim().toLowerCase()
  // Show every option while the text is the preselected value, otherwise filter by what was typed.
  const match = (s: string) => !q || s.toLowerCase().includes(q) || query === initialTarget

  // A specific range only applies while the advanced section (where it is set) is shown.
  const eff: RebaseForm = { ...form, range: advanced && form.range }
  const error = rebaseFormError(eff, features)

  const submit = async () => {
    if (error || busy) return
    try {
      localStorage.setItem(PREFS_KEY, JSON.stringify({
        interactive: form.interactive, autosquash: form.autosquash, autostash: form.autostash, advanced,
      } satisfies Prefs))
    } catch { /* preferences are optional */ }
    const opts = rebaseOptions(eff)
    if (!form.interactive) {
      onClose()
      void op(() => api.rebase(opts), 'Rebase' /* English: opOutcome builds an English sentence */)
      return
    }
    setBusy(true)
    const todo = await run(() => api.getRebaseTodo(opts), false) // errors are notified; the form stays
    setBusy(false)
    if (todo) setEditor({ opts, todo, title: t('rebase.interactiveTitle', { target: shortRev(opts.onto || opts.upstream) }) })
  }

  if (editor) return <InteractiveRebaseDialog opts={editor.opts} todo={editor.todo} title={editor.title} fixupAmend={features.fixupAmend} onClose={onClose} />

  return (
    <Dialog wide title={t('rebase.title')} ignoreBackdropClick={busy} onClose={() => { if (!busy) onClose() }} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!!error || busy} icon={busy ? <Spinner size="tiny" /> : undefined} onClick={() => void submit()}>{t('rebase.start')}</Button></>}>
      <div className="merge-grid">
        <Field label={<Trans i18nKey="rebase.rebaseOn" values={{ branch: current || t('rebase.headDetached') }} components={[<b key="branch" />]} />}>
          <Combobox freeform autoFocus={!initialTarget} disabled={eff.range} value={query} placeholder={t('rebase.targetPlaceholder')}
                    onChange={e => { setQuery(e.target.value); set({ target: e.target.value }) }}
                    onOptionSelect={(_, d) => { if (d.optionValue) { set({ target: d.optionValue }); setQuery(d.optionText ?? d.optionValue) } }}>
            {local.some(b => match(b.name)) && <OptionGroup label={t('rebase.groupBranches')}>
              {local.filter(b => match(b.name)).map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </OptionGroup>}
            {remote.some(b => match(b.name)) && <OptionGroup label={t('rebase.groupRemote')}>
              {remote.filter(b => match(b.name)).map(b => <Option key={b.name} value={b.name}>{b.name}</Option>)}
            </OptionGroup>}
            {tags.some(x => match(x.name)) && <OptionGroup label={t('rebase.groupTags')}>
              {tags.filter(x => match(x.name)).map(x => <Option key={`t:${x.name}`} value={x.name}>{x.name}</Option>)}
            </OptionGroup>}
          </Combobox>
        </Field>
      </div>

      <Checkbox label={t('rebase.interactive')} checked={form.interactive} onChange={(_, d) => set({ interactive: !!d.checked })} />
      <Checkbox label={t('rebase.autosquash')} checked={form.autosquash} onChange={(_, d) => set({ autosquash: !!d.checked })} />
      <Checkbox label={t('rebase.autostash')} checked={form.autostash} onChange={(_, d) => set({ autostash: !!d.checked })} />
      <div><Link as="button" onClick={() => setAdvanced(a => !a)}>{advanced ? t('rebase.hideAdvanced') : t('rebase.showAdvanced')}</Link></div>

      {advanced && (
        <div className="merge-advanced">
          <Checkbox label={t('rebase.range')} checked={form.range} onChange={(_, d) => set({ range: !!d.checked })} />
          <Field label={t('rebase.from')}>
            <Input disabled={!form.range} placeholder={t('rebase.refPlaceholder')} value={form.from} onChange={(_, d) => set({ from: d.value })} />
          </Field>
          <Field label={t('rebase.onto')}>
            <Input disabled={!form.range} placeholder={t('rebase.refPlaceholder')} value={form.onto} onChange={(_, d) => set({ onto: d.value })} />
          </Field>
          <Checkbox label={t('rebase.ignoreDate')} checked={form.ignoreDate} onChange={(_, d) => set({ ignoreDate: !!d.checked })} />
          <Checkbox label={t('rebase.committerDate')} checked={form.committerDateIsAuthorDate} onChange={(_, d) => set({ committerDateIsAuthorDate: !!d.checked })} />
          <Tooltip content={t('rebase.updateRefsTip')} relationship="description" visible={features.updateRefs ? false : undefined}>
            <Checkbox label={t('rebase.updateRefs')} disabled={!features.updateRefs}
                      checked={form.updateRefs} onChange={(_, d) => set({ updateRefs: !!d.checked })} />
          </Tooltip>
        </div>
      )}
      {error && <Text size={200} className="muted">{error}</Text>}
    </Dialog>
  )
}
