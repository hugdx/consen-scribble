import { useEffect, useRef, useState } from 'react'
import { Button, Dropdown, Field, MessageBar, MessageBarBody, Option, Text } from '@fluentui/react-components'
import { api, errorMessage } from '../../api'
import type { TrackingResult } from '../../api/types'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import { useRemotesState } from '../remote/remoteControls'
import '../maintenance/maintenance.css'
import { useTranslation } from 'react-i18next'

/** Tools › Create local tracking branches: one local branch per remote branch that has none yet. */
export function TrackingBranchesDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const { notify, refresh } = useRepo()
  const { remotes, error: remotesError } = useRemotesState()
  const alive = useRef(true)
  const [remoteName, setRemoteName] = useState('')
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<TrackingResult | null>(null)
  const [error, setError] = useState('')

  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  useEffect(() => { if (remotesError) notify(remotesError, 'error') }, [remotesError, notify])

  const remote = remoteName || remotes[0]?.name || ''
  const create = async () => {
    if (busy || !remote) return
    setBusy(true); setError(''); setResult(null)
    try {
      const res = await api.createTrackingBranches(remote)
      if (alive.current) setResult(res)
      refresh()
    } catch (e) { if (alive.current) setError(errorMessage(e)) } finally { if (alive.current) setBusy(false) }
  }

  return (
    <Dialog title={t('tools.tracking.title')} wide ignoreBackdropClick onClose={busy ? () => {} : onClose} actions={<>
      <Button disabled={busy} onClick={onClose}>{t('common.close')}</Button>
      <Button appearance="primary" disabled={busy || !remote} onClick={() => void create()}>{t('tools.tracking.create')}</Button></>}>
      <div className="maint-form">
        <Text className="maint-current">{t('tools.tracking.intro')}</Text>
        <Field label={t('hosting.remote')}>
          <Dropdown disabled={busy} value={remote} selectedOptions={[remote]} onOptionSelect={(_, d) => { setRemoteName(d.optionValue ?? ''); setResult(null) }}>
            {remotes.map(r => <Option key={r.name} value={r.name}>{r.name}</Option>)}
          </Dropdown>
        </Field>
        {error && <MessageBar intent="error"><MessageBarBody className="remote-error">{error}</MessageBarBody></MessageBar>}
        {result && <div className="maint-list">
          {result.created.length === 0 && result.skipped.length === 0 && <Text>{t('tools.tracking.none')}</Text>}
          {result.created.map(n => <Text key={`c:${n}`}>{t('tools.tracking.created', { name: n })}</Text>)}
          {result.skipped.map(s => <Text key={`s:${s.name}`}>{t('tools.tracking.skipped', { name: s.name, reason: s.reason })}</Text>)}
        </div>}
      </div>
    </Dialog>
  )
}
