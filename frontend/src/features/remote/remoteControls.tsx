import { useCallback, useEffect, useState } from 'react'
import { Dropdown, Option } from '@fluentui/react-components'
import { api, errorMessage, type Remote } from '../../api'
import { useRepo } from '../../state/repo'

/** Remote list with a reload function and the last load error (for dialogs that edit remotes). */
export function useRemotesState(): { remotes: Remote[]; error: string; reload: () => Promise<void> } {
  const [remotes, setRemotes] = useState<Remote[]>([])
  const [error, setError] = useState('')
  const reload = useCallback(() =>
    api.listRemotes().then(r => { setRemotes(r ?? []); setError('') }).catch(e => setError(errorMessage(e))), [])
  useEffect(() => { void reload() }, [reload])
  return { remotes, error, reload }
}

export function useRemotes(): Remote[] {
  const { notify } = useRepo()
  const { remotes, error } = useRemotesState()
  useEffect(() => { if (error) notify(error, 'error') }, [error, notify])
  return remotes
}

export function RemoteSelect({ value, onChange, remotes, emptyLabel }: {
  value: string; onChange: (v: string) => void; remotes: Remote[]; emptyLabel: string
}) {
  return (
    <Dropdown value={value || emptyLabel} selectedOptions={[value]} onOptionSelect={(_, d) => onChange(d.optionValue ?? '')}>
      <Option value="">{emptyLabel}</Option>
      {remotes.map(r => <Option key={r.name} value={r.name}>{r.name}</Option>)}
    </Dropdown>
  )
}
