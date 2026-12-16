import { useEffect, useState } from 'react'
import { api } from '../../api'
import { useRepo } from '../../state/repo'

/**
 * Remote names and the one a plain push would use: the current branch's
 * upstream remote, else "origin", else the first ("" when there is none).
 */
export function useDefaultRemote(): { remotes: string[]; defaultRemote: string } {
  const { status } = useRepo()
  const [remotes, setRemotes] = useState<string[]>([])
  useEffect(() => {
    api.listRemotes().then(rs => setRemotes((rs ?? []).map(r => r.name))).catch(() => setRemotes([]))
  }, [])
  const up = status?.upstream ?? ''
  const fromUpstream = remotes.filter(n => up.startsWith(n + '/')).sort((a, b) => b.length - a.length)[0]
  return { remotes, defaultRemote: fromUpstream ?? (remotes.includes('origin') ? 'origin' : remotes[0] ?? '') }
}
