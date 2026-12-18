import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Checkbox, Field, Input, SpinButton, Tooltip } from '@fluentui/react-components'
import { ArrowDownloadRegular, FolderOpenRegular, KeyRegular, SearchRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { RepoSearchDialog } from '../hosting/RepoSearchDialog'
import { ProgressDialog } from './ProgressDialog'
import type { OpenMode } from '../tabs/tabsModel'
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

/** The Clone dialog: the form, then the progress of the clone. `initialUrl` fills the address, `initialParent` the parent folder. */
export function CloneDialog({ initialUrl, initialParent, mode = 'current', onClose }: { initialUrl?: string; initialParent?: string; mode?: OpenMode; onClose: () => void }) {
  const { t } = useTranslation()
  const { root, openRepo, notify } = useRepo()
  const [url, setUrl] = useState(initialUrl ?? '')
  const [parent, setParent] = useState(() => initialParent ?? (root ? dirname(root) : ''))
  const [name, setName] = useState('')
  const [nameEdited, setNameEdited] = useState(false)
  const [branch, setBranch] = useState('')
  const [depth, setDepth] = useState('')
  const [recursive, setRecursive] = useState(false)
  const [bare, setBare] = useState(false)
  const [sshKey, setSshKey] = useState('')
  const [job, setJob] = useState<{ dir: string } | null>(null)
  const [searching, setSearching] = useState(false)
  const finished = useRef(false) // the clone succeeded: closing its progress dialog closes everything

  const folder = nameEdited ? name : repoNameFromUrl(url)
  const dir = folder && parent ? joinPath(parent, folder) : ''
  const depthN = parseInt(depth, 10)

  const browse = async () => {
    try {
      const d = await api.pickDirectory(t('remote.clone.chooseParent'))
      if (d) setParent(d)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const browseKey = async () => {
    try {
      const home = await api.homeDir().catch(() => '')
      const f = await api.pickFile(t('remote.clone.chooseKey'), home ? joinPath(home, '.ssh') : '')
      if (f) setSshKey(f)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const start = (opId: string) => api.clone(opId, {
    url: url.trim(), directory: dir, branch: branch.trim(),
    depth: depthN > 0 ? depthN : 0, recursive: recursive && !bare, bare, sshKey: sshKey.trim(),
  })

  return (
    <>
      {!job && (
        <Dialog title={t('remote.clone.title')} ignoreBackdropClick onClose={onClose} actions={<>
          <Button onClick={onClose}>{t('common.cancel')}</Button>
          <Button appearance="primary" disabled={!url.trim() || !dir} onClick={() => setJob({ dir })}>{t('remote.clone.clone')}</Button></>}>
          <div className="remote-form">
            <Field label={t('remote.clone.url')}>
              <div className="remote-row">
                <Input className="grow" autoFocus placeholder="https://github.com/org/repo.git" /* i18n-ignore */ value={url} onChange={(_, d) => setUrl(d.value)} />
                <Button icon={<SearchRegular />} onClick={() => setSearching(true)}>{t('remote.clone.searchGithub')}</Button>
              </div>
            </Field>
            <Field label={t('remote.clone.parent')}>
              <div className="remote-row">
                <Input className="grow" value={parent} onChange={(_, d) => setParent(d.value)} />
                <Button icon={<FolderOpenRegular />} onClick={browse}>{t('common.browse')}</Button>
              </div>
            </Field>
            <Field label={t('remote.clone.folderName')} hint={dir ? t('remote.clone.willClone', { dir }) : undefined}>
              <Input value={folder} onChange={(_, d) => { setName(d.value); setNameEdited(true) }} />
            </Field>
            <div className="remote-row">
              <Field className="grow" label={t('remote.clone.branchOptional')}>
                <Input value={branch} onChange={(_, d) => setBranch(d.value)} />
              </Field>
              <Field label={t('remote.clone.depthOptional')} style={{ width: 130 }}>
                <SpinButton min={0} value={depth === '' ? null : depthN}
                  onChange={(_, d) => {
                    const v = d.value ?? (d.displayValue !== undefined ? parseInt(d.displayValue.replace(/\D/g, ''), 10) : NaN)
                    setDepth(v != null && !isNaN(v) && v > 0 ? String(v) : '')
                  }} />
              </Field>
            </div>
            <Field label={t('remote.clone.sshKey')}
                   hint={t('remote.clone.sshHint')}>
              <div className="remote-row">
                <Input className="grow" contentBefore={<KeyRegular />} placeholder="~/.ssh/id_ed25519" /* i18n-ignore */
                       value={sshKey} onChange={(_, d) => setSshKey(d.value)} />
                <Button icon={<FolderOpenRegular />} onClick={browseKey}>{t('common.browse')}</Button>
              </div>
            </Field>
            <Checkbox label={t('remote.clone.bare')} checked={bare}
                      onChange={(_, d) => { setBare(!!d.checked); if (d.checked) setRecursive(false) }} />
            <Checkbox label={t('remote.clone.recurse')} checked={recursive} disabled={bare} onChange={(_, d) => setRecursive(!!d.checked)} />
          </div>
          {searching && <RepoSearchDialog onClose={() => setSearching(false)} onPick={u => { setUrl(u); setNameEdited(false); setSearching(false) }} />}
        </Dialog>
      )}
      {job && (
        <ProgressDialog title={t('remote.clone.clone')} start={start}
          onSuccess={root => {
            finished.current = true
            if (root) void openRepo(root as string, mode)
            else notify(t('remote.clone.clonedBare', { dir: job.dir }))
          }}
          onClose={() => { if (finished.current) onClose(); else setJob(null) }} />
      )}
    </>
  )
}

/** compact: icon-only toolbar button. */
export function CloneButton({ compact }: { compact?: boolean } = {}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  return (
    <>
      {compact
        ? <Tooltip content={t('remote.clone.openButton')} relationship="label">
            <Button appearance="subtle" icon={<ArrowDownloadRegular />} onClick={() => setOpen(true)} />
          </Tooltip>
        : <Button appearance="subtle" icon={<ArrowDownloadRegular />} onClick={() => setOpen(true)}>{t('remote.clone.openButton')}</Button>}
      {open && <CloneDialog onClose={() => setOpen(false)} />}
    </>
  )
}
