import { useCallback, useEffect, useState } from 'react'
import { Badge, Button, Checkbox, Spinner, Text } from '@fluentui/react-components'
import { useTranslation } from 'react-i18next'
import { api, errorMessage, type FlaggedFile } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'

/** Lists files marked assume-unchanged / skip-worktree and clears the flags. */
export function FlaggedFilesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { run, notify } = useRepo()
  const [files, setFiles] = useState<FlaggedFile[] | null>(null)
  const [checked, setChecked] = useState<Set<string>>(new Set())

  const load = useCallback(() => {
    api.listFlaggedFiles()
      .then(list => {
        setFiles(list)
        setChecked(prev => new Set([...prev].filter(p => list.some(f => f.path === p))))
      })
      .catch(e => { setFiles([]); notify(errorMessage(e), 'error') })
  }, [notify])
  useEffect(load, [load])

  const sel = (files ?? []).filter(f => checked.has(f.path))
  const clear = (kind: 'assume' | 'skip') => {
    const paths = sel.filter(f => kind === 'assume' ? f.assumeUnchanged : f.skipWorktree).map(f => f.path)
    void run(() => (kind === 'assume' ? api.setAssumeUnchanged(paths, false) : api.setSkipWorktree(paths, false)).then(load))
  }
  const toggle = (p: string, on: boolean) =>
    setChecked(prev => { const n = new Set(prev); if (on) n.add(p); else n.delete(p); return n })

  return (
    <Dialog wide title={t('commit.flagged.title')} onClose={onClose} actions={<>
      <Button disabled={!sel.some(f => f.assumeUnchanged)} onClick={() => clear('assume')}>{t('commit.flagged.clearAssume')}</Button>
      <Button disabled={!sel.some(f => f.skipWorktree)} onClick={() => clear('skip')}>{t('commit.flagged.clearSkip')}</Button>
      <span className="spacer" />
      <Button appearance="primary" onClick={onClose}>{t('common.close')}</Button></>}>
      {files === null ? <Spinner size="tiny" label={t('common.loading')} />
        : files.length === 0 ? <Text>{t('commit.flagged.none')}</Text>
        : <div className="flagged-list">
          {files.map(f => (
            <div key={f.path} className="flagged-row">
              <Checkbox checked={checked.has(f.path)} onChange={(_, d) => toggle(f.path, !!d.checked)} />
              <span className="mono flagged-path">{f.path}</span>
              {f.assumeUnchanged && <Badge size="small" appearance="outline" color="warning">{t('commit.flagged.assume')}</Badge>}
              {f.skipWorktree && <Badge size="small" appearance="outline" color="informative">{t('commit.flagged.skip')}</Badge>}
            </div>
          ))}
        </div>}
    </Dialog>
  )
}
