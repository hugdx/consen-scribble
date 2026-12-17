import { useState } from 'react'
import { Button, Checkbox, Field, Input, MessageBar, MessageBarBody, Radio, RadioGroup, Spinner } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { isTextEntry } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { ProgressDialog } from '../remote/ProgressDialog'
import { formatFormError, formatOptions, type FormatForm } from './patchForm'
import './patch.css'

const MISSING_FOLDER = /no such file or directory|cannot find the (file|path)|does not exist/i

/** Git Extensions' "Format patch": git format-patch into a folder (one file per commit) or into one file. */
export function FormatPatchDialog({ from, to, single, label, onClose }: {
  from: string; to: string; single: boolean; label: string; onClose: () => void
}) {
  const { notify } = useRepo()
  const askOverwrite = useConfirm('overwritePatchFiles')
  const [f, setF] = useState<FormatForm>({ from, to, single, output: 'folder', folder: '', file: '', coverLetter: false, signOff: false })
  const [busy, setBusy] = useState(false)
  const [existing, setExisting] = useState(0)
  const [running, setRunning] = useState(false)
  const error = formatFormError(f)
  const set = (p: Partial<FormatForm>) => setF(cur => ({ ...cur, ...p }))

  const browse = async () => {
    try {
      if (f.output === 'folder') {
        const dir = await api.pickDirectory('Output folder')
        if (dir) set({ folder: dir })
      } else {
        const file = await api.pickSaveFile('Save patches as', 'patches.patch', 'Patch files', '*.patch')
        if (file) set({ file })
      }
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const create = async () => {
    if (error || busy) return
    if (f.output === 'file') { setRunning(true); return }
    setBusy(true)
    try {
      // A folder that does not exist yet is empty (the backend creates it).
      const present = await api.listPatchFiles(f.folder.trim()).catch((e: unknown) => {
        if (MISSING_FOLDER.test(errorMessage(e))) return [] as string[]
        throw e
      })
      if (present.length > 0) askOverwrite(() => setExisting(present.length), () => setRunning(true))
      else setRunning(true)
    } catch (e) { notify(errorMessage(e), 'error')
    } finally { setBusy(false) }
  }

  const start = (id: string) => api.formatPatch(id, formatOptions(f)).catch((e: unknown) => {
    const m = errorMessage(e)
    throw new Error(m === 'operation cancelled' ? `${m}\nFiles already written are kept.` : m)
  })
  const done = (paths: string[]) => {
    const n = paths.length
    if (n === 0) { notify('No patch was written (merge commits are skipped by git format-patch)'); return }
    notify(`Wrote ${n} patch file(s)` + (f.output === 'folder' ? ` to ${f.folder.trim()}` : `: ${f.file.trim()}`))
  }

  if (running) return <ProgressDialog title="Format patch" start={start} onSuccess={done} onClose={onClose} />
  if (existing > 0) {
    return <ConfirmDialog confirmKey="overwritePatchFiles" danger okLabel="Overwrite" title="Format patch"
      text={`The folder already contains ${existing} patch file(s). Files with the same names are overwritten.`}
      onOk={() => setRunning(true)} onClose={() => setExisting(0)} />
  }

  return (
    <Dialog wide ignoreBackdropClick title="Format patch" onClose={busy ? () => {} : onClose}
      actions={<>
        {busy && <Spinner size="tiny" />}
        <Button disabled={busy} onClick={onClose}>Cancel</Button>
        <Button appearance="primary" disabled={!!error || busy} onClick={create}>Create</Button>
      </>}>
      <div onKeyDown={e => { if (e.key === 'Enter' && isTextEntry(e.target as HTMLElement) && !error && !busy) { e.preventDefault(); void create() } }}>
        <Field label="Commits"><Input readOnly value={label} /></Field>
        <Field label="Output">
          <RadioGroup value={f.output} onChange={(_, d) => set({ output: d.value as FormatForm['output'] })}>
            <Radio value="folder" label="One file per commit in a folder" disabled={busy} />
            <Radio value="file" label="All patches in one file" disabled={busy} />
          </RadioGroup>
        </Field>
        <div className="patch-add">
          <Input style={{ flex: 1 }} disabled={busy} aria-label={f.output === 'folder' ? 'Output folder' : 'Output file'}
                 placeholder={f.output === 'folder' ? 'Output folder' : 'Output file'}
                 value={f.output === 'folder' ? f.folder : f.file}
                 // The one-file path comes only from Browse…: the native save dialog confirms an overwrite.
                 readOnly={f.output === 'file'}
                 onChange={(_, d) => { if (f.output === 'folder') set({ folder: d.value }) }} />
          <Button disabled={busy} onClick={browse}>Browse…</Button>
        </div>
        <Checkbox label="Cover letter" checked={f.coverLetter} disabled={busy} onChange={(_, d) => set({ coverLetter: !!d.checked })} />
        <Checkbox label="Add Signed-off-by (sign-off)" checked={f.signOff} disabled={busy} onChange={(_, d) => set({ signOff: !!d.checked })} />
        {error && <MessageBar intent="warning"><MessageBarBody>{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
