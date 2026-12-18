import { useTranslation } from 'react-i18next'
import { Button, Text } from '@fluentui/react-components'
import { Dialog } from '../../components/Dialog'
import { closeConflictsUi, openResolveConflicts, useConflictsUi } from './conflictsStore'
import { ResolveConflictsDialog } from './ResolveConflictsDialog'

/** Renders the conflict prompts opened through conflictsStore. Mount once. */
export function ConflictsHost() {
  const { t } = useTranslation()
  const ui = useConflictsUi()
  if (ui === 'ask') return (
    <Dialog title={t('conflicts.ask.title')} onClose={closeConflictsUi} actions={<>
      <Button onClick={closeConflictsUi}>{t('common.no')}</Button>
      <Button appearance="primary" onClick={openResolveConflicts}>{t('common.yes')}</Button></>}>
      <Text>{t('conflicts.ask.text')}</Text>
    </Dialog>
  )
  if (ui === 'resolve') return <ResolveConflictsDialog onClose={closeConflictsUi} />
  return null
}
