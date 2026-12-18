import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, MessageBar, MessageBarBody, Spinner, Text } from '@fluentui/react-components'
import { api, errorMessage, type PatchCommit } from '../../api'
import { Dialog } from '../../components/Dialog'
import { DiffView } from '../../components/DiffView'
import { fileName } from './patchForm'
import './patch.css'

export type PatchSource = { kind: 'file'; path: string } | { kind: 'current' }

/** Shows what a patch file (or the patch git am stopped at) contains: commits, message, files and diffs. */
export function ViewPatchDialog({ source, onClose }: { source: PatchSource; onClose: () => void }) {
  const { t } = useTranslation()
  const [commits, setCommits] = useState<PatchCommit[] | null>(null)
  const [err, setErr] = useState('')
  const [ci, setCi] = useState(0)
  const [fi, setFi] = useState(0)
  const path = source.kind === 'file' ? source.path : ''

  useEffect(() => {
    let live = true
    setCommits(null); setErr(''); setCi(0); setFi(0)
    const load = source.kind === 'file' ? api.parsePatchFile(path) : api.amCurrentPatch()
    load.then(r => { if (live) setCommits(r) }).catch(e => { if (live) { setErr(errorMessage(e)); setCommits([]) } })
    return () => { live = false }
  }, [source.kind, path])

  const commit = commits?.[ci]
  const file = commit?.files[fi] ?? null
  const pick = (i: number) => { setCi(i); setFi(0) }

  return (
    <Dialog xwide title={source.kind === 'file' ? t('patch.view.title', { name: fileName(path) }) : t('patch.view.current')} onClose={onClose}
            actions={<Button appearance="primary" onClick={onClose}>{t('common.close')}</Button>}>
      {commits === null && <Spinner size="small" label={t('common.loading')} />}
      {err && <MessageBar intent="error"><MessageBarBody>{err}</MessageBarBody></MessageBar>}
      {commits && !err && commits.length === 0 && <div className="patch-empty">{t('patch.view.empty')}</div>}
      {commit && (
        <div className="patch-view">
          {commits!.length > 1 && (
            <div className="patch-commits">
              {commits!.map((c, i) => (
                <div key={i} className={`patch-commit${i === ci ? ' selected' : ''}`} onClick={() => pick(i)}>
                  <div className="patch-commit-subject">{c.subject}</div>
                  <div className="muted">{c.author} · {c.date}</div>
                </div>
              ))}
            </div>
          )}
          <div className="patch-main">
            <div className="patch-head">
              <Text weight="bold">{commit.subject}</Text>
              <Text className="muted">{commit.email ? t('patch.view.authorEmail', { author: commit.author, email: commit.email }) : t('patch.view.author', { author: commit.author })}</Text>
              <Text className="muted">{t('patch.view.date', { date: commit.date })}</Text>
              {commit.message && <Text className="pre-wrap">{commit.message}</Text>}
            </div>
            {commit.files.length === 0
              ? <div className="patch-empty">{t('patch.view.empty')}</div>
              : <div className="patch-body">
                  <div className="patch-filelist">
                    {commit.files.map((x, i) => (
                      <div key={i} className={`patch-fileitem${i === fi ? ' selected' : ''}`} title={x.path} onClick={() => setFi(i)}>
                        <span className="patch-fileitem-path">{x.path}</span>
                        <span className="muted">{x.state}</span>
                      </div>
                    ))}
                  </div>
                  <div className="patch-diff"><DiffView diff={file} /></div>
                </div>}
          </div>
        </div>
      )}
    </Dialog>
  )
}
