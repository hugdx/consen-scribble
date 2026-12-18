import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Menu, MenuItem, MenuList, MenuPopover, MenuTrigger, MessageBar, MessageBarBody, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { RepoFileKind } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { loadText, mergeTemplate, repoFileTitle } from './repoFileText'
import './repofiles.css'

/** Repository › Edit <file>: the text is sent back with the exact original, so the backend can refuse a stale write. */
export function RepoFileDialog({ kind, onClose }: { kind: RepoFileKind; onClose: () => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const title = repoFileTitle(kind)
  const alive = useRef(true)
  const loadReq = useRef(0)
  const [path, setPath] = useState('')
  const [exists, setExists] = useState(true)
  const [original, setOriginal] = useState('')
  const [text, setText] = useState('')
  const [loading, setLoading] = useState(true)
  const [loaded, setLoaded] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [confirmDiscard, setConfirmDiscard] = useState<'close' | 'reload' | null>(null)
  const [templates, setTemplates] = useState<string[]>([])
  const hasTemplates = kind === 'gitignore' || kind === 'exclude'
  const changed = loaded && text !== loadText(original)

  const load = useCallback(() => {
    const id = ++loadReq.current
    setLoading(true); setError('')
    api.readRepoFile(kind).then(f => {
      if (!alive.current || id !== loadReq.current) return
      setPath(f.path); setExists(f.exists); setOriginal(f.content); setText(loadText(f.content)); setLoaded(true); setError('')
    }).catch(e => {
      if (alive.current && id === loadReq.current) { setError(errorMessage(e)); setLoaded(false) }
    }).finally(() => { if (alive.current && id === loadReq.current) setLoading(false) })
  }, [kind])

  useEffect(() => {
    alive.current = true
    load()
    if (hasTemplates) {
      api.gitignoreTemplates().then(list => { if (alive.current) setTemplates(list ?? []) })
        .catch(e => { if (alive.current) notify(errorMessage(e), 'error') })
    }
    return () => { alive.current = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load, hasTemplates])

  const requestClose = () => { if (busy) return; if (changed) setConfirmDiscard('close'); else onClose() }

  const requestReload = () => { if (changed) setConfirmDiscard('reload'); else load() }

  const addTemplate = async (name: string) => {
    if (busy || loading) return // a reload in flight would replace the text the template is merged into
    setBusy(true)
    try {
      const tpl = await api.gitignoreTemplate(name)
      if (alive.current) setText(cur => mergeTemplate(cur, name, tpl))
    } catch (e) { notify(errorMessage(e), 'error') } finally { if (alive.current) setBusy(false) }
  }

  const save = async () => {
    if (busy || loading || !changed) return
    setBusy(true); setError('')
    try {
      await api.writeRepoFile(kind, text, original)
      notify(t('repoFiles.saved', { title }))
      refresh()
      onClose()
    } catch (e) { if (alive.current) setError(errorMessage(e)) } finally { if (alive.current) setBusy(false) }
  }

  return <>
    <Dialog title={t('repoFiles.edit', { title })} xwide ignoreBackdropClick onClose={requestClose} actions={<>
      <Button disabled={busy} onClick={requestClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={busy || loading || !changed} onClick={() => void save()}>{t('common.save')}</Button></>}>
      <div className="repofile-form">
        <div className="repofile-bar">
          <Text className="repofile-path">{loaded && !exists ? t('repoFiles.pathMissing', { path }) : path}</Text>
          {hasTemplates && (
            <Menu>
              <MenuTrigger disableButtonEnhancement>
                <Button disabled={busy || loading || !loaded || templates.length === 0}>{t('repoFiles.addTemplate')}</Button>
              </MenuTrigger>
              <MenuPopover>
                <MenuList className="repofile-templates">
                  {templates.map(n => <MenuItem key={n} onClick={() => { void addTemplate(n) }}>{n}</MenuItem>)}
                </MenuList>
              </MenuPopover>
            </Menu>
          )}
        </div>
        {kind === 'config' && (
          <MessageBar intent="warning"><MessageBarBody>{t('repoFiles.configWarning')}</MessageBarBody></MessageBar>
        )}
        {error && (
          <MessageBar intent="error">
            <MessageBarBody className="remote-error">{error}</MessageBarBody>
            <Button size="small" disabled={busy || loading} onClick={requestReload}>{t('repoFiles.reload')}</Button>
          </MessageBar>
        )}
        <Textarea className="repofile-editor" textarea={{ className: 'repofile-text' }} resize="none" spellCheck={false}
                  aria-label={title} value={text} disabled={!loaded || busy || loading} onChange={(_, d) => setText(d.value)} />
        {loading && <Text className="maint-current">{t('common.loading')}</Text>}
      </div>
    </Dialog>
    {confirmDiscard && <ConfirmDialog danger title={t('repoFiles.discardTitle')} okLabel={t('repoFiles.discardOk')}
      text={t('repoFiles.unsaved', { title })} onOk={confirmDiscard === 'reload' ? load : onClose} onClose={() => setConfirmDiscard(null)} />}
  </>
}
