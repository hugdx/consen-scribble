import { useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '../../api'
import { useRepo } from '../../state/repo'
import { scopedValue, type Scoped } from '../submodules/submoduleText'

/** The remote a plain push would use: the upstream's remote, else "origin", else the first ("" when none). */
export function pickDefaultRemote(names: string[], upstream: string): string {
  const fromUpstream = names.filter(n => upstream.startsWith(n + '/')).sort((a, b) => b.length - a.length)[0]
  return fromUpstream ?? (names.includes('origin') ? 'origin' : names[0] ?? '')
}

const NO_REMOTES: string[] = []

/**
 * Remote names and the one a plain push would use: the current branch's
 * upstream remote, else "origin", else the first ("" when there is none).
 */
export function useDefaultRemote(): { remotes: string[]; defaultRemote: string } {
  const { status, root, revision, notify } = useRepo()
  // Tagged with the repository it was loaded for: after a switch the old remotes are never offered.
  const [data, setData] = useState<Scoped<string[]> | null>(null)
  const lastError = useRef<Scoped<string>>({ root: '', value: '' }) // the failure already shown per repository, so a refresh does not repeat the toast
  useEffect(() => {
    if (!root) return
    let alive = true
    api.listRemotes().then(rs => { if (alive) { setData({ root, value: (rs ?? []).map(r => r.name) }); lastError.current = { root, value: '' } } })
      .catch(e => {
        if (!alive) return
        setData({ root, value: [] })
        const msg = errorMessage(e)
        if (msg !== scopedValue(lastError.current, root, '')) notify(msg, 'error')
        lastError.current = { root, value: msg }
      })
    return () => { alive = false }
  }, [root, revision, notify])
  const remotes = scopedValue(data, root, NO_REMOTES)
  const up = status?.upstream ?? ''
  return { remotes, defaultRemote: pickDefaultRemote(remotes, up) }
}
