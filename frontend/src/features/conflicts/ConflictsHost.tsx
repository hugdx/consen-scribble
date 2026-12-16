import { Button, Text } from '@fluentui/react-components'
import { Dialog } from '../../components/Dialog'
import { closeConflictsUi, openResolveConflicts, useConflictsUi } from './conflictsStore'
import { ResolveConflictsDialog } from './ResolveConflictsDialog'

/** Renders the conflict prompts opened through conflictsStore. Mount once. */
export function ConflictsHost() {
  const ui = useConflictsUi()
  if (ui === 'ask') return (
    <Dialog title="Merge conflicts" onClose={closeConflictsUi} actions={<>
      <Button onClick={closeConflictsUi}>No</Button>
      <Button appearance="primary" onClick={openResolveConflicts}>Yes</Button></>}>
      <Text>There are unresolved merge conflicts, solve conflicts now?</Text>
    </Dialog>
  )
  if (ui === 'resolve') return <ResolveConflictsDialog onClose={closeConflictsUi} />
  return null
}
