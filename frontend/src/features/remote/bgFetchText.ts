import type { BackgroundFetchEvent } from '../../api/types'

/** One-line status of the last background fetch for the Fetch button tooltip. */
export function bgFetchLabel(e: BackgroundFetchEvent | null, nowSec: number): string {
  if (!e) return ''
  if (e.error) return `Background fetch failed: ${e.error.split('\n')[0]}`
  const age = Math.max(0, nowSec - e.at)
  if (age < 60) return 'Last background fetch: just now'
  if (age < 3600) return `Last background fetch: ${Math.floor(age / 60)} min ago`
  return `Last background fetch: ${Math.floor(age / 3600)} h ago`
}
