import { api, errorMessage } from '../../api'
import type { WebTarget } from '../../api/types'

/** Opens a page of the repository on its host in the system browser. Failures (including Go's refusal of an address) go to `notify`. */
export async function openInBrowser(remote: string, t: WebTarget, notify: (m: string, k: 'error') => void): Promise<void> {
  try {
    await api.openUrl(await api.webUrl(remote, t))
  } catch (e) {
    notify(errorMessage(e), 'error')
  }
}
