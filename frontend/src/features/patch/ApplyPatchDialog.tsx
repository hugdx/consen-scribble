import { useState } from 'react'
import { Button, Checkbox, Field, MessageBar, MessageBarBody, Radio, RadioGroup, Spinner, Text, Tooltip } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { opOutcome } from '../branches/opOutcome'
import { reportOutcome } from '../branches/useOp'
import { ViewPatchDialog } from './ViewPatchDialog'
import {
  DEFAULT_APPLY_FORM, applyErrorHint, applyFormError, applyOptions, dropCoverLetters, fileName, mergeFiles, type ApplyForm,
} from './patchForm'
import './patch.css'

export const PATCH_PATTERN = '*.patch;*.diff;*.eml;*.mbox'

/** Git Extensions' "Apply patch": git am (commits) or git apply (working directory) for a list of patch files. */
export function ApplyPatchDialog({ onClose }: { onClose: () => void }) {
  const { status, refresh, notify } = useRepo()
  const [f, setF] = useState<ApplyForm>(DEFAULT_APPLY_FORM)
  const [busy, setBusy] = useState(false)
  const [view, setView] = useState<string | null>(null)
  const error = applyFormError(f, status?.state ?? 'normal')
  const set = (p: Partial<ApplyForm>) => setF(cur => ({ ...cur, ...p }))

  const addFiles = async () => {
    try {
      const picked = await api.pickFiles('Select patch files', 'Patch files', PATCH_PATTERN)
      if (picked.length > 0) setF(cur => ({ ...cur, files: mergeFiles(cur.files, picked) }))
    } catch (e) { notify(errorMessage(e), 'error') }
  }
  const addFolder = async () => {
    try {
      const dir = await api.pickDirectory('Select a folder with patch files')
      if (!dir) return
      const listed = await api.listPatchFiles(dir)
      if (listed.length === 0) { notify(`No patch files in ${dir}`); return }
      const { files, dropped } = dropCoverLetters(listed)
      if (dropped > 0) notify('Skipped the cover letter')
      setF(cur => ({ ...cur, files: mergeFiles(cur.files, files) }))
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const apply = async () => {
    if (error || busy) return
    setBusy(true)
    try {
      const res = await api.applyPatches(f.files, applyOptions(f))
      refresh()
      reportOutcome(notify, opOutcome(res, 'Apply patches'))
      onClose()
    } catch (e) {
      refresh()
      notify(applyErrorHint(errorMessage(e), f), 'error')
    } finally { setBusy(false) }
  }

  return (
    <Dialog wide ignoreBackdropClick title="Apply patches" onClose={busy ? () => {} : onClose}
      actions={<>
        {busy && <Spinner size="tiny" />}
        <Button disabled={busy} onClick={onClose}>Cancel</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={apply}>Apply</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && e.target instanceof HTMLInputElement && !error && !busy) { e.preventDefault(); void apply() } }}>
        <div className="patch-files">
          {f.files.length === 0 && <div className="patch-empty">No patch files added</div>}
          {f.files.map(p => (
            <div key={p} className="patch-file">
              <Tooltip content={p} relationship="description">
                <span className="patch-file-name">{fileName(p)}</span>
              </Tooltip>
              <Button size="small" appearance="subtle" disabled={busy} onClick={() => setView(p)}>View</Button>
              <Button size="small" appearance="subtle" disabled={busy} onClick={() => setF(cur => ({ ...cur, files: cur.files.filter(x => x !== p) }))}>Remove</Button>
            </div>
          ))}
        </div>
        <div className="patch-add">
          <Button disabled={busy} onClick={addFiles}>Add files…</Button>
          <Button disabled={busy} onClick={addFolder}>Add folder…</Button>
          <Text className="muted">Patches are applied in the order listed.</Text>
        </div>
        <Field label="Method">
          <RadioGroup value={f.am ? 'am' : 'apply'} onChange={(_, d) => set({ am: d.value === 'am' })}>
            <Radio value="am" label="Commit each patch (git am)" disabled={busy} />
            <Radio value="apply" label="Apply to working directory only (git apply)" disabled={busy} />
          </RadioGroup>
        </Field>
        <Checkbox label="Add Signed-off-by (sign-off)" checked={f.am && f.signOff} disabled={!f.am || busy}
                  onChange={(_, d) => set({ signOff: !!d.checked })} />
        <Checkbox label="3-way merge when a patch does not apply" checked={f.threeWay} disabled={busy}
                  onChange={(_, d) => set({ threeWay: !!d.checked })} />
        <Checkbox label="Ignore whitespace" checked={f.ignoreWhitespace} disabled={busy}
                  onChange={(_, d) => set({ ignoreWhitespace: !!d.checked })} />
        {error && (
          <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>
        )}
      </div>
      {view && <ViewPatchDialog source={{ kind: 'file', path: view }} onClose={() => setView(null)} />}
    </Dialog>
  )
}
