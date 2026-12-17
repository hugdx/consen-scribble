import { useState } from 'react'
import { Button, Checkbox, Field, Input, SpinButton, Tooltip } from '@fluentui/react-components'
import { ArrowDownloadRegular, FolderOpenRegular, KeyRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ProgressDialog } from './ProgressDialog'
import './remote.css'

/** Derive a folder name from a clone URL (https, ssh://, scp-like git@host:org/repo.git, local paths). */
export function repoNameFromUrl(url: string): string {
  let s = url.trim().replace(/[\\/]+$/, '')
  s = s.replace(/\.git$/i, '')
  const i = Math.max(s.lastIndexOf('/'), s.lastIndexOf('\\'), s.lastIndexOf(':'))
  return s.slice(i + 1)
}

/** Join using the separator already used by the parent path. */
export function joinPath(parent: string, name: string): string {
  if (!parent) return name
  const sep = parent.includes('\\') && !parent.includes('/') ? '\\' : '/'
  return parent.replace(/[\\/]+$/, '') + sep + name
}

/** Parent directory of a path ("/a/b/repo" -> "/a/b"). */
function dirname(p: string): string {
  const t = p.replace(/[\\/]+$/, '')
  const i = Math.max(t.lastIndexOf('/'), t.lastIndexOf('\\'))
  return i > 0 ? t.slice(0, i) : t
}

/** compact: icon-only toolbar button; defaults the parent dir to the open repo's parent. */
export function CloneButton({ compact }: { compact?: boolean } = {}) {
  const { root, openRepo, notify } = useRepo()
  const [open, setOpen] = useState(false)
  const [url, setUrl] = useState('')
  const [parent, setParent] = useState('')
  const [name, setName] = useState('')
  const [nameEdited, setNameEdited] = useState(false)
  const [branch, setBranch] = useState('')
  const [depth, setDepth] = useState('')
  const [recursive, setRecursive] = useState(false)
  const [bare, setBare] = useState(false)
  const [sshKey, setSshKey] = useState('')
  const [job, setJob] = useState<{ dir: string } | null>(null)

  const folder = nameEdited ? name : repoNameFromUrl(url)
  const dir = folder && parent ? joinPath(parent, folder) : ''
  const depthN = parseInt(depth, 10)

  const openDialog = () => {
    if (!parent && root) setParent(dirname(root))
    setOpen(true)
  }

  const browse = async () => {
    try {
      const d = await api.pickDirectory('Choose parent directory')
      if (d) setParent(d)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const browseKey = async () => {
    try {
      const home = await api.homeDir().catch(() => '')
      const f = await api.pickFile('Choose SSH private key', home ? joinPath(home, '.ssh') : '')
      if (f) setSshKey(f)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const start = (opId: string) => api.clone(opId, {
    url: url.trim(), directory: dir, branch: branch.trim(),
    depth: depthN > 0 ? depthN : 0, recursive: recursive && !bare, bare, sshKey: sshKey.trim(),
  })

  return (
    <>
      {compact
        ? <Tooltip content="Clone repository…" relationship="label">
            <Button appearance="subtle" icon={<ArrowDownloadRegular />} onClick={openDialog} />
          </Tooltip>
        : <Button appearance="subtle" icon={<ArrowDownloadRegular />} onClick={openDialog}>Clone repository…</Button>}
      {open && !job && (
        <Dialog title="Clone repository" onClose={() => setOpen(false)} actions={<>
          <Button onClick={() => setOpen(false)}>Cancel</Button>
          <Button appearance="primary" disabled={!url.trim() || !dir} onClick={() => setJob({ dir })}>Clone</Button></>}>
          <div className="remote-form">
            <Field label="Repository URL">
              <Input autoFocus placeholder="https://github.com/org/repo.git" value={url} onChange={(_, d) => setUrl(d.value)} />
            </Field>
            <Field label="Parent directory">
              <div className="remote-row">
                <Input className="grow" value={parent} onChange={(_, d) => setParent(d.value)} />
                <Button icon={<FolderOpenRegular />} onClick={browse}>Browse…</Button>
              </div>
            </Field>
            <Field label="Folder name" hint={dir ? `Will clone into ${dir}` : undefined}>
              <Input value={folder} onChange={(_, d) => { setName(d.value); setNameEdited(true) }} />
            </Field>
            <div className="remote-row">
              <Field className="grow" label="Branch (optional)">
                <Input value={branch} onChange={(_, d) => setBranch(d.value)} />
              </Field>
              <Field label="Depth (optional)" style={{ width: 130 }}>
                <SpinButton min={0} value={depth === '' ? null : depthN}
                  onChange={(_, d) => {
                    const v = d.value ?? (d.displayValue !== undefined ? parseInt(d.displayValue.replace(/\D/g, ''), 10) : NaN)
                    setDepth(v != null && !isNaN(v) && v > 0 ? String(v) : '')
                  }} />
              </Field>
            </div>
            <Field label="SSH private key (optional)"
                   hint="For SSH URLs (git@host:org/repo.git). Saved in the cloned repository, so fetch/pull/push use it too.">
              <div className="remote-row">
                <Input className="grow" contentBefore={<KeyRegular />} placeholder="~/.ssh/id_ed25519"
                       value={sshKey} onChange={(_, d) => setSshKey(d.value)} />
                <Button icon={<FolderOpenRegular />} onClick={browseKey}>Browse…</Button>
              </div>
            </Field>
            <Checkbox label="Bare repository (no working directory)" checked={bare}
                      onChange={(_, d) => { setBare(!!d.checked); if (d.checked) setRecursive(false) }} />
            <Checkbox label="Recurse submodules" checked={recursive} disabled={bare} onChange={(_, d) => setRecursive(!!d.checked)} />
          </div>
        </Dialog>
      )}
      {job && (
        <ProgressDialog title="Clone" start={start}
          onSuccess={root => {
            setOpen(false)
            if (root) void openRepo(root as string)
            else notify(`Cloned bare repository into ${job.dir}`)
          }}
          onClose={() => setJob(null)} />
      )}
    </>
  )
}
