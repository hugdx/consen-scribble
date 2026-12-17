import type { Remote } from '../../api/types'

export interface RemoteForm { url: string; separatePush: boolean; pushUrl: string; refspecs: string }
export type SaveStep =
  | { kind: 'url'; value: string }
  | { kind: 'pushUrl'; value: string }
  | { kind: 'refspecs'; value: string[] }

/** One refspec per line; blank lines dropped. */
export function parseRefspecs(text: string): string[] {
  return text.split('\n').map(l => l.trim()).filter(Boolean)
}

/** Changed fields in apply order: URL, push URL ('' unsets), refspecs. */
export function planRemoteSave(r: Remote, f: RemoteForm): SaveStep[] {
  const steps: SaveStep[] = []
  const url = f.url.trim()
  if (url && url !== r.fetchUrl) steps.push({ kind: 'url', value: url })
  if (!f.separatePush) {
    if (r.pushUrlSet) steps.push({ kind: 'pushUrl', value: '' })
  } else {
    const p = f.pushUrl.trim()
    if (p && (!r.pushUrlSet || p !== r.pushUrl)) steps.push({ kind: 'pushUrl', value: p })
  }
  const specs = parseRefspecs(f.refspecs)
  if (specs.join('\n') !== r.fetchRefspecs.join('\n')) steps.push({ kind: 'refspecs', value: specs })
  return steps
}
