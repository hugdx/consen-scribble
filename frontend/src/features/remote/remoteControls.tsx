import { useEffect, useState } from 'react'
import { Dropdown, Option } from '@fluentui/react-components'
import { api, errorMessage, type Remote } from '../../api'
import { useRepo } from '../../state/repo'

export function useRemotes(): Remote[] {
  const { notify } = useRepo()
  const [list, setList] = useState<Remote[]>([])
  useEffect(() => {
    api.listRemotes().then(r => setList(r ?? [])).catch(e => notify(errorMessage(e), 'error'))
  }, [notify])
  return list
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
