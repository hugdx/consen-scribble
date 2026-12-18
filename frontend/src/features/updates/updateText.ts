import type { UpdateResult } from '../../api/types'

export type UpdateMessage = {
  key: 'updates.available' | 'updates.upToDate' | 'updates.devBuild' | 'updates.noReleases' | 'updates.notChecked'
  params: Record<string, string>
}

/** The result line of a check, as a catalogue key and its parameters. */
export function updateMessage(r: UpdateResult): UpdateMessage {
  if (r.notChecked) return { key: 'updates.notChecked', params: {} }
  if (r.noReleases) return { key: 'updates.noReleases', params: {} }
  if (r.dev) return { key: 'updates.devBuild', params: { latest: r.latest } }
  if (r.available) return { key: 'updates.available', params: { version: r.latest, current: r.current } }
  return { key: 'updates.upToDate', params: { version: r.current } }
}
