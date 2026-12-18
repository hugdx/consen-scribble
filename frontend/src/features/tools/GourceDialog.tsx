import { useEffect, useRef, useState } from 'react'
import { Button, Field, Input, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { enterToSubmit } from '../../components/textEntry'
import { useRepo } from '../../state/repo'
import '../maintenance/maintenance.css'
import { useTranslation } from 'react-i18next'

/** Tools › Gource: a repository history visualisation in its own window. */
export function GourceDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify } = useRepo()
  const alive = useRef(true)
  const [path, setPath] = useState<string | null>(null) // null while looking
  const [extra, setExtra] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    alive.current = true
    api.gourcePath().then(p => { if (alive.current) setPath(p) })
      .catch(e => { if (alive.current) { setPath(''); notify(errorMessage(e), 'error') } })
    return () => { alive.current = false }
  }, [notify])

  const start = async () => {
    if (busy || !path) return
    setBusy(true)
    try { await api.runGource(extra.trim()); onClose() } catch (e) { notify(errorMessage(e), 'error') } finally { if (alive.current) setBusy(false) }
  }
  const missing = path === ''
  return (
    <Dialog title="Gource" /* i18n-ignore */ ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button onClick={onClose} disabled={busy}>{missing ? t('common.close') : t('common.cancel')}</Button>
      {!missing && <Button appearance="primary" disabled={busy || path === null} onClick={() => { void start() }}>{t('tools.gource.start')}</Button>}</>}>
      {path === null && <Text>{t('tools.gource.looking')}</Text>}
      {missing && <Text className="pre-wrap">{t('tools.gource.missing')}</Text>}
      {path && (
        <div className="maint-form" onKeyDown={enterToSubmit(() => { void start() })}>
          <Text className="maint-path">{path}</Text>
          <Field label={t('tools.gource.extra')} hint={t('tools.gource.extraHint')}>
            <Input value={extra} onChange={(_, d) => setExtra(d.value)} placeholder="--seconds-per-day 0.5" /* i18n-ignore */ disabled={busy} />
          </Field>
        </div>
      )}
    </Dialog>
  )
}
