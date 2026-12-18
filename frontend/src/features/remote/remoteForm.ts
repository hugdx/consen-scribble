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
    if (!p) { if (r.pushUrlSet) steps.push({ kind: 'pushUrl', value: '' }) }
    else if (!r.pushUrlSet || p !== r.pushUrl) steps.push({ kind: 'pushUrl', value: p })
  }
  const specs = parseRefspecs(f.refspecs)
  if (specs.join('\n') !== r.fetchRefspecs.join('\n')) steps.push({ kind: 'refspecs', value: specs })
  return steps
}

/** Form values as they mirror a stored remote. */
export function formFromRemote(r: Remote): RemoteForm {
  return { url: r.fetchUrl, separatePush: r.pushUrlSet, pushUrl: r.pushUrlSet ? r.pushUrl : '', refspecs: r.fetchRefspecs.join('\n') }
}

/**
 * After the stored remote reloads: a field takes the new stored value only if that value changed AND the
 * form still holds the previous stored value, so unsaved edits survive.
 */
export function mergeStoredIntoForm(prev: Remote, next: Remote, form: RemoteForm): RemoteForm {
  const p = formFromRemote(prev), n = formFromRemote(next)
  const pick = <K extends keyof RemoteForm>(k: K): RemoteForm[K] => (n[k] !== p[k] && form[k] === p[k] ? n[k] : form[k])
  return { url: pick('url'), separatePush: pick('separatePush'), pushUrl: pick('pushUrl'), refspecs: pick('refspecs') }
}
