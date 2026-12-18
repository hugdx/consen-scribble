import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, MessageBar, MessageBarBody, Switch, Text, Textarea } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useConfirm } from '../../state/useConfirm'
import { ConfirmDialog } from '../history/FileTreeDialogs'
import { conePatternWarning, parseSparseLines } from './sparseForm'
import '../maintenance/maintenance.css'

/** Repository › Sparse checkout: one folder (cone mode) or pattern per line. */
export function SparseDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const askDisable = useConfirm('disableSparse')
  const alive = useRef(true)
  const [enabled, setEnabled] = useState(false)
  const [cone, setCone] = useState(true)
  const [text, setText] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [warnings, setWarnings] = useState('')
  const [confirmOff, setConfirmOff] = useState(false)

  /**
   * Shows what git has now; returns false when it could not be read. With keepText only the on/off state
   * and the cone mode git reports are refreshed, so a failed Apply does not throw away what was typed.
   */
  const reload = useCallback(async (keepText = false): Promise<boolean> => {
    try {
      const s = await api.sparseList()
      if (!alive.current) return true
      setEnabled(s.enabled)
      if (!keepText || s.enabled) setCone(s.enabled ? s.cone : true)
      if (!keepText) setText((s.patterns ?? []).join('\n'))
      setLoaded(true)
      return true
    } catch (e) {
      if (alive.current) setError(errorMessage(e))
      return false
    }
  }, [])

  useEffect(() => {
    alive.current = true
    void reload()
    return () => { alive.current = false }
  }, [reload])

  /** A set or disable call: it rewrites the index, so there is no cancel and the dialog stays busy until it returns. */
  const call = async (fn: () => Promise<string | void>, done: string) => {
    if (busy) return
    setBusy(true); setError(''); setWarnings('')
    try {
      const w = await fn()
      refresh()
      notify(done)
      if (typeof w === 'string' && w.trim() !== '') { setWarnings(w.trim()); await reload(); return }
      onClose()
    } catch (e) {
      // The set may have enabled sparse checkout before it failed: show what git has now, keep the error.
      const msg = errorMessage(e)
      refresh()
      if (alive.current) { await reload(true); setError(msg) }
    } finally { if (alive.current) setBusy(false) }
  }
  const apply = () => { void call(() => api.sparseSet(parseSparseLines(text, cone), cone), t('sparse.updated')) }

  const disable = () => { void call(() => api.sparseDisable(), t('sparse.disabled')) }
  if (confirmOff) {
    return <ConfirmDialog confirmKey="disableSparse" title={t('sparse.disable')} text={t('sparse.disableText')} okLabel={t('sparse.disableOk')}
      onOk={disable} onClose={() => setConfirmOff(false)} />
  }
  const offending = cone ? parseSparseLines(text, true).map(l => ({ l, w: conePatternWarning(l) })).filter(x => x.w !== '') : []
  return (
    <Dialog title={t('sparse.title')} wide ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      {enabled && <Button disabled={busy} onClick={() => askDisable(() => setConfirmOff(true), disable)}>{t('sparse.disable')}</Button>}
      <Button onClick={onClose} disabled={busy}>{t('common.close')}</Button>
      <Button appearance="primary" disabled={busy || !loaded} onClick={apply}>{t('sparse.apply')}</Button></>}>
      <div className="maint-form">
        <Text className="maint-current">{enabled ? t('sparse.statusOn') : t('sparse.statusOff')}</Text>
        <Switch checked={cone} onChange={(_, d) => setCone(d.checked)} disabled={busy} label={t('sparse.cone')} />
        <Field label={cone ? t('sparse.folders') : t('sparse.patterns')}>
          <Textarea className="maint-textarea" rows={10} resize="vertical" value={text} disabled={busy || !loaded}
            onChange={(_, d) => setText(d.value)} placeholder={cone ? 'docs\nsrc/app' : '/*\n!/big/'} /* i18n-ignore: sample paths and patterns */ />
        </Field>
        {offending.map(x => <Text key={x.l} className="maint-error">{x.l}: {x.w}</Text>)}
        {warnings !== '' && <MessageBar intent="warning"><MessageBarBody className="pre-wrap">{warnings}</MessageBarBody></MessageBar>}
        {error !== '' && <MessageBar intent="error"><MessageBarBody className="pre-wrap">{error}</MessageBarBody></MessageBar>}
      </div>
    </Dialog>
  )
}
