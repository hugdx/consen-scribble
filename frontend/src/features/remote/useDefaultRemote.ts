import { useEffect, useState } from 'react'
import { api } from '../../api'
import { useRepo } from '../../state/repo'

/** The remote a plain push would use: the upstream's remote, else "origin", else the first ("" when none). */
export function pickDefaultRemote(names: string[], upstream: string): string {
  const fromUpstream = names.filter(n => upstream.startsWith(n + '/')).sort((a, b) => b.length - a.length)[0]
  return fromUpstream ?? (names.includes('origin') ? 'origin' : names[0] ?? '')
}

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
  return { remotes, defaultRemote: pickDefaultRemote(remotes, up) }
}
