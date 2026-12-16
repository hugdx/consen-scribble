import { useCallback, useEffect, useState } from 'react'
import { Button, Caption1, Text, Tooltip } from '@fluentui/react-components'
import { KeyRegular } from '@fluentui/react-icons'
import { api } from '../../api'
import { Dialog } from '../../components/Dialog'
import { useRepo } from '../../state/repo'
import './askpass.css'

function SavedPassphrasesDialog({ onClose }: { onClose: () => void }) {
  const { notify } = useRepo()
  const [paths, setPaths] = useState<string[]>([])

  const reload = useCallback(() => {
    api.listSavedPassphrases()
      .then(list => setPaths(list ?? []))
      .catch(e => notify(String(e?.message ?? e), 'error'))
  }, [notify])
  useEffect(reload, [reload])

  const run = (p: Promise<void>) => p.then(reload).catch(e => notify(String(e?.message ?? e), 'error'))

  return (
    <Dialog title="Remembered SSH passphrases" onClose={onClose} actions={<>
      <Button disabled={paths.length === 0} onClick={() => run(api.forgetAllPassphrases())}>Forget all</Button>
      <Button appearance="primary" onClick={onClose}>Close</Button>
    </>}>
      <div className="askpass-body">
        <Caption1 className="askpass-note">Kept in memory until the app closes.</Caption1>
        {paths.length === 0
          ? <Text>No passphrases are remembered.</Text>
          : paths.map(p => (
            <div key={p} className="askpass-saved-row">
              <Text className="askpass-saved-path">{p}</Text>
              <Button size="small" onClick={() => run(api.forgetPassphrase(p))}>Forget</Button>
            </div>
          ))}
      </div>
    </Dialog>
  )
}

/** Toolbar / welcome-screen button that opens the remembered-passphrases dialog. */
export function SavedPassphrasesButton() {
  const [open, setOpen] = useState(false)
  return <>
    <Tooltip content="Remembered SSH passphrases…" relationship="label">
      <Button appearance="subtle" icon={<KeyRegular />} onClick={() => setOpen(true)} />
    </Tooltip>
    {open && <SavedPassphrasesDialog onClose={() => setOpen(false)} />}
  </>
}
