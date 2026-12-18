import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button, Field, Input, Radio, RadioGroup } from '@fluentui/react-components'
import { FolderOpenRegular } from '@fluentui/react-icons'
import { api, errorMessage } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import type { OpenMode } from '../tabs/tabsModel'
import '../remote/remote.css'

export function InitRepoDialog({ initialPath, mode = 'current', onClose }: { initialPath?: string; mode?: OpenMode; onClose: () => void }) {
  const { t } = useTranslation()
  const { openRepo, notify } = useRepo()
  const [dir, setDir] = useState(initialPath ?? '')
  const [bare, setBare] = useState(false)
  const [busy, setBusy] = useState(false)

  const browse = async () => {
    try {
      const d = await api.pickDirectory(t('init.chooseFolder'))
      if (d) setDir(d)
    } catch (e) { notify(errorMessage(e), 'error') }
  }

  const create = async () => {
    const target = dir.trim()
    if (!target) return
    setBusy(true)
    try {
      const root = await api.initRepository(target, bare)
      if (root) await openRepo(root, mode)
      else notify(t('init.createdBare', { path: target }))
      onClose()
    } catch (e) {
      notify(errorMessage(e), 'error')
      setBusy(false)
    }
  }

  return (
    <Dialog title={t('init.title')} onClose={onClose} actions={<>
      <Button onClick={onClose}>{t('common.cancel')}</Button>
      <Button appearance="primary" disabled={!dir.trim() || busy} onClick={create}>{t('init.create')}</Button></>}>
      <div className="remote-form">
        <Field label={t('init.folder')}>
          <div className="remote-row">
            <Input autoFocus className="grow" value={dir} onChange={(_, d) => setDir(d.value)} />
            <Button icon={<FolderOpenRegular />} onClick={browse}>{t('common.browse')}</Button>
          </div>
        </Field>
        <RadioGroup value={bare ? 'bare' : 'personal'} onChange={(_, d) => setBare(d.value === 'bare')}>
          <Radio value="personal" label={t('init.personal')} />
          <Radio value="bare" label={t('init.central')} />
        </RadioGroup>
      </div>
    </Dialog>
  )
}
