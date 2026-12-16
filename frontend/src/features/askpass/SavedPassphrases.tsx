import { useCallback, useEffect, useState } from 'react'
import { Button, Caption1, Text } from '@fluentui/react-components'
import { api } from '../../api'
import { useRepo } from '../../state/repo'
import './askpass.css'

/** "SSH passphrases" page of the Settings dialog: passphrases remembered this session. */
export function SavedPassphrasesPanel() {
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
    <div className="askpass-body">
      <Caption1 className="askpass-note">Passphrases you chose to remember are kept in memory until the app closes.</Caption1>
      {paths.length === 0
        ? <Text>No passphrases are remembered.</Text>
        : paths.map(p => (
          <div key={p} className="askpass-saved-row">
            <Text className="askpass-saved-path">{p}</Text>
            <Button size="small" onClick={() => run(api.forgetPassphrase(p))}>Forget</Button>
          </div>
        ))}
      <div><Button disabled={paths.length === 0} onClick={() => run(api.forgetAllPassphrases())}>Forget all</Button></div>
    </div>
  )
}
